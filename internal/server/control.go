package server

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/lucas-maceda/picameras/internal/foscam"
	"github.com/lucas-maceda/picameras/internal/store"
)

// Controller maneja lo que la cámara ofrece aparte del vídeo (se inyecta para poder probar sin cámaras).
type Controller interface {
	Status(ctx context.Context, c store.Camera, pass string) (foscam.Status, error)
	Move(ctx context.Context, c store.Camera, pass, action string) error
}

const (
	// Si el navegador se cierra o pierde la red con un botón pulsado, nunca llega el «para». La cámara se detiene
	// sola pasado este tiempo; mientras se sigue pulsando, el navegador renueva la orden.
	ptzMaxRun  = 8 * time.Second
	ptzTimeout = 10 * time.Second
)

// ptzState ordena los movimientos de una cámara y guarda su parada automática.
type ptzState struct {
	mu    sync.Mutex
	timer *time.Timer
	gen   int // sube con cada orden: un temporizador viejo no para un movimiento nuevo
}

func (s *Server) ptz(id string) *ptzState {
	s.ptzMu.Lock()
	defer s.ptzMu.Unlock()
	p, ok := s.ptzs[id]
	if !ok {
		p = &ptzState{}
		s.ptzs[id] = p
	}
	return p
}

// controlled busca la cámara y su contraseña, y contesta el error si no se puede manejar.
func (s *Server) controlled(w http.ResponseWriter, r *http.Request) (store.Camera, string, bool) {
	c, ok := s.st.Camera(r.PathValue("id"))
	if !ok {
		jsonError(w, http.StatusNotFound, "no existe esa cámara")
		return c, "", false
	}
	if !foscam.Supports(c) {
		jsonError(w, http.StatusBadRequest, "esta cámara no tiene mandos compatibles")
		return c, "", false
	}
	pass, err := s.st.Decrypt(c.PasswordEnc)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "no se pudo leer la contraseña de la cámara")
		return c, "", false
	}
	return c, pass, true
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	c, pass, ok := s.controlled(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	st, err := s.ctl.Status(ctx, c, pass)
	if err != nil {
		jsonError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handlePTZ(w http.ResponseWriter, r *http.Request) {
	c, pass, ok := s.controlled(w, r)
	if !ok {
		return
	}
	var in struct {
		Action string `json:"action"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if !foscam.ValidMove(in.Action) {
		jsonError(w, http.StatusBadRequest, "movimiento no válido")
		return
	}

	p := s.ptz(c.ID)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.gen++
	if p.timer != nil {
		p.timer.Stop()
		p.timer = nil
	}
	// La parada se programa antes de mover y aunque falle la orden: puede haber llegado a la cámara igualmente. Una
	// parada que falla se reintenta también.
	if in.Action != foscam.Center {
		gen := p.gen
		p.timer = time.AfterFunc(s.ptzMaxRun, func() { s.autoStop(p, gen, c, pass) })
	}
	// No depende del navegador: si se va a mitad, la orden termina igual y en su orden.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), ptzTimeout)
	defer cancel()
	if err := s.ctl.Move(ctx, c, pass, in.Action); err != nil {
		jsonError(w, http.StatusBadGateway, err.Error())
		return
	}
	if in.Action == foscam.Stop {
		p.timer.Stop()
		p.timer = nil
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) autoStop(p *ptzState, gen int, c store.Camera, pass string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.gen != gen {
		return
	}
	p.timer = nil
	ctx, cancel := context.WithTimeout(context.Background(), ptzTimeout)
	defer cancel()
	if err := s.ctl.Move(ctx, c, pass, foscam.Stop); err != nil {
		s.log.Warn("no pude parar la cámara", "camera", c.Name, "err", err)
	}
}
