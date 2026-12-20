package emojix

import (
	"crypto/sha256"
	"embed"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"path"
)

//go:embed static
var staticFS embed.FS

//go:embed database/migrations/*.sql database/seed.sql
var databaseFS embed.FS

// DatabaseFS holds the migrations/ directory and seed.sql, so the binary can
// set up its own database.
func DatabaseFS() fs.FS {
	sub, err := fs.Sub(databaseFS, "database")
	if err != nil {
		panic(err) // only for an invalid path, which is a constant here
	}
	return sub
}

// TemplateFS holds the page templates, for tools that need to tell the fixed
// text of a page from what a game puts there.
func TemplateFS() fs.FS { return templateFS }

// staticHandler serves the embedded files. Embedded files have no modification
// time, so each one gets an ETag from its content: browsers revalidate and get
// a cheap 304 until an update really changes the file. Anything that is not a
// file, directories included, is a 404.
func staticHandler() http.Handler {
	// Not in Go's built-in table, and a bare server has no system one.
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")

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
		panic(err) // embedded files are always readable
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := path.Clean(r.URL.Path)
		etag, ok := etags[name]
		if !ok || name != r.URL.Path {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("ETag", etag)
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, staticFS, name[1:])
	})
}
