package emojix

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"time"
)

const (
	// shutdownGrace is how long running requests get to finish. Streams are
	// told to end right away and do not use it up.
	shutdownGrace      = 8 * time.Second
	healthTimeout      = 2 * time.Second
	defaultReadTimeout = 15 * time.Second
	maxBody            = 64 << 10
	// maxNewGameBody fits a lobby form with maxOwnText characters, which take up
	// to 9 bytes each when sent.
	maxNewGameBody = 256 << 10
)

type Option func(*webServer)

// WithHealthCheck sets what GET /healthz checks.
func WithHealthCheck(check func(context.Context) error) Option {
	return func(e *webServer) { e.healthCheck = check }
}

// handler is the router with a cap on request bodies: the game only takes
// short forms, except for the words a player can type for a new game.
func (e *webServer) handler() http.Handler {
	mux := e.mux()
	short, newGame := http.MaxBytesHandler(mux, maxBody), http.MaxBytesHandler(mux, maxNewGameBody)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/game/new" {
			newGame.ServeHTTP(w, r)
			return
		}
		short.ServeHTTP(w, r)
	})
}

// Serve handles requests on ln until ctx is done, then shuts down cleanly.
func (e *webServer) Serve(ctx context.Context, ln net.Listener) error {
	e.stopping = ctx
	srv := &http.Server{
		Handler: e.handler(),
		// Streams lift ReadTimeout for themselves, see longLived. There is no
		// WriteTimeout, as it would cut them off.
		ReadTimeout: e.readTimeout,
		IdleTimeout: 2 * time.Minute,
	}

	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	select {
	case err := <-served:
		return err
	case <-ctx.Done():
	}

	graceCtx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
	defer cancel()
	if err := srv.Shutdown(graceCtx); err != nil {
		log.Printf("shutdown: dropping unfinished requests: %v", err)
		_ = srv.Close()
	}
	if err := <-served; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// longLived wraps a stream: it may outlive ReadTimeout, and it ends when the
// server stops, as Shutdown would wait forever for it. Ordinary requests are
// left alone so they can complete.
func (e *webServer) longLived(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// net/http already does this for requests without a body, but does not
		// promise it. The error only means there is no deadline to lift.
		_ = http.NewResponseController(w).SetReadDeadline(time.Time{})
		if e.stopping != nil {
			ctx, cancel := context.WithCancel(r.Context())
			defer cancel()
			defer context.AfterFunc(e.stopping, cancel)()
			r = r.WithContext(ctx)
		}
		next(w, r)
	}
}

func (e *webServer) Healthz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if e.healthCheck != nil {
		ctx, cancel := context.WithTimeout(r.Context(), healthTimeout)
		defer cancel()
		if err := e.healthCheck(ctx); err != nil {
			log.Printf("health check failed: %v", err)
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
	}
	_, _ = w.Write([]byte("ok\n"))
}
