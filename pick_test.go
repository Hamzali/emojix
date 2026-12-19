package emojix

import (
	"context"
	"emojix/usecase"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// Picking must not load a new page: that would drop a name waiting to be saved
// or half typed. The answer itself redraws .root, so it works without a stream.
func TestPickForm_RedrawsInPlace(t *testing.T) {
	w := newRtWorld(t, calmTimings)
	host, friend := w.player(), w.player()
	friend.join(host.newGame())
	page := host.page()
	_, form, _ := strings.Cut(page, `class="word-options"`)
	form, _, _ = strings.Cut(form, "</form>")
	for _, want := range []string{
		`method="post"`, `action="` + host.game + `/pick"`, // without htmx
		`hx-post="` + host.game + `/pick"`, `hx-select=".root"`, `hx-target="closest .root"`, `hx-swap="outerHTML"`,
	} {
		if !strings.Contains(form, want) {
			t.Errorf("pick form lacks %s:\n%s", want, form)
		}
	}

	word := url.Values{"word-id": {options(page)[0]}}
	for range 2 { // a double tap ends on the same page
		if code, loc, _ := host.do("POST", host.game+"/pick", word); code != http.StatusSeeOther || loc != host.game {
			t.Errorf("pick = %d %q, want a redirect to the game", code, loc)
		}
	}
	if !strings.Contains(host.page(), "You're the teller") {
		t.Error("the page after the pick does not show the running turn")
	}
}

func TestPickWord_RefusalIsShownInPlace(t *testing.T) {
	uc := newMockUsecase()
	uc.PickWordFn = func(context.Context, string, string, string) error { return usecase.ErrNotTeller }
	r := setGameID(withSession(newReq("POST", "/game/g1/pick", nil), "u1", "nick"), "g1")
	r.Header.Set("HX-Request", "true")
	w := httptest.NewRecorder()
	newServer(uc, &MockView{}).PickWord(w, r)
	if w.Code != http.StatusForbidden || !strings.Contains(w.Header().Get("Hx-Trigger"), "Only the teller") {
		t.Errorf("status %d, Hx-Trigger %q", w.Code, w.Header().Get("Hx-Trigger"))
	}
}
