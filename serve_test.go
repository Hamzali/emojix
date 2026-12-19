package emojix

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"emojix/model"
	"emojix/usecase"
)

// startServer runs srv on a free port until the returned shutdown is called.
func startServer(t *testing.T, srv *webServer) (addr string, shutdown func(), done chan error) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	done = make(chan error, 1)
	go func() { done <- srv.Serve(ctx, ln) }()
	return ln.Addr().String(), cancel, done
}

func get(t *testing.T, url string) (*http.Response, error) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(&http.Cookie{Name: userIdCookieKey, Value: "u1"})
	req.AddCookie(&http.Cookie{Name: nicknameCookieKey, Value: "ann"})
	return http.DefaultClient.Do(req)
}

// slowIndex is a usecase whose home page waits for release.
type slowIndex struct {
	usecase.EmojixUsecase
	entered, release chan struct{}
}

func (slowIndex) GetUser(context.Context, string) (model.User, error) { return model.User{}, nil }

func (s slowIndex) ListWordLists(ctx context.Context) ([]model.WordList, error) {
	close(s.entered)
	select {
	case <-s.release:
		return nil, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestServe_shutdownLetsRunningRequestFinish(t *testing.T) {
	uc := slowIndex{entered: make(chan struct{}), release: make(chan struct{})}
	addr, shutdown, done := startServer(t, NewWebServer(uc, NewHTMLView()))

	status := make(chan int, 1)
	go func() {
		resp, err := get(t, "http://"+addr+"/")
		if err != nil {
			status <- 0
			return
		}
		resp.Body.Close()
		status <- resp.StatusCode
	}()

	<-uc.entered
	shutdown()
	time.Sleep(100 * time.Millisecond) // let the shutdown reach the request
	close(uc.release)
	if got := <-status; got != http.StatusOK {
		t.Errorf("request during shutdown: status %d, want 200 (0: cut off)", got)
	}
	if err := <-done; err != nil {
		t.Errorf("Serve: %v", err)
	}
}

// streamPlayer is a usecase where everybody may open a game's stream.
type streamPlayer struct{ usecase.EmojixUsecase }

func (streamPlayer) GetUser(context.Context, string) (model.User, error) { return model.User{}, nil }
func (streamPlayer) CheckPlayer(context.Context, string, string) error   { return nil }

// lateStream is a usecase whose game sends one update after a delay.
type lateStream struct {
	streamPlayer
	delay time.Duration
}

func (s lateStream) GameUpdates(ctx context.Context, _, _ string, send usecase.GameUpdateHandler) error {
	select {
	case <-time.After(s.delay):
		return send("late", "x")
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestServe_readTimeoutSparesStreams(t *testing.T) {
	srv := NewWebServer(lateStream{delay: 600 * time.Millisecond}, NewHTMLView())
	srv.kickDelay = time.Hour
	srv.readTimeout = 200 * time.Millisecond
	addr, _, _ := startServer(t, srv)

	resp, err := get(t, "http://"+addr+"/game/g1/sse")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), "event: late") {
		t.Errorf("stream was cut by the read timeout, got %q", body)
	}
}

func TestServe_cutsSlowBody(t *testing.T) {
	srv := NewWebServer(slowIndex{}, NewHTMLView())
	srv.readTimeout = 200 * time.Millisecond
	addr, _, _ := startServer(t, srv)

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_, _ = io.WriteString(conn, "POST /game/new HTTP/1.1\r\nHost: x\r\nCookie: userid=u1; nickname=ann\r\n"+
		"Content-Type: application/x-www-form-urlencoded\r\nContent-Length: 1000\r\n\r\nlist-id=")
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.ReadAll(conn); err != nil {
		t.Errorf("server kept waiting for the body: %v", err)
	}
}

func TestHandler_limitsBodySize(t *testing.T) {
	srv := NewWebServer(slowIndex{}, NewHTMLView()) // reaching InitGame would panic
	r := httptest.NewRequest(http.MethodPost, "/game/new", strings.NewReader("list-id="+strings.Repeat("x", maxBody)))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.AddCookie(&http.Cookie{Name: userIdCookieKey, Value: "u1"})
	r.AddCookie(&http.Cookie{Name: nicknameCookieKey, Value: "ann"})
	w := httptest.NewRecorder()
	srv.handler().ServeHTTP(w, r)
	if w.Code < 400 {
		t.Errorf("oversized body accepted with status %d", w.Code)
	}
}

// idleStream is a usecase whose game never sends an update.
type idleStream struct{ streamPlayer }

func (idleStream) GameUpdates(ctx context.Context, _, _ string, _ usecase.GameUpdateHandler) error {
	<-ctx.Done()
	return nil
}

func TestServe_shutdownEndsOpenStreams(t *testing.T) {
	srv := NewWebServer(idleStream{}, NewHTMLView())
	srv.kickDelay = time.Hour
	addr, shutdown, done := startServer(t, srv)

	resp, err := get(t, "http://"+addr+"/game/g1/sse")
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
