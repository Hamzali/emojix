package emojix

import (
	"crypto/sha256"
	"embed"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
)

//go:embed static
var staticFS embed.FS

//go:embed database/migrations/*.sql database/seed.sql
var databaseFS embed.FS

var (
	staticETags = etagsOfStaticFiles()
	spriteURL   = versioned("/static/asset/emojis.svg")
	mascotsURL  = versioned("/static/asset/mascots.svg")
)

func versioned(name string) string { return name + "?v=" + strings.Trim(staticETags[name], `"`) }

func DatabaseFS() fs.FS {
	sub, err := fs.Sub(databaseFS, "database")
	if err != nil {
		panic(err)
	}
	return sub
}

func TemplateFS() fs.FS { return templateFS }

func etagsOfStaticFiles() map[string]string {
	etags := map[string]string{}
	err := fs.WalkDir(staticFS, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		content, err := staticFS.ReadFile(name)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(content)
		etags["/"+name] = fmt.Sprintf(`"%x"`, sum[:8])
		return nil
	})
	if err != nil {
		panic(err)
	}
	return etags
}

func staticHandler() http.Handler {
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")
	_ = mime.AddExtensionType(".woff2", "font/woff2")

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := path.Clean(r.URL.Path)
		etag, ok := staticETags[name]
		if !ok || name != r.URL.Path {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("ETag", etag)
		w.Header().Set("Cache-Control", "no-cache")
		if uri := r.URL.RequestURI(); uri == spriteURL || uri == mascotsURL {
			w.Header().Set("Cache-Control", "max-age=31536000, immutable")
		}
		http.ServeFileFS(w, r, staticFS, name[1:])
	})
}
