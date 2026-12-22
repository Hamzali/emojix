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
	defaultReadTimeout = 15 * time.Second
	idleTimeout        = 2 * time.Minute
	shutdownGrace      = 8 * time.Second
	healthTimeout      = 2 * time.Second

	maxBody        = 64 << 10
	maxNewGameBody = maxBody + maxOwnTextInUTF16*maxURLEncodedBytesPerUTF16
)

type Option func(*webServer)

func WithHealthCheck(check func(context.Context) error) Option {
	return func(e *webServer) { e.checkHealth = check }
}

func (e *webServer) handler() http.Handler {
	routes := withWebHeaders(http.NewCrossOriginProtection().Handler(e.mux()))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limit := int64(maxBody)
		if r.URL.Path == "/game/new" {
			limit = maxNewGameBody
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		routes.ServeHTTP(w, r)
	})
}

func (e *webServer) Serve(ctx context.Context, ln net.Listener) error {
	e.stopping = ctx
	srv := &http.Server{
		Handler:     e.handler(),
		ReadTimeout: e.readTimeout,
		IdleTimeout: idleTimeout,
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

func (e *webServer) untilShutdown(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		defer context.AfterFunc(e.stopping, cancel)()
		next(w, r.WithContext(ctx))
	}
}

func (e *webServer) Healthz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	ctx, cancel := context.WithTimeout(r.Context(), healthTimeout)
	defer cancel()
	if err := e.checkHealth(ctx); err != nil {
		log.Printf("health check failed: %v", err)
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	_, _ = w.Write([]byte("ok\n"))
}
