package emojix

import (
	"context"
	"emojix/model"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestGame_CountdownUsesServerDuration(t *testing.T) {
	for name, state := range map[string]model.GameState{
		"pick":  {GameID: "g1", AwaitingPick: true, TurnDuration: 8 * time.Second},
		"guess": {GameID: "g1", Word: "****", TurnDuration: 8 * time.Second},
	} {
		uc := newMockUsecase()
		uc.GameStateFn = func(context.Context, string, string) (model.GameState, error) { return state, nil }
		srv := &webServer{view: NewHTMLView(), emojixUsecase: uc}
		w := httptest.NewRecorder()
		srv.Game(w, setGameID(withSession(newReq("GET", "/game/g1", nil), "u1", "nick"), "g1"))
		for _, want := range []string{`data-duration="8000"`, `aria-valuemax="8"`} {
			if !strings.Contains(w.Body.String(), want) {
				t.Errorf("%s phase: page lacks %s", name, want)
			}
		}
	}
}
