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

// stateVersion fingerprints what a player's page shows. The page sends it along
// when it connects, so events missed before that (page load, connection loss,
// server restart) are noticed.
//
// GameState must stay a function of stored state: a field that differs on
// every call would make pages reload forever.
func stateVersion(gs model.GameState) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%+v", gs))
	return fmt.Sprintf("%x", sum[:8])
}

// pageIsStale reports whether the connecting page needs a reload. Players who
// lost their seat count as stale too: reloading the page seats them again.
func (e *webServer) pageIsStale(r *http.Request, gameID, userID string) bool {
	version := r.URL.Query().Get("v")
	if version == "" {
		return false
	}
	gs, err := e.emojixUsecase.GameState(r.Context(), gameID, userID)
	return err != nil || stateVersion(gs) != version
}
