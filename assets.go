package emojix

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"
)

//go:embed static
var staticFS embed.FS

//go:embed database/migrations/*.sql database/seed.sql
var databaseFS embed.FS

const staticRoot = "/static/"

type staticFile struct {
	content, gzipped []byte
	contentType      string
	etag             string
}

var (
	staticFiles, staticVersion = loadStaticFiles()

	spriteURL  = asset("asset/emojis.svg")
	mascotsURL = asset("asset/mascots.svg")
)

func asset(name string) string { return staticRoot + staticVersion + "/" + name }

func mascotScripts() (urls []string) {
	for name := range staticFiles {
		if strings.HasPrefix(name, "script/mascot/") {
			urls = append(urls, asset(name))
		}
	}
	slices.Sort(urls)
	return urls
}

func DatabaseFS() fs.FS {
	sub, err := fs.Sub(databaseFS, "database")
	if err != nil {
		panic(err)
	}
	return sub
}

func TemplateFS() fs.FS { return templateFS }

func loadStaticFiles() (files map[string]staticFile, version string) {
	files = map[string]staticFile{}
	all := sha256.New()
	err := fs.WalkDir(staticFS, "static", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		content, err := staticFS.ReadFile(name)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(content)
		fmt.Fprintf(all, "%s %x\n", name, sum)
		file := staticFile{content: content, contentType: contentTypeOf(name), etag: fmt.Sprintf("%x", sum[:8])}
		if isCompressible(file.contentType) {
			var packed bytes.Buffer
			zip := gzip.NewWriter(&packed)
			_, _ = zip.Write(content)
			_ = zip.Close()
			file.gzipped = packed.Bytes()
		}
		files[strings.TrimPrefix(name, "static/")] = file
		return nil
	})
	if err != nil {
		panic(err)
	}
	return files, fmt.Sprintf("%x", all.Sum(nil)[:8])
}

func contentTypeOf(name string) string {
	switch ext := path.Ext(name); ext {
	case ".webmanifest":
		return "application/manifest+json"
	case ".woff2":
		return "font/woff2"
	case ".ico":
		return "image/x-icon"
	default:
		return mime.TypeByExtension(ext)
	}
}

func isCompressible(contentType string) bool {
	kind, _, _ := strings.Cut(contentType, ";")
	return strings.HasPrefix(kind, "text/") && kind != "text/event-stream" || strings.HasSuffix(kind, "json") || kind == "image/svg+xml"
}

func acceptsGzip(r *http.Request) bool {
	for part := range strings.SplitSeq(r.Header.Get("Accept-Encoding"), ",") {
		name, quality, _ := strings.Cut(strings.TrimSpace(part), ";")
		if name == "gzip" && strings.TrimSpace(quality) != "q=0" {
			return true
		}
	}
	return false
}

func serveStatic(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, staticRoot)
	cacheControl := "no-cache"
	if unversioned, ok := strings.CutPrefix(name, staticVersion+"/"); ok {
		name, cacheControl = unversioned, "public, max-age=31536000, immutable"
	} else if _, isFile := staticFiles[name]; !isFile {
		_, name, _ = strings.Cut(name, "/")
	}
	serveFile(w, r, name, cacheControl)
}

func serveFile(w http.ResponseWriter, r *http.Request, name, cacheControl string) {
	file, ok := staticFiles[name]
	if !ok {
		http.NotFound(w, r)
		return
	}
	content, etag := file.content, file.etag
	if file.gzipped != nil {
		w.Header().Add("Vary", "Accept-Encoding")
		if acceptsGzip(r) {
			w.Header().Set("Content-Encoding", "gzip")
			content, etag = file.gzipped, etag+"-gzip"
		}
	}
	w.Header().Set("Content-Type", file.contentType)
	w.Header().Set("Cache-Control", cacheControl)
	w.Header().Set("ETag", `"`+etag+`"`)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(content))
}
