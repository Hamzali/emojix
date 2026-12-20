package emojix

import (
	"crypto/sha256"
	"emojix/model"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

const sseWriteTimeout = 10 * time.Second

var sseNewlines = strings.NewReplacer("\r\n", "\ndata: ", "\r", "\ndata: ", "\n", "\ndata: ")

// formatSseMsg encodes one event. Every line of content gets its own data
// field, which the browser joins back together with newlines.
func formatSseMsg(msgType, content string) string {
	return fmt.Sprintf("event: %s\ndata: %s\n\n", msgType, sseNewlines.Replace(content))
}

// stateVersion fingerprints what a player's page shows, except for the chat. The
// page sends it along when it connects, so events missed before that (page load,
// connection loss, server restart) are noticed.
//
// Names and avatars are left out: pages refresh those without a reload, see
// namesVersion.
//
// GameState must stay a function of stored state: a field that differs on
// every call would make pages reload forever.
func stateVersion(gs model.GameState) string {
	gs.Messages = nil // missed lines are sent one by one, see checkPage
	gs.Hints = nil    // the board reloads on its own, see hintsVersion
	gs.AutoPicked, gs.CanSkip, gs.IdleAt, gs.IdleWarnAt = false, false, time.Time{}, time.Time{}
	gs.TellerNickname, gs.TellerAvatar = "", ""
	gs.NextTeller.Nickname, gs.NextTeller.Avatar = "", ""
	// Full of names, and nothing in them changes once they are shown.
	gs.Recap, gs.Gallery, gs.Awards = model.TurnRecap{}, nil, nil
	gs.Leaderboard = slices.Clone(gs.Leaderboard)
	for i := range gs.Leaderboard {
		gs.Leaderboard[i].Nickname, gs.Leaderboard[i].Avatar = "", ""
	}
	gs.Standings = slices.Clone(gs.Standings)
	for i := range gs.Standings {
		gs.Standings[i].Nickname, gs.Standings[i].Avatar = "", ""
	}
	return fingerprint(gs)
}

// namesVersion fingerprints how the players on the page are called and look.
func namesVersion(gs model.GameState) string {
	names := []string{}
	for _, entry := range gs.Leaderboard {
		names = append(names, entry.PlayerID, entry.Nickname, entry.Avatar)
	}
	for _, s := range gs.Standings {
		names = append(names, s.PlayerID, s.Nickname, s.Avatar)
	}
	return fingerprint(names)
}

// hintsVersion fingerprints the hint board and the notes on it.
func hintsVersion(gs model.GameState) string {
	return fingerprint([]any{gs.Hints, gs.CanSkip, gs.IdleAt.IsZero()})
}

func fingerprint(v any) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%+v", v))
	return fmt.Sprintf("%x", sum[:8])
}

// checkPage compares the connecting page with the current game. It returns
// either that the page must reload, or the chat lines it may have missed since
// it was rendered, and whether someone changed their name or avatar or the hint
// board changed. The page skips the lines it already has.
func (e *webServer) checkPage(r *http.Request, gameID, userID string) (missed []model.GameStateMessage, stale, renamed, hinted bool) {
	version := r.URL.Query().Get("v")
	if version == "" {
		return nil, false, false, false
	}
	gs, err := e.emojixUsecase.GameState(r.Context(), gameID, userID)
	if err != nil || stateVersion(gs) != version {
		return nil, true, false, false
	}
	last := r.URL.Query().Get("after")
	for i, m := range gs.Messages {
		if m.ID == last {
			gs.Messages = gs.Messages[i+1:]
			break
		}
	}
	// The versions are those of the loaded page. If it lost its stream since, it may
	// show something in between: a player who left and is back would stay missing.
	reopened := r.Header.Get("Last-Event-ID") != ""
	renamed = reopened || namesVersion(gs) != r.URL.Query().Get("n")
	hinted = reopened || hintsVersion(gs) != r.URL.Query().Get("h")
	// Own lines too: the answer to sending them may have gone to the board before.
	return gs.Messages, false, renamed, hinted
}
