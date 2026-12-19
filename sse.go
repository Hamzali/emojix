package emojix

import (
	"crypto/sha256"
	"emojix/model"
	"fmt"
	"net/http"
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
// GameState must stay a function of stored state: a field that differs on
// every call would make pages reload forever.
func stateVersion(gs model.GameState) string {
	gs.Messages = nil // missed lines are sent one by one, see checkPage
	sum := sha256.Sum256(fmt.Appendf(nil, "%+v", gs))
	return fmt.Sprintf("%x", sum[:8])
}

// checkPage compares the connecting page with the current game. It returns
// either that the page must reload, or the chat lines it may have missed since
// it was rendered. The page skips the lines it already has.
func (e *webServer) checkPage(r *http.Request, gameID, userID string) (missed []model.GameStateMessage, stale bool) {
	version := r.URL.Query().Get("v")
	if version == "" {
		return nil, false
	}
	gs, err := e.emojixUsecase.GameState(r.Context(), gameID, userID)
	if err != nil || stateVersion(gs) != version {
		return nil, true
	}
	last := r.URL.Query().Get("after")
	for i, m := range gs.Messages {
		if m.ID == last {
			gs.Messages = gs.Messages[i+1:]
			break
		}
	}
	for _, m := range gs.Messages {
		if !m.Me { // own lines are added by the response to sending them
			missed = append(missed, m)
		}
	}
	return missed, false
}
