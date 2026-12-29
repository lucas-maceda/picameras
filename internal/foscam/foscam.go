// Package foscam maneja lo que las cámaras Foscam HD ofrecen aparte del vídeo: el movimiento (PTZ) y el estado de
// la tarjeta SD, por su API CGI.
//
// Esa API lleva el usuario y la contraseña en la propia URL. Por eso solo se habla con ella por HTTPS, sin
// alternativa en HTTP, y ningún error que salga de aquí incluye la URL.
package foscam

import (
	"context"
	"crypto/tls"
	"encoding/xml"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/lucas-maceda/picameras/internal/camera"
	"github.com/lucas-maceda/picameras/internal/store"
)

// httpsPort es el puerto HTTPS de serie. Es variable para poder probar con una cámara falsa (-ldflags -X).
var httpsPort = "443"

// Acciones de movimiento: lista cerrada. Lo que llega del navegador es la clave; a la cámara solo va el valor.
var moves = map[string]string{
	"up":         "ptzMoveUp",
	"down":       "ptzMoveDown",
	"left":       "ptzMoveLeft",
	"right":      "ptzMoveRight",
	"up-left":    "ptzMoveTopLeft",
	"up-right":   "ptzMoveTopRight",
	"down-left":  "ptzMoveBottomLeft",
	"down-right": "ptzMoveBottomRight",
	"center":     "ptzReset",
	"stop":       "ptzStopRun",
}

// Stop detiene el movimiento; Center vuelve al centro (la cámara se para sola al llegar).
const (
	Stop   = "stop"
	Center = "center"
)

// ValidMove indica si la acción existe.
func ValidMove(action string) bool {
	_, ok := moves[action]
	return ok
}

// Supports indica si una cámara se maneja con esta API. Se decide por las rutas de vídeo propias de Foscam, para no
// mandar nunca las credenciales de una cámara de otra marca a una API que no es la suya.
func Supports(c store.Camera) bool {
	return c.Kind == camera.KindRTSP && (strings.EqualFold(c.Path, "/videoMain") || strings.EqualFold(c.Path, "/videoSub"))
}

// SD es el estado de la tarjeta. Los tamaños van en bytes.
type SD struct {
	State string `json:"state"` // none, ok, readonly o unknown
	Total int64  `json:"total"`
	Free  int64  `json:"free"`
}

// Status es lo que se enseña de una cámara.
type Status struct {
	PTZ       bool `json:"ptz"`
	Recording bool `json:"recording"`
	SD        SD   `json:"sd"`
}

// Client habla con las cámaras.
type Client struct {
	http *http.Client
	port string
}

// New crea el cliente.
func New() *Client {
	// Estas cámaras no pasan de TLS 1.0 y su certificado es autofirmado (y el mismo en muchas), así que no hay nada
	// que verificar. Protege de quien escucha en la red, no de quien suplante a la cámara. Ver SECURITY.md.
	tr := &http.Transport{
		Proxy:               nil,
		DialContext:         (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
		TLSHandshakeTimeout: 6 * time.Second,
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true, //nolint:gosec
			MinVersion:         tls.VersionTLS10,
		},
		MaxIdleConnsPerHost: 2,
		IdleConnTimeout:     30 * time.Second,
	}
	return &Client{
		port: httpsPort,
		http: &http.Client{
			Transport: tr,
			Timeout:   10 * time.Second,
			// Una redirección llevaría la contraseña a otro sitio.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

type reply struct {
	Result  *int   `xml:"result"`
	SDState int    `xml:"sdState"`
	SDFree  string `xml:"sdFreeSpace"`
	SDTotal string `xml:"sdTotalSpace"`
	Record  int    `xml:"record"`
	PTFlag  int    `xml:"ptFlag"`
}

func (c *Client) call(ctx context.Context, cam store.Camera, pass, cmd string) (reply, error) {
	var out reply
	if !Supports(cam) || !camera.ValidHost(cam.Host) {
		return out, errors.New("esta cámara no tiene mandos compatibles")
	}
	q := url.Values{"cmd": {cmd}, "usr": {cam.Username}, "pwd": {pass}}
	u := url.URL{Scheme: "https", Host: net.JoinHostPort(cam.Host, c.port), Path: "/cgi-bin/CGIProxy.fcgi",
		RawQuery: q.Encode()}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return out, errors.New("dirección de la cámara no válida")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		// El error de net/http lleva la URL entera, con la contraseña: no se propaga.
		var ne net.Error
		if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()) {
			return out, errors.New("la cámara no ha respondido a tiempo")
		}
		return out, errors.New("no puedo conectar con los mandos de la cámara (HTTPS, puerto " + c.port + ")")
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil || resp.StatusCode != http.StatusOK || xml.Unmarshal(body, &out) != nil || out.Result == nil {
		return out, errors.New("la cámara ha contestado algo que no entiendo")
	}
	switch *out.Result {
	case 0:
		return out, nil
	case -2:
		return out, errors.New("la cámara rechaza el usuario o la contraseña")
	case -3:
		return out, errors.New("ese usuario de la cámara no tiene permiso para los mandos")
	default:
		return out, errors.New("la cámara no ha podido hacerlo (código " + strconv.Itoa(*out.Result) + ")")
	}
}

// Move mueve la cámara, la para o la centra.
func (c *Client) Move(ctx context.Context, cam store.Camera, pass, action string) error {
	cmd, ok := moves[action]
	if !ok {
		return errors.New("movimiento no válido")
	}
	_, err := c.call(ctx, cam, pass, cmd)
	return err
}

// Status lee la tarjeta SD y si la cámara se mueve.
func (c *Client) Status(ctx context.Context, cam store.Camera, pass string) (Status, error) {
	var st Status
	dev, err := c.call(ctx, cam, pass, "getDevState")
	if err != nil {
		return st, err
	}
	st.Recording = dev.Record == 1
	st.SD = SD{State: "unknown"}
	switch dev.SDState {
	case 0:
		st.SD.State = "none"
	case 1, 2:
		total, okT := kilobytes(dev.SDTotal)
		free, okF := kilobytes(dev.SDFree)
		if okT && okF && total > 0 && free <= total {
			st.SD = SD{State: "ok", Total: total, Free: free}
			if dev.SDState == 2 {
				st.SD.State = "readonly"
			}
		}
	}
	info, err := c.call(ctx, cam, pass, "getProductAllInfo")
	if err != nil {
		return st, err
	}
	st.PTZ = info.PTFlag == 1
	return st, nil
}

// kilobytes convierte «30244864k» a bytes.
func kilobytes(s string) (int64, bool) {
	n, err := strconv.ParseInt(strings.TrimSuffix(strings.ToLower(strings.TrimSpace(s)), "k"), 10, 64)
	if err != nil || n < 0 || n > 1<<40 {
		return 0, false
	}
	return n * 1024, true
}
