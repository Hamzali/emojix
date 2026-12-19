package emojix

import (
	"bufio"
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"emojix/usecase"
)

// idleStream is a usecase whose game never sends an update.
type idleStream struct{ usecase.EmojixUsecase }

func (idleStream) GameUpdates(ctx context.Context, _, _ string, _ usecase.GameUpdateHandler) error {
	<-ctx.Done()
	return nil
}

func TestServe_shutdownEndsOpenStreams(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := NewWebServer(idleStream{}, NewHTMLView())
	srv.kickDelay = time.Hour

	ctx, shutdown := context.WithCancel(context.Background())
	defer shutdown()
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx, ln) }()

	req, _ := http.NewRequest(http.MethodGet, "http://"+ln.Addr().String()+"/game/g1/sse", nil)
	req.AddCookie(&http.Cookie{Name: userIdCookieKey, Value: "u1"})
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if line, err := bufio.NewReader(resp.Body).ReadString('\n'); err != nil || line != "event: init\n" {
		t.Fatalf("stream did not open: %q, %v", line, err)
	}

	start := time.Now()
	shutdown()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Serve: %v", err)
		}
		if took := time.Since(start); took > shutdownGrace/2 {
			t.Errorf("shutdown took %v, the stream held it up", took)
		}
	case <-time.After(shutdownGrace + 5*time.Second):
		t.Fatal("shutdown hung on an open stream")
	}
}

func TestHealthz(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want int
	}{
		{"db ok", nil, http.StatusOK},
		{"db down", errors.New("secret detail"), http.StatusServiceUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := NewWebServer(nil, nil, WithHealthCheck(func(context.Context) error { return tc.err }))
			w := httptest.NewRecorder()
			srv.mux().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/healthz", nil))
			if w.Code != tc.want {
				t.Errorf("status %d, want %d", w.Code, tc.want)
			}
			if strings.Contains(w.Body.String(), "secret") {
				t.Errorf("error leaked to the client: %q", w.Body.String())
			}
		})
	}
}
