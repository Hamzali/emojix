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
	shutdownGrace = 8 * time.Second
	healthTimeout = 2 * time.Second
)

type Option func(*webServer)

// WithHealthCheck sets what GET /healthz checks.
func WithHealthCheck(check func(context.Context) error) Option {
	return func(e *webServer) { e.healthCheck = check }
}

// Serve handles requests on ln until ctx is done, then shuts down cleanly.
func (e *webServer) Serve(ctx context.Context, ln net.Listener) error {
	e.stopping = ctx
	srv := &http.Server{
		Handler: e.mux(),
		// No ReadTimeout or WriteTimeout: both would cut off live SSE streams.
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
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

// endOnShutdown ends a long-lived request when the server stops. Shutdown
// waits for running requests, and a stream would never finish by itself.
// Ordinary requests are left alone so they can complete.
func (e *webServer) endOnShutdown(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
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
