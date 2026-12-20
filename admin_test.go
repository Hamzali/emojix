package emojix

import (
	"emojix/repository"
	"emojix/service"
	"emojix/usecase"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const adminPassword = "open sesame"

func adminServer(t *testing.T) http.Handler {
	t.Helper()
	db := newTestDB(t)
	admin := usecase.NewAdminUsecase(adminPassword, repository.NewWordRepository(db), repository.NewUnitOfWorkFactory(db), service.NewRealClock())
	return NewWebServer(fakeUsecase{}, NewHTMLView(), WithAdmin(admin)).handler()
}

func send(h http.Handler, method, target, body string, headers header) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func api(t *testing.T, h http.Handler, method, target, body string, wantStatus int, into any) {
	t.Helper()
	w := send(h, method, target, body, header{"Authorization": "Bearer " + adminPassword})
	if w.Code != wantStatus {
		t.Fatalf("%s %s = %d, want %d: %s", method, target, w.Code, wantStatus, w.Body)
	}
	if w.Code != http.StatusNoContent && w.Header().Get("Content-Type") != "application/json" {
		t.Errorf("%s %s answers %q", method, target, w.Header().Get("Content-Type"))
	}
	if into != nil {
		if err := json.Unmarshal(w.Body.Bytes(), into); err != nil {
			t.Fatalf("%s %s: %v: %s", method, target, err, w.Body)
		}
	}
}

func TestAdmin_IsNotThereWithoutAPassword(t *testing.T) {
	h := NewWebServer(fakeUsecase{}, NewHTMLView()).handler()
	for _, route := range []string{"GET /admin", "POST /admin/login", "GET /admin/lists/l1", "GET /api/admin/lists", "POST /api/admin/lists"} {
		method, path, _ := strings.Cut(route, " ")
		if w := send(h, method, path, "", header{"Authorization": "Bearer "}); w.Code != http.StatusNotFound {
			t.Errorf("%s = %d", route, w.Code)
		}
	}
}

func TestAdminAPI_NeedsThePassword(t *testing.T) {
	h := adminServer(t)
	for name, auth := range map[string]string{"missing": "", "wrong": "Bearer open", "not bearer": "Basic " + adminPassword} {
		w := send(h, "GET", "/api/admin/lists", "", header{"Authorization": auth})
		var body apiError
		if w.Code != http.StatusUnauthorized || json.Unmarshal(w.Body.Bytes(), &body) != nil || body.Error == "" {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
		if w.Header().Get("WWW-Authenticate") == "" {
			t.Errorf("%s: no WWW-Authenticate", name)
		}
	}
	for _, path := range []string{"/api/admin/lists/l1/words", "/api/admin/nothing"} {
		if w := send(h, "GET", path, "", nil); w.Code != http.StatusUnauthorized {
			t.Errorf("%s = %d", path, w.Code)
		}
	}
	api(t, h, "GET", "/api/admin/lists", "", http.StatusOK, nil)
}

func TestAdminAPI_ManagesListsAndWords(t *testing.T) {
	h := adminServer(t)
	var list apiList
	api(t, h, "POST", "/api/admin/lists", `{"title":" Cousins "}`, http.StatusCreated, &list)
	if list.Title != "Cousins" || !list.Hidden || list.Words != 0 {
		t.Errorf("created %+v", list)
	}
	base := "/api/admin/lists/" + list.ID
	api(t, h, "PATCH", base, `{"hidden":false}`, http.StatusUnprocessableEntity, nil)

	var names []string
	for i := range 11 {
		names = append(names, fmt.Sprint("Cousin ", i))
	}
	body, _ := json.Marshal(map[string][]string{"words": names})
	var added []apiWord
	api(t, h, "POST", base+"/words", string(body), http.StatusCreated, &added)
	if len(added) != 11 || added[0].Word != "Cousin 0" || added[0].ListID != list.ID || added[0].ID == "" {
		t.Errorf("added %+v", added)
	}
	api(t, h, "POST", base+"/words", `{"words":["cousin 0"]}`, http.StatusUnprocessableEntity, nil)

	api(t, h, "PATCH", base, `{"title":"Kuzenler","hidden":false}`, http.StatusOK, &list)
	if list.Title != "Kuzenler" || list.Hidden || list.Words != 11 {
		t.Errorf("updated %+v", list)
	}
	var word apiWord
	api(t, h, "PATCH", "/api/admin/words/"+added[0].ID, `{"word":"Ali"}`, http.StatusOK, &word)
	if word.Word != "Ali" || word.Hidden || word.ID == added[0].ID {
		t.Errorf("renamed %+v, want a new word", word)
	}
	api(t, h, "DELETE", "/api/admin/words/"+added[1].ID, "", http.StatusNoContent, nil)
	api(t, h, "DELETE", "/api/admin/words/"+added[2].ID, "", http.StatusUnprocessableEntity, nil)

	var words []apiWord
	api(t, h, "GET", base+"/words", "", http.StatusOK, &words)
	hidden := 0
	for _, w := range words {
		if w.Hidden {
			hidden++
		}
	}
	if len(words) != 12 || hidden != 2 || words[0].Word != "Ali" {
		t.Errorf("words %+v", words)
	}
	var lists []apiList
	api(t, h, "GET", "/api/admin/lists", "", http.StatusOK, &lists)
	if len(lists) != 2 || lists[0].Title != "Kuzenler" || lists[0].Words != 10 || lists[1].ID != "l1" {
		t.Errorf("lists %+v", lists)
	}

	api(t, h, "GET", "/api/admin/lists/nope/words", "", http.StatusNotFound, nil)
	api(t, h, "PATCH", "/api/admin/words/nope", `{"hidden":true}`, http.StatusNotFound, nil)
	api(t, h, "PATCH", base, `{"titel":"typo"}`, http.StatusBadRequest, nil)
	api(t, h, "POST", "/api/admin/lists", `not json`, http.StatusBadRequest, nil)
}

func TestAdminPage_LogInAndOut(t *testing.T) {
	h := adminServer(t)
	form := header{"Content-Type": "application/x-www-form-urlencoded"}
	if w := send(h, "GET", "/admin", "", nil); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `type="password"`) {
		t.Fatalf("login page: %d %s", w.Code, w.Body)
	}
	if w := send(h, "POST", "/admin/login", "password=open", form); w.Code != http.StatusUnauthorized || !strings.Contains(w.Body.String(), "Wrong password") || len(w.Result().Cookies()) != 0 {
		t.Errorf("wrong password: %d %v %s", w.Code, w.Result().Cookies(), w.Body)
	}
	crossSite := header{"Content-Type": form["Content-Type"], "Sec-Fetch-Site": "cross-site"}
	if w := send(h, "POST", "/admin/login", "password=open+sesame", crossSite); w.Code != http.StatusForbidden {
		t.Errorf("from another site: %d", w.Code)
	}

	w := send(h, "POST", "/admin/login", "password=open+sesame", form)
	cookies := w.Result().Cookies()
	if w.Code != http.StatusSeeOther || len(cookies) != 1 {
		t.Fatalf("login: %d %v", w.Code, cookies)
	}
	c := cookies[0]
	if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/admin" || c.MaxAge <= 0 {
		t.Errorf("cookie %+v", c)
	}
	asAdmin := header{"Cookie": c.Name + "=" + c.Value, "Content-Type": form["Content-Type"]}
	if w := send(h, "GET", "/admin", "", asAdmin); !strings.Contains(w.Body.String(), `href="/admin/lists/l1"`) {
		t.Errorf("lists page: %d %s", w.Code, w.Body)
	}
	for name, headers := range map[string]header{"no cookie": form, "forged cookie": {"Cookie": c.Name + "=1." + strings.Repeat("0", 64), "Content-Type": form["Content-Type"]}} {
		if w := send(h, "POST", "/admin/lists", "title=Sneaky", headers); w.Code != http.StatusUnauthorized {
			t.Errorf("%s: %d", name, w.Code)
		}
	}
	if w := send(h, "POST", "/admin/lists", "title=Cousins", asAdmin); w.Code != http.StatusSeeOther || !strings.HasPrefix(w.Header().Get("Location"), "/admin/lists/") {
		t.Errorf("create: %d %v", w.Code, w.Header())
	}
	if w := send(h, "POST", "/admin/words/w1", "word=Apricot", asAdmin); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/admin" {
		t.Errorf("a word without its list: %d %v", w.Code, w.Header())
	}
	if w := send(h, "POST", "/admin/logout", "", asAdmin); w.Code != http.StatusSeeOther || len(w.Result().Cookies()) != 1 || w.Result().Cookies()[0].MaxAge >= 0 {
		t.Errorf("logout: %d %v", w.Code, w.Result().Cookies())
	}
}

func TestAdminLockout_BehindAProxyIsPerVisitor(t *testing.T) {
	h := adminServer(t)
	behindProxy := func(forwardedFor, password string) int {
		r := httptest.NewRequest("GET", "/api/admin/lists", nil)
		r.RemoteAddr = "127.0.0.1:4000"
		r.Header.Set("X-Forwarded-For", forwardedFor)
		r.Header.Set("Authorization", "Bearer "+password)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	for range 20 {
		behindProxy("10.0.0.1, 203.0.113.9", "guess")
	}
	if code := behindProxy("203.0.113.9", adminPassword); code != http.StatusTooManyRequests {
		t.Errorf("the guesser = %d", code)
	}
	if code := behindProxy("203.0.113.9, 198.51.100.7", adminPassword); code != http.StatusOK {
		t.Errorf("the admin, after a stranger guessed = %d", code)
	}
}

func TestClient(t *testing.T) {
	for _, tc := range []struct{ remote, forwarded, want string }{
		{"198.51.100.7:1", "", "198.51.100.7"},
		{"198.51.100.7:1", "203.0.113.9", "198.51.100.7"},
		{"127.0.0.1:1", "10.0.0.1, 203.0.113.9", "203.0.113.9"},
		{"[::1]:1", "203.0.113.9", "203.0.113.9"},
		{"127.0.0.1:1", "", "127.0.0.1"},
		{"127.0.0.1:1", "nonsense", "127.0.0.1"},
		{"[2001:db8:1:2:3:4:5:6]:1", "", "2001:db8:1:2::"},
		{"127.0.0.1:1", "2001:db8:1:2:ffff::1", "2001:db8:1:2::"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = tc.remote
		if tc.forwarded != "" {
			r.Header.Set("X-Forwarded-For", tc.forwarded)
		}
		if got := client(r); got != tc.want {
			t.Errorf("%s %q = %q, want %q", tc.remote, tc.forwarded, got, tc.want)
		}
	}
}
