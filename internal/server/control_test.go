package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lucas-maceda/picameras/internal/foscam"
	"github.com/lucas-maceda/picameras/internal/store"
)

type fakeControl struct {
	mu    sync.Mutex
	moves []string
	pass  string
	fail  bool
}

func (f *fakeControl) Status(_ context.Context, _ store.Camera, pass string) (foscam.Status, error) {
	if f.fail {
		return foscam.Status{}, errors.New("la cámara no ha respondido a tiempo")
	}
	f.pass = pass
	return foscam.Status{PTZ: true, SD: foscam.SD{State: "ok", Total: 100, Free: 25}}, nil
}

func (f *fakeControl) Move(_ context.Context, _ store.Camera, _, action string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.moves = append(f.moves, action)
	if f.fail {
		return errors.New("la cámara no ha respondido a tiempo")
	}
	return nil
}

func (f *fakeControl) seen() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.moves, " ")
}

func (e *env) addCamera(tok, path string) string {
	w := e.do("POST", "/api/cameras", map[string]any{"name": "Patio", "kind": "rtsp", "host": "192.0.2.10",
		"path": path, "username": "admin", "password": "ClaveDeLaCamara"}, withCookie(tok))
	var c struct {
		ID       string `json:"id"`
		Controls bool   `json:"controls"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &c); err != nil || c.ID == "" {
		e.t.Fatalf("alta: %d %s", w.Code, w.Body)
	}
	if c.Controls != strings.HasPrefix(path, "/video") {
		e.t.Fatalf("controls=%v con la ruta %s", c.Controls, path)
	}
	return c.ID
}

func TestStatusAndMove(t *testing.T) {
	e := newEnv(t)
	tok := e.setup()
	id := e.addCamera(tok, "/videoMain")
	w := e.do("GET", "/api/cameras/"+id+"/status", nil, withCookie(tok))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"free":25`) || strings.Contains(w.Body.String(), "ClaveDeLaCamara") {
		t.Fatalf("estado: %d %s", w.Code, w.Body)
	}
	if e.ctl.pass != "ClaveDeLaCamara" {
		t.Fatal("la contraseña no llega descifrada al control")
	}
	for _, a := range []string{"left", "stop"} {
		if w := e.do("POST", "/api/cameras/"+id+"/ptz", map[string]string{"action": a}, withCookie(tok)); w.Code != 200 {
			t.Fatalf("%s: %d %s", a, w.Code, w.Body)
		}
	}
	for _, a := range []string{"", "ptzReset", "reboot"} {
		if w := e.do("POST", "/api/cameras/"+id+"/ptz", map[string]string{"action": a}, withCookie(tok)); w.Code != http.StatusBadRequest {
			t.Errorf("acción %q: %d", a, w.Code)
		}
	}
	if w := e.do("POST", "/api/cameras/"+id+"/ptz", map[string]string{"action": "up"}, withCookie(tok), noCSRF()); w.Code != http.StatusForbidden {
		t.Errorf("sin cabecera anti-CSRF: %d", w.Code)
	}
	if got := e.ctl.seen(); got != "left stop" {
		t.Fatalf("órdenes: %s", got)
	}
}

func TestOtherBrandsHaveNoControls(t *testing.T) {
	e := newEnv(t)
	tok := e.setup()
	id := e.addCamera(tok, "/stream1")
	if w := e.do("GET", "/api/cameras/"+id+"/status", nil, withCookie(tok)); w.Code != http.StatusBadRequest {
		t.Errorf("estado: %d", w.Code)
	}
	if w := e.do("POST", "/api/cameras/"+id+"/ptz", map[string]string{"action": "up"}, withCookie(tok)); w.Code != http.StatusBadRequest {
		t.Errorf("mover: %d", w.Code)
	}
	if e.ctl.seen() != "" {
		t.Error("ha llegado una orden a una cámara sin mandos")
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal("no ha llegado a tiempo")
}

// Si nunca llega el «para» (se cierra el navegador), la cámara se detiene sola; y también si la orden dio error.
func TestAutoStop(t *testing.T) {
	for _, fail := range []bool{false, true} {
		e := newEnv(t)
		e.srv.ptzMaxRun = 40 * time.Millisecond
		tok := e.setup()
		id := e.addCamera(tok, "/videoMain")
		e.ctl.fail = fail
		e.do("POST", "/api/cameras/"+id+"/ptz", map[string]string{"action": "right"}, withCookie(tok))
		waitFor(t, func() bool { return e.ctl.seen() == "right stop" })
	}
}

// Tras parar o centrar no queda ninguna parada pendiente que corte el movimiento siguiente.
func TestNoStrayStop(t *testing.T) {
	e := newEnv(t)
	e.srv.ptzMaxRun = 40 * time.Millisecond
	tok := e.setup()
	id := e.addCamera(tok, "/videoMain")
	for _, a := range []string{"up", "stop", "center"} {
		e.do("POST", "/api/cameras/"+id+"/ptz", map[string]string{"action": a}, withCookie(tok))
	}
	time.Sleep(150 * time.Millisecond)
	if got := e.ctl.seen(); got != "up stop center" {
		t.Fatalf("órdenes: %s", got)
	}
}
