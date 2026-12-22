package emojix

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
)

const contentSecurityPolicy = "default-src 'self'; script-src 'self' 'unsafe-inline' 'unsafe-eval'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data:; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

func withWebHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if os.Getenv("ENV") == "prod" {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		if !acceptsGzip(r) || r.Method == http.MethodHead {
			next.ServeHTTP(w, r)
			return
		}
		zipped := &gzipWriter{ResponseWriter: w}
		defer zipped.close()
		next.ServeHTTP(zipped, r)
	})
}

type gzipWriter struct {
	http.ResponseWriter
	zip     *gzip.Writer
	started bool
}

func (g *gzipWriter) WriteHeader(status int) {
	if !g.started {
		g.started = status >= http.StatusOK
		h := g.Header()
		if h.Get("Content-Encoding") == "" && isCompressible(h.Get("Content-Type")) {
			h.Set("Vary", "Accept-Encoding")
			if status != http.StatusNoContent && status != http.StatusNotModified {
				h.Set("Content-Encoding", "gzip")
				h.Del("Content-Length")
				g.zip = gzip.NewWriter(g.ResponseWriter)
			}
		}
	}
	g.ResponseWriter.WriteHeader(status)
}

func (g *gzipWriter) Write(p []byte) (int, error) {
	if !g.started {
		g.WriteHeader(http.StatusOK)
	}
	if g.zip != nil {
		return g.zip.Write(p)
	}
	return g.ResponseWriter.Write(p)
}

func (g *gzipWriter) Unwrap() http.ResponseWriter { return g.ResponseWriter }

func (g *gzipWriter) close() {
	if g.zip != nil {
		_ = g.zip.Close()
	}
}

func (e *webServer) webRoutes(mux *http.ServeMux) {
	for path, name := range map[string]string{
		"/favicon.ico":          "asset/icon/favicon.ico",
		"/apple-touch-icon.png": "asset/icon/apple-touch-icon.png",
		"/icon.svg":             "asset/icon/icon.svg",
		"/robots.txt":           "robots.txt",
		"/site.webmanifest":     "site.webmanifest",
	} {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			serveFile(w, r, name, "public, max-age=86400")
		})
	}
	mux.HandleFunc("GET /sw.js", serveServiceWorker)
	mux.HandleFunc("GET /offline", func(w http.ResponseWriter, r *http.Request) {
		e.renderPage(w, http.StatusOK, e.view.failure, failure{Message: "Can't reach the game", Offline: true})
	})
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		e.renderPage(w, http.StatusNotFound, e.view.failure, failure{Message: "There's nothing here"})
	})
}

func serveServiceWorker(w http.ResponseWriter, r *http.Request) {
	files := []string{}
	for name := range staticFiles {
		if kind, _, _ := strings.Cut(name, "/"); kind == "script" || kind == "style" || kind == "font" && strings.HasSuffix(name, ".woff2") {
			files = append(files, asset(name))
		}
	}
	slices.Sort(files)
	list, _ := json.Marshal(files)
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	fmt.Fprintf(w, "const VERSION = %q;\nconst FILES = %s;\n%s", staticVersion, list, staticFiles["service-worker.js"].content)
}
