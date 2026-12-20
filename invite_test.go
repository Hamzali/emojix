package emojix

import (
	"context"
	"crypto/tls"
	"emojix/model"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"rsc.io/qr"
)

func TestInvite_Address(t *testing.T) {
	for _, tc := range []struct {
		host, proto string
		tls         bool
		want        string // empty: only this computer can open it
	}{
		{host: "emojix.local", want: "http://emojix.local/game/g1"},
		{host: "emojix.local", proto: "https", want: "https://emojix.local/game/g1"},
		{host: "emojix.local", proto: "https, http", want: "https://emojix.local/game/g1"},
		{host: "emojix.local", proto: "javascript", want: "http://emojix.local/game/g1"},
		{host: "emojix.local", tls: true, want: "https://emojix.local/game/g1"},
		{host: "192.168.1.20:9000", want: "http://192.168.1.20:9000/game/g1"},
		{host: "[fd00::5]:9000", want: "http://[fd00::5]:9000/game/g1"},
		{host: "localhost"}, {host: "LocalHost:9000"}, {host: "emojix.localhost:9000"},
		{host: "127.0.0.1:9000"}, {host: "127.1.2.3"}, {host: "[::1]:9000"}, {host: "[::1]"}, {host: "0.0.0.0:9000"}, {host: ""},
	} {
		r := httptest.NewRequest("GET", "/game/g1", nil)
		r.Host = tc.host
		if tc.proto != "" {
			r.Header.Set("X-Forwarded-Proto", tc.proto)
		}
		if tc.tls {
			r.TLS = &tls.ConnectionState{}
		}
		if got := newInvite(r, "g1"); got.URL != tc.want || (got.QR.Path != "") != (tc.want != "") {
			t.Errorf("%+v: %q, code: %v", tc, got.URL, got.QR.Path != "")
		}
	}
}

// Draws the path again and compares it with the code it was made from.
func TestQRCode_PathDrawsTheCode(t *testing.T) {
	const url = "https://emojix.local/game/0123456789abcdef0123456789abcdef"
	code, err := qr.Encode(url, qr.M)
	if err != nil {
		t.Fatal(err)
	}
	got, err := newQRCode(url)
	if err != nil {
		t.Fatal(err)
	}
	if got.Size != code.Size+2*qrMargin {
		t.Fatalf("size = %d, want %d with the margin", got.Size, code.Size+2*qrMargin)
	}
	dark := map[[2]int]bool{}
	for _, run := range strings.Split(strings.TrimSuffix(got.Path, "z"), "z") {
		var x, y, w, back int
		if _, err := fmt.Sscanf(run, "M%d %dh%dv1h%d", &x, &y, &w, &back); err != nil || back != -w {
			t.Fatalf("run %q: %v", run, err)
		}
		for i := range w {
			dark[[2]int{x + i, y}] = true
		}
	}
	for y := range got.Size {
		for x := range got.Size {
			if want := code.Black(x-qrMargin, y-qrMargin); dark[[2]int{x, y}] != want {
				t.Fatalf("module %d,%d: dark = %v, want %v", x, y, !want, want)
			}
		}
	}
}

func TestWaitingRoomPage(t *testing.T) {
	uc, first := newMockUsecase(), true
	uc.GameStateFn = func(context.Context, string, string) (model.GameState, error) {
		return model.GameState{GameID: "g1", WaitingRoom: true, CanStart: true, Leaderboard: []model.LeaderboardEntry{
			{Nickname: "Ann", Avatar: "🦊", Me: first}, {Nickname: "Bob", Avatar: "🐸", Me: !first},
		}}, nil
	}
	page := func(host string) string {
		r := setGameID(withSession(newReq("GET", "/game/g1", nil), "u1", "nick"), "g1")
		r.Host = host
		w := httptest.NewRecorder()
		(&webServer{view: NewHTMLView(), emojixUsecase: uc}).Game(w, r)
		return w.Body.String()
	}
	network := page("emojix.local")
	for _, want := range []string{"Ann", "Bob", "🐸", `action="/game/g1/start"`, `method="post"`, `<svg class="qr"`, "http://emojix.local/game/g1", "Copy link", "sse:join,sse:left,sse:profile"} {
		if !strings.Contains(network, want) {
			t.Errorf("waiting room lacks %q", want)
		}
	}
	if strings.Contains(network, "You&#39;re in") || strings.Contains(network, "You're in") {
		t.Error("who opened the game did not just join it")
	}
	first = false
	joined := page("emojix.local")
	if in, code := strings.Index(joined, "You're in!"), strings.Index(joined, "<svg"); in < 0 || code < in {
		t.Error("who joined must first read that they are in")
	}
	first = true
	// No form that could only be refused before the first turn.
	if strings.Contains(network, `id="chat-input"`) {
		t.Error("waiting room offers the chat")
	}
	local := page("localhost:9000")
	if strings.Contains(local, "<svg") || !strings.Contains(local, "network address") {
		t.Error("opened via localhost: want advice instead of a useless code")
	}
}
