package emojix

import (
	"crypto/sha512"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func getStatic(t *testing.T, path string, header http.Header) *httptest.ResponseRecorder {
	t.Helper()
	withoutTheRepoAtHand(t)
	r := httptest.NewRequest(http.MethodGet, path, nil)
	for k, v := range header {
		r.Header[k] = v
	}
	w := httptest.NewRecorder()
	(&webServer{}).mux().ServeHTTP(w, r)
	return w
}

func TestStatic_servedFromBinary(t *testing.T) {
	for path, contentType := range map[string]string{
		"/static/style/base.css": "text/css",
		"/site.webmanifest":      "application/manifest+json",
		"/favicon.ico":           "image/x-icon",
		"/icon.svg":              "image/svg+xml",
		"/apple-touch-icon.png":  "image/png",
		"/robots.txt":            "text/plain",
	} {
		w := getStatic(t, path, nil)
		if w.Code != http.StatusOK || w.Body.Len() == 0 {
			t.Errorf("%s: status %d, %d bytes", path, w.Code, w.Body.Len())
		}
		if got := w.Header().Get("Content-Type"); !strings.HasPrefix(got, contentType) {
			t.Errorf("%s: Content-Type %q, want %q", path, got, contentType)
		}
	}
}

func TestStatic_vendoredScriptsAreUnmodified(t *testing.T) {
	publishedOnJsDelivr := map[string]string{
		"/static/script/htmx-2.0.8.min.js":         "/TgkGk7p307TH7EXJDuUlgG3Ce1UVolAOFopFekQkkXihi5u/6OCvVKyz1W+idaz",
		"/static/script/htmx-ext-sse-2.2.4.min.js": "A986SAtodyH8eg8x8irJnYUk7i9inVQqYigD6qZ9evobksGNIXfeFvDwLSHcp31N",
	}
	for path, want := range publishedOnJsDelivr {
		sum := sha512.Sum384(getStatic(t, path, nil).Body.Bytes())
		if got := base64.StdEncoding.EncodeToString(sum[:]); got != want {
			t.Errorf("%s: sha384 %s, want %s", path, got, want)
		}
	}
}

func TestPages_loadEverythingFromThisServer(t *testing.T) {
	sources := regexp.MustCompile(`(?:\ssrc|<link[^>]*\shref)="(?:{{ static ")?([^"{]*)"|url\(([^)]*)\)`)
	files, err := filepath.Glob("template/*.gohtml")
	if err != nil {
		t.Fatal(err)
	}
	styles, _ := filepath.Glob("static/style/*.css")
	texts := map[string][]byte{}
	for _, file := range append(files, styles...) {
		if texts[file], err = os.ReadFile(file); err != nil {
			t.Fatal(err)
		}
	}
	found := 0
	for file, text := range texts {
		for _, m := range sources.FindAllStringSubmatch(string(text), -1) {
			ref := strings.Trim(m[1]+m[2], `"'`)
			if strings.Contains(ref, "//") {
				t.Errorf("%s loads %s from another server: the page waits for it, and the player's address goes there", file, ref)
				continue
			}
			if ref == "" {
				continue
			}
			if !strings.HasPrefix(ref, "/") {
				ref = asset(strings.TrimPrefix(ref, "../"))
			}
			found++
			if w := getStatic(t, ref, nil); w.Code != http.StatusOK || w.Header().Get("Content-Type") == "application/octet-stream" {
				t.Errorf("%s: %s gives %d %s", file, ref, w.Code, w.Header().Get("Content-Type"))
			}
		}
	}
	if found == 0 {
		t.Fatal("no static files referenced")
	}
}

func TestStatic_revalidatesSoUpdatesShowAtOnce(t *testing.T) {
	first := getStatic(t, "/static/style/base.css", nil)
	etag := first.Header().Get("ETag")
	if etag == "" || first.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("want an ETag and no-cache, got %v", first.Header())
	}
	again := getStatic(t, "/static/style/base.css", http.Header{"If-None-Match": {etag}})
	if again.Code != http.StatusNotModified {
		t.Errorf("unchanged file: status %d, want 304", again.Code)
	}
}

func TestStatic_filesOfThisVersionAreKept(t *testing.T) {
	for _, file := range []string{spriteURL, asset("style/game.css")} {
		if got := getStatic(t, file, nil); got.Code != http.StatusOK || !strings.Contains(got.Header().Get("Cache-Control"), "immutable") {
			t.Errorf("%s: status %d, Cache-Control %q", file, got.Code, got.Header().Get("Cache-Control"))
		}
	}
	old := getStatic(t, "/static/0123456789abcdef/style/game.css", nil)
	if got := old.Header().Get("Cache-Control"); old.Code != http.StatusOK || got != "no-cache" {
		t.Errorf("a page from before the update: status %d, Cache-Control %q", old.Code, got)
	}
}

func TestStatic_noDirectoryListing(t *testing.T) {
	for _, path := range []string{"/static/", "/static/style", "/static/style/", "/static/nope.css"} {
		if w := getStatic(t, path, nil); w.Code != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", path, w.Code)
		}
	}
}

func withoutTheRepoAtHand(t *testing.T) {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
}
