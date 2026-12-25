package foscam

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/lucas-maceda/picameras/internal/store"
)

type fake struct {
	mu   sync.Mutex
	cmds []string
	devs string // cuerpo de getDevState
}

func (f *fake) handler(pass string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("usr") != "admin" || q.Get("pwd") != pass {
			fmt.Fprint(w, "<CGI_Result><result>-2</result></CGI_Result>")
			return
		}
		f.mu.Lock()
		f.cmds = append(f.cmds, q.Get("cmd"))
		f.mu.Unlock()
		body := ""
		switch q.Get("cmd") {
		case "getDevState":
			body = f.devs
		case "getProductAllInfo":
			body = "<ptFlag>1</ptFlag>"
		}
		fmt.Fprintf(w, "<CGI_Result><result>0</result>%s</CGI_Result>", body)
	}
}

func start(t *testing.T, h http.Handler) (*Client, store.Camera) {
	t.Helper()
	s := httptest.NewTLSServer(h)
	t.Cleanup(s.Close)
	u, _ := url.Parse(s.URL)
	host, port, _ := net.SplitHostPort(u.Host)
	c := New()
	c.port = port
	return c, store.Camera{Kind: "rtsp", Host: host, Path: "/videoMain", Username: "admin"}
}

func TestStatus(t *testing.T) {
	const pass = "a&b=c d#1"
	cases := []struct {
		dev  string
		want Status
	}{
		{"<record>0</record><sdState>1</sdState><sdFreeSpace>1000k</sdFreeSpace><sdTotalSpace>4000k</sdTotalSpace>",
			Status{PTZ: true, SD: SD{State: "ok", Total: 4000 * 1024, Free: 1000 * 1024}}},
		{"<record>1</record><sdState>2</sdState><sdFreeSpace>0k</sdFreeSpace><sdTotalSpace>4000k</sdTotalSpace>",
			Status{PTZ: true, Recording: true, SD: SD{State: "readonly", Total: 4000 * 1024}}},
		{"<sdState>0</sdState><sdFreeSpace>0k</sdFreeSpace><sdTotalSpace>0k</sdTotalSpace>",
			Status{PTZ: true, SD: SD{State: "none"}}},
		{"<sdState>1</sdState><sdFreeSpace>basura</sdFreeSpace><sdTotalSpace>-5k</sdTotalSpace>",
			Status{PTZ: true, SD: SD{State: "unknown"}}},
	}
	for i, tc := range cases {
		c, cam := start(t, (&fake{devs: tc.dev}).handler(pass))
		got, err := c.Status(context.Background(), cam, pass)
		if err != nil || got != tc.want {
			t.Errorf("caso %d: %+v, %v; esperaba %+v", i, got, err, tc.want)
		}
	}
}

func TestMove(t *testing.T) {
	f := &fake{}
	c, cam := start(t, f.handler("x"))
	for _, a := range []string{"up", "down-left", Center, Stop} {
		if err := c.Move(context.Background(), cam, "x", a); err != nil {
			t.Fatal(a, err)
		}
	}
	for _, a := range []string{"", "ptzMoveUp", "changePassword", "up&cmd=reboot"} {
		if c.Move(context.Background(), cam, "x", a) == nil {
			t.Errorf("acción %q aceptada", a)
		}
	}
	if got := strings.Join(f.cmds, " "); got != "ptzMoveUp ptzMoveBottomLeft ptzReset ptzStopRun" {
		t.Fatalf("a la cámara ha llegado: %s", got)
	}
}

// Ni con la cámara apagada, ni con una contraseña mala, ni con una redirección sale la contraseña.
func TestPasswordNeverLeaks(t *testing.T) {
	const pass = "Secreta2026"
	elsewhere := false
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { elsewhere = true }))
	defer other.Close()
	redirect, camR := start(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/?"+r.URL.RawQuery, http.StatusFound)
	}))
	bad, camB := start(t, (&fake{}).handler("otra"))
	off, camO := start(t, http.NotFoundHandler())
	off.port = "1"
	for name, tc := range map[string]struct {
		c   *Client
		cam store.Camera
	}{"redirección": {redirect, camR}, "mala": {bad, camB}, "apagada": {off, camO}} {
		_, err := tc.c.Status(context.Background(), tc.cam, pass)
		if err == nil {
			t.Fatalf("%s: esperaba un error", name)
		}
		if strings.Contains(err.Error(), pass) || strings.Contains(err.Error(), "pwd") {
			t.Errorf("%s: el error lleva la contraseña: %v", name, err)
		}
	}
	if elsewhere {
		t.Error("ha seguido una redirección con la contraseña")
	}
}

// Una cámara que solo hable HTTP se queda sin mandos: la contraseña no viaja en claro.
func TestNeverPlainHTTP(t *testing.T) {
	seen := false
	s := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { seen = true }))
	defer s.Close()
	u, _ := url.Parse(s.URL)
	host, port, _ := net.SplitHostPort(u.Host)
	c := New()
	c.port = port
	cam := store.Camera{Kind: "rtsp", Host: host, Path: "/videoMain", Username: "admin"}
	if c.Move(context.Background(), cam, "x", "up") == nil || seen {
		t.Fatal("ha hablado HTTP sin cifrar")
	}
}

func TestSupportsOnlyFoscam(t *testing.T) {
	for _, tc := range []struct {
		cam  store.Camera
		want bool
	}{
		{store.Camera{Kind: "rtsp", Path: "/videoMain"}, true},
		{store.Camera{Kind: "rtsp", Path: "/videosub"}, true},
		{store.Camera{Kind: "rtsp", Path: "/stream1"}, false},
		{store.Camera{Kind: "http", Path: "/videoMain"}, false},
	} {
		if Supports(tc.cam) != tc.want {
			t.Errorf("%+v", tc.cam)
		}
	}
	if err := New().Move(context.Background(), store.Camera{Kind: "rtsp", Host: "192.0.2.10", Path: "/stream1"}, "x", "up"); err == nil {
		t.Error("manda credenciales a una cámara de otra marca")
	}
}
