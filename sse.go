package emojix

import (
	"crypto/sha256"
	"emojix/model"
	"emojix/usecase"
	"fmt"
	"io"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"
)

const stalledReaderTimeout = 10 * time.Second

type sseEvent struct{ typ, data string }

var sseNewlines = strings.NewReplacer("\r\n", "\ndata: ", "\r", "\ndata: ", "\n", "\ndata: ")

func (ev sseEvent) String() string {
	return fmt.Sprintf("event: %s\ndata: %s\n\n", ev.typ, sseNewlines.Replace(ev.data))
}

func (e *webServer) checkSsePlayer(r *http.Request, gameID string) (userID string, err error) {
	cookie, err := r.Cookie(userIdCookieKey)
	if err != nil {
		return "", usecase.ErrUserNotFound
	}
	if _, err := e.emojixUsecase.GetUser(r.Context(), cookie.Value); err != nil {
		return "", err
	}
	return cookie.Value, e.emojixUsecase.CheckPlayer(r.Context(), gameID, cookie.Value)
}

func (e *webServer) Sse(w http.ResponseWriter, r *http.Request) {
	gameID := r.PathValue("id")
	userID, err := e.checkSsePlayer(r, gameID)
	if err != nil {
		status, msg := userError(err)
		log.Printf("sse refused for game %q: %v", gameID, err)
		http.Error(w, msg, status)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")

	rc := http.NewResponseController(w)
	send := func(text string) error {
		_ = rc.SetWriteDeadline(time.Now().Add(stalledReaderTimeout))
		if _, err := io.WriteString(w, text); err != nil {
			return err
		}
		return rc.Flush()
	}

	const idSentBackOnReconnect = "id: open\n"
	if err := send(idSentBackOnReconnect + sseEvent{typ: "init"}.String()); err != nil {
		log.Printf("failed to open the stream: %v", err)
		return
	}
	err = e.emojixUsecase.GameUpdates(r.Context(), gameID, userID, func(typ, data string) error {
		events, err := e.eventsFor(r, gameID, userID, typ, data)
		if err != nil {
			return err
		}
		for _, ev := range events {
			if err := send(ev.String()); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		log.Printf("failed to send message: %v", err)
	}
}

func (e *webServer) eventsFor(r *http.Request, gameID, userID, typ, data string) ([]sseEvent, error) {
	switch typ {
	case usecase.SyncEvent:
		return e.missedEvents(r, gameID, userID)
	case "msg":
		notif := usecase.GameMsgNotification{}
		if err := notif.ParseData(data); err != nil {
			return nil, err
		}
		msg := model.GameStateMessage{
			ID:       notif.ID,
			Me:       userID == notif.UserID,
			Nickname: notif.Nickname,
			Content:  notif.Content,
			IsSystem: notif.IsSystem,
			IsClose:  notif.IsClose,
		}
		e.signMessage(r, gameID, notif.UserID, &msg)
		return e.fragmentEvent(typ, "game-msg", msg)
	case "reaction":
		reaction := usecase.ReactionNotification{}
		if err := reaction.ParseData(data); err != nil {
			return nil, err
		}
		return e.fragmentEvent(typ, "reaction", reaction)
	}
	return []sseEvent{{typ, data}}, nil
}

func (e *webServer) fragmentEvent(typ, fragment string, data any) ([]sseEvent, error) {
	html, err := e.fragment(fragment, data)
	return []sseEvent{{typ, html}}, err
}

func (e *webServer) missedEvents(r *http.Request, gameID, userID string) ([]sseEvent, error) {
	page := r.URL.Query()
	gs, err := e.emojixUsecase.GameState(r.Context(), gameID, userID)
	if err != nil || stateVersion(gs) != page.Get("v") {
		return []sseEvent{{typ: "resync"}}, nil
	}

	events := []sseEvent{}
	mayHaveChangedSinceItLoaded := r.Header.Get("Last-Event-ID") != ""
	if mayHaveChangedSinceItLoaded || namesVersion(gs) != page.Get("n") {
		events = append(events, sseEvent{typ: "profile"})
	}
	if mayHaveChangedSinceItLoaded || hintsVersion(gs) != page.Get("h") {
		events = append(events, sseEvent{typ: "hint"})
	}
	lastSeen := slices.IndexFunc(gs.Messages, func(m model.GameStateMessage) bool { return m.ID == page.Get("after") })
	for _, m := range gs.Messages[lastSeen+1:] {
		line, err := e.fragmentEvent("msg", "game-msg", m)
		if err != nil {
			return nil, err
		}
		events = append(events, line...)
	}
	return events, nil
}

func stateVersion(gs model.GameState) string {
	return fingerprint(withoutWhatPagesRefreshInPlace(gs))
}

func withoutWhatPagesRefreshInPlace(gs model.GameState) model.GameState {
	gs.Messages = nil
	gs.Hints = nil
	gs.AutoPicked, gs.CanSkip, gs.IdleAt, gs.IdleWarnAt = false, false, time.Time{}, time.Time{}

	gs.TellerNickname, gs.TellerAvatar = "", ""
	gs.NextTeller.Nickname, gs.NextTeller.Avatar = "", ""
	gs.Recap, gs.Gallery, gs.Awards = model.TurnRecap{}, nil, nil
	gs.Leaderboard = slices.Clone(gs.Leaderboard)
	for i := range gs.Leaderboard {
		gs.Leaderboard[i].Nickname, gs.Leaderboard[i].Avatar = "", ""
	}
	gs.Standings = slices.Clone(gs.Standings)
	for i := range gs.Standings {
		gs.Standings[i].Nickname, gs.Standings[i].Avatar = "", ""
	}
	return gs
}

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

func hintsVersion(gs model.GameState) string {
	return fingerprint([]any{gs.Hints, gs.CanSkip, gs.IdleAt.IsZero()})
}

func fingerprint(v any) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%+v", v))
	return fmt.Sprintf("%x", sum[:8])
}
