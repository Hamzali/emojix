package emojix

import (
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
		want        string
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
		if got := newInvite(r, "g1"); got.URL != tc.want || (got.QR.SVGPath != "") != (tc.want != "") {
			t.Errorf("%+v: %q, code: %v", tc, got.URL, got.QR.SVGPath != "")
		}
	}
}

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
	if got.Size != code.Size+2*qrQuietZone {
		t.Fatalf("size = %d, want %d with the margin", got.Size, code.Size+2*qrQuietZone)
	}
	dark := map[[2]int]bool{}
	for _, run := range strings.Split(strings.TrimSuffix(got.SVGPath, "z"), "z") {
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
			if want := code.Black(x-qrQuietZone, y-qrQuietZone); dark[[2]int{x, y}] != want {
				t.Fatalf("module %d,%d: dark = %v, want %v", x, y, !want, want)
			}
		}
	}
}

func TestWaitingRoomPage(t *testing.T) {
	page := func(host string, iAmFirst bool) string {
		state := model.GameState{GameID: "g1", WaitingRoom: true, CanStart: true, Leaderboard: []model.LeaderboardEntry{
			{Nickname: "Ann", Avatar: "limon", Me: iAmFirst}, {Nickname: "Bob", Avatar: "boncuk", Me: !iAmFirst},
		}}
		return request(fakeUsecase{state: state}, "GET", "/game/g1", "", header{"Host": host}).Body.String()
	}
	const youAreIn, noChatThatCouldOnlyBeRefused = "You're in!", "!say-form"
	wantOnPage(t, "who opened it", page("emojix.local", true), "Ann", "Bob", mascot("boncuk"), `action="/game/g1/start"`,
		`<svg class="qr"`, "http://emojix.local/game/g1", "Copy link", "!"+youAreIn, noChatThatCouldOnlyBeRefused)
	wantOnPage(t, "via localhost", page("localhost:9000", true), `!<svg class="qr"`, "network address")

	joined := page("emojix.local", false)
	if in, code := strings.Index(joined, youAreIn), strings.Index(joined, `<svg class="qr"`); in < 0 || code < in {
		t.Error("who joined must first read that they are in")
	}
}
