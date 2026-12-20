package emojix

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWaitingScreen_saysWhoLeft(t *testing.T) {
	page := func(left []string) string {
		w := httptest.NewRecorder()
		if err := NewHTMLView().renderGamePage(w, GamePageViewParam{WaitingForPlayers: true, LeftPlayers: left}); err != nil {
			t.Fatal(err)
		}
		return strings.Join(strings.Fields(w.Body.String()), " ")
	}
	alone := page(nil) // the first to arrive in a rematch
	if !strings.Contains(alone, "Share the link") || strings.Contains(alone, "left.") {
		t.Error("a rematch must ask to share the link")
	}

	for players, want := range map[int]string{2: "<bdi>Ann</bdi> left.", 3: "<bdi>Ann</bdi> and <bdi>Bob</bdi> left.", 4: "Everyone else left."} {
		g := newSeatGame(t, players)
		for i, name := range []string{"Ann", "Bob", "Cat"}[:players-1] {
			if err := g.uc.UpdateProfile(context.Background(), g.players[i+1], name, "🦊"); err != nil {
				t.Fatal(err)
			}
			g.close(g.players[i+1])
		}
		g.advance(grace)
		g.waitPaused(g.players[0])
		if got := page(g.state(g.players[0]).LeftPlayers); !strings.Contains(got, want) || !strings.Contains(got, "goes on when they return or someone else joins") {
			t.Errorf("%d players: no %q on the page", players, want)
		}
	}
}
