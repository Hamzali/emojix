package emojix

import (
	"crypto/sha512"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
)

func getStatic(t *testing.T, path string, header http.Header) *httptest.ResponseRecorder {
	t.Helper()
	inEmptyDir(t)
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
		"/static/style/base.css":                  "text/css",
		"/static/site.webmanifest":                "application/manifest+json",
		"/static/asset/favicon/favicon-32x32.png": "image/png",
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

// The hashes are the ones published for these releases on jsDelivr.
func TestStatic_vendoredScriptsAreUnmodified(t *testing.T) {
	for path, want := range map[string]string{
		"/static/script/htmx-2.0.8.min.js":         "/TgkGk7p307TH7EXJDuUlgG3Ce1UVolAOFopFekQkkXihi5u/6OCvVKyz1W+idaz",
		"/static/script/htmx-ext-sse-2.2.4.min.js": "A986SAtodyH8eg8x8irJnYUk7i9inVQqYigD6qZ9evobksGNIXfeFvDwLSHcp31N",
	} {
		sum := sha512.Sum384(getStatic(t, path, nil).Body.Bytes())
		if got := base64.StdEncoding.EncodeToString(sum[:]); got != want {
			t.Errorf("%s: sha384 %s, want %s", path, got, want)
		}
	}
}

func TestPages_loadScriptsFromThisServer(t *testing.T) {
	page, err := os.ReadFile("template/base.gohtml")
	if err != nil {
		t.Fatal(err)
	}
	scripts := regexp.MustCompile(`<script[^>]*\ssrc="([^"]*)"`).FindAllStringSubmatch(string(page), -1)
	if len(scripts) == 0 {
		t.Fatal("no scripts found")
	}
	for _, m := range scripts {
		if w := getStatic(t, m[1], nil); w.Code != http.StatusOK {
			t.Errorf("%s: status %d", m[1], w.Code)
		}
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

func TestStatic_noDirectoryListing(t *testing.T) {
	for _, path := range []string{"/static/", "/static/style", "/static/style/", "/static/nope.css"} {
		if w := getStatic(t, path, nil); w.Code != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", path, w.Code)
		}
	}
}

// inEmptyDir proves that nothing is read from the repo at run time.
func inEmptyDir(t *testing.T) {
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
