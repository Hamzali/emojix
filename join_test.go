package emojix

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestGameIDFrom(t *testing.T) {
	for input, want := range map[string]string{
		"abc123":                                    "abc123",
		"  abc123\n":                                "abc123",
		"https://emojix.example/game/abc123":        "abc123",
		"http://localhost:9000/game/abc123/":        "abc123",
		"https://x.example/game/abc123/join":        "abc123",
		"https://x.example/game/abc123?a=/game/b#c": "abc123",
		"x.example/game/abc123":                     "abc123",
		"Play with me: http://x/game/abc123 now":    "abc123",
		"/game/abc123":                              "abc123",
		"https://x.example/game/":                   "",
		"":                                          "",
	} {
		if got := gameIDFrom(input); got != want {
			t.Errorf("%q = %q, want %q", input, got, want)
		}
	}
}

func TestJoinByPastedText_staysOnThisSite(t *testing.T) {
	for _, pasted := range []string{
		"https://evil.example/game/g1", "//evil.example", "https://evil.example/", `\\evil.example`, "../../evil", "g1?x#y", "a b\r\nX: y",
	} {
		w := httptest.NewRecorder()
		r := withSession(newReq("GET", "/game/join?game-id="+url.QueryEscape(pasted), nil), "u1", "nick")
		newServer(newMockUsecase(), &MockView{}).JoinGame(w, r) // the mock knows every game
		loc, err := url.Parse(w.Header().Get("Location"))
		if err != nil || loc.Host != "" || loc.Scheme != "" || !strings.HasPrefix(loc.EscapedPath(), "/game/") ||
			strings.Count(loc.EscapedPath(), "/") != 2 || loc.RawQuery != "" {
			t.Errorf("%q redirects to %q (%v)", pasted, w.Header().Get("Location"), err)
		}
	}
}
