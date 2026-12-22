package emojix

import (
	"emojix/model"
	"emojix/usecase"
	"strings"
	"testing"
)

func TestEveryMascotIsDrawn(t *testing.T) {
	w := getStatic(t, "/static/asset/mascots.svg", nil)
	if got := w.Header().Get("Content-Type"); got != "image/svg+xml" {
		t.Errorf("Content-Type %q: browsers refuse the drawing", got)
	}
	form := request(fakeUsecase{}, "GET", "/", "", nil).Body.String()
	for _, a := range usecase.Avatars {
		if !strings.Contains(w.Body.String(), `<symbol id="`+a.ID+`"`) {
			t.Errorf("no drawing of %s", a.Name)
		}
		wantOnPage(t, "picker", form, `value="`+a.ID+`"`, `aria-label="`+a.Name+`"`, mascotsURL+"#"+a.ID+`"`)
	}
}

func TestUnknownAvatarIsNotDrawn(t *testing.T) {
	state := model.GameState{GameID: "g1", Leaderboard: []model.LeaderboardEntry{{Nickname: "Ann", Avatar: `"/><b>🐱`}}}
	wantOnPage(t, "old avatar", pageFor(t, state), "Ann", "!<b>", `aria-hidden="true"></span>`)
}
