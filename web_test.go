package emojix

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"
)

func TestManifest_picturesHaveTheStatedSizes(t *testing.T) {
	type picture struct{ Src, Sizes, Type, Purpose string }
	var manifest struct{ Icons, Screenshots []picture }
	if err := json.Unmarshal(getStatic(t, "/site.webmanifest", nil).Body.Bytes(), &manifest); err != nil {
		t.Fatal(err)
	}
	if len(manifest.Icons) == 0 || len(manifest.Screenshots) == 0 {
		t.Fatalf("%d icons, %d screenshots", len(manifest.Icons), len(manifest.Screenshots))
	}
	for _, p := range append(manifest.Icons, manifest.Screenshots...) {
		w := getStatic(t, p.Src, nil)
		if w.Code != http.StatusOK || w.Header().Get("Content-Type") != p.Type {
			t.Errorf("%s: status %d, %s", p.Src, w.Code, w.Header().Get("Content-Type"))
			continue
		}
		if p.Type == "image/png" {
			if got := pngSize(t, w.Body); got != p.Sizes {
				t.Errorf("%s is %s, the manifest says %s", p.Src, got, p.Sizes)
			}
		}
	}
}

func TestOffline_everythingThePageNeedsIsKept(t *testing.T) {
	kept := getStatic(t, "/sw.js", nil).Body.String()
	page := request(fakeUsecase{}, "GET", "/offline", "", nil).Body.String()
	needs := regexp.MustCompile(`(?:<script[^>]*src|<link rel="(?:stylesheet|preload|modulepreload)" href)="([^"]+)"`).FindAllStringSubmatch(page, -1)
	if len(needs) < 5 {
		t.Fatalf("the offline page asks for %v", needs)
	}
	for _, m := range needs {
		if !strings.Contains(kept, `"`+m[1]+`"`) {
			t.Errorf("%s is missing without internet", m[1])
		}
	}
}

func TestUnknownAddress_isNotFound(t *testing.T) {
	for _, path := range []string{"/nope", "/llms.txt", "/.well-known/nope"} {
		if w := request(fakeUsecase{}, "GET", path, "", nil); w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), "Back home") {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
}

func TestMachines_seeTheHomePageWithoutBecomingPlayers(t *testing.T) {
	w := newRtWorld(t, calmTimings)
	for _, headers := range []http.Header{
		{"User-Agent": {"Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)"}, "Accept": {"text/html"}},
		{"User-Agent": {"curl/8.17.0"}, "Accept": {"*/*"}},
	} {
		r, _ := http.NewRequest("GET", w.ts.URL+"/", nil)
		r.Header = headers
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		page, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		wantOnPage(t, "home", string(page), "New game", `<link rel="canonical" href="`+w.ts.URL+`/"`, `property="og:image"`)
		if strings.Contains(string(page), "noindex") {
			t.Error("the home page hides from search")
		}
		if n := queryInt(t, w.db, `SELECT COUNT(*) FROM users`); n != 0 || len(resp.Cookies()) != 0 {
			t.Errorf("%d players, cookies %v", n, resp.Cookies())
		}
	}
}

func TestCompression(t *testing.T) {
	zipped := http.Header{"Accept-Encoding": {"gzip, br"}}
	plain := getStatic(t, "/static/style/game.css", nil)
	small := getStatic(t, "/static/style/game.css", zipped)
	if small.Header().Get("Content-Encoding") != "gzip" || small.Body.Len() >= plain.Body.Len()/2 || unzip(t, small.Body) != plain.Body.String() {
		t.Errorf("game.css: %d of %d bytes, %v", small.Body.Len(), plain.Body.Len(), small.Header())
	}
	if etag := small.Header().Get("ETag"); etag == plain.Header().Get("ETag") {
		t.Errorf("both forms have the ETag %s", etag)
	}
	if picture := getStatic(t, "/static/asset/og.png", zipped); picture.Header().Get("Content-Encoding") != "" {
		t.Error("a png is compressed twice")
	}
	page := request(fakeUsecase{}, "GET", "/offline", "", map[string]string{"Accept-Encoding": "gzip"})
	if page.Header().Get("Content-Encoding") != "gzip" || !strings.Contains(unzip(t, page.Body), "</html>") {
		t.Errorf("page: %v", page.Header())
	}
}

func unzip(t *testing.T, body io.Reader) string {
	t.Helper()
	r, err := gzip.NewReader(body)
	if err != nil {
		t.Fatal(err)
	}
	text, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

func pngSize(t *testing.T, body io.Reader) string {
	t.Helper()
	c, err := png.DecodeConfig(body)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%dx%d", c.Width, c.Height)
}
