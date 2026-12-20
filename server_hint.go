package emojix

import (
	"bytes"
	"fmt"
	"hash/crc32"
	"net/http"
	"net/url"
	"time"

	"emojix/emoji"
)

func (e *webServer) HintBoard(w http.ResponseWriter, r *http.Request) {
	session, err := e.getSession(w, r)
	if err != nil {
		return
	}
	e.renderHintBoard(w, r, session.UserID)
}

func (e *webServer) AddHint(w http.ResponseWriter, r *http.Request) {
	if err := parseForm(r); err != nil {
		e.rejectInput(w, err, "failed to parse form")
		return
	}
	e.editHints(w, r, func(gameID, userID string) error {
		return e.emojixUsecase.AddHint(r.Context(), gameID, userID, r.PostForm.Get("emoji"))
	})
}

func (e *webServer) UndoHint(w http.ResponseWriter, r *http.Request) {
	e.editHints(w, r, func(gameID, userID string) error {
		return e.emojixUsecase.UndoHint(r.Context(), gameID, userID)
	})
}

func (e *webServer) ClearHint(w http.ResponseWriter, r *http.Request) {
	e.editHints(w, r, func(gameID, userID string) error {
		return e.emojixUsecase.ClearHint(r.Context(), gameID, userID)
	})
}

// SkipTurn answers with the game, as picking a word does.
func (e *webServer) SkipTurn(w http.ResponseWriter, r *http.Request) {
	session, err := e.getSession(w, r)
	if err != nil {
		return
	}
	gameID := r.PathValue("id")
	if err = parseForm(r); err == nil {
		err = e.emojixUsecase.SkipTurn(r.Context(), gameID, session.UserID, r.PostForm.Get("turn-id"))
	}
	if err != nil {
		if r.Header.Get("HX-Request") != "" {
			e.rejectInput(w, err, "failed to skip the turn")
			return
		}
		e.handleError(w, err, "failed to skip the turn")
		return
	}
	http.Redirect(w, r, "/game/"+url.PathEscape(gameID), http.StatusSeeOther)
}

// editHints runs edit and answers with the updated board.
func (e *webServer) editHints(w http.ResponseWriter, r *http.Request, edit func(gameID, userID string) error) {
	session, err := e.getSession(w, r)
	if err != nil {
		return
	}
	if err := edit(r.PathValue("id"), session.UserID); err != nil {
		e.rejectInput(w, err, "failed to edit the hint board")
		return
	}
	e.renderHintBoard(w, r, session.UserID)
}

func (e *webServer) renderHintBoard(w http.ResponseWriter, r *http.Request, userID string) {
	state, err := e.emojixUsecase.GameState(r.Context(), r.PathValue("id"), userID)
	if err != nil {
		e.rejectInput(w, err, "failed to load the hint board")
		return
	}
	err = e.view.renderGameHint(w, GameHintViewParam{
		GameID:         state.GameID,
		TurnID:         state.TurnID,
		AutoPicked:     state.AutoPicked,
		CanSkip:        state.CanSkip,
		IdleWarnAt:     state.IdleWarnAt,
		IdleAt:         state.IdleAt,
		Hints:          state.Hints,
		IsTeller:       state.IsTeller,
		TellerNickname: state.TellerNickname,
		TellerAvatar:   state.TellerAvatar,
	})
	if err != nil {
		e.handleError(w, err, "failed to render hint board")
	}
}

var emojiETag = fmt.Sprintf(`"%x"`, crc32.ChecksumIEEE(emoji.JSON))

// EmojiData serves the picker's emoji list.
func (e *webServer) EmojiData(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "max-age=3600")
	w.Header().Set("ETag", emojiETag)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(emoji.JSON))
}
