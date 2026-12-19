package emojix

import (
	"bytes"
	"errors"
	"fmt"
	"hash/crc32"
	"net/http"
	"time"

	"emojix/emoji"
	"emojix/usecase"
)

func (e *webServer) HintBoard(w http.ResponseWriter, r *http.Request) {
	session, err := e.getSession(w, r)
	if err != nil {
		return
	}
	e.renderHintBoard(w, r, session.UserID)
}

func (e *webServer) AddHint(w http.ResponseWriter, r *http.Request) {
	// ParseForm, unlike PostFormValue, never writes file uploads to disk.
	if err := r.ParseForm(); err != nil {
		http.Error(w, "That didn't send. Try again.", http.StatusBadRequest)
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

// editHints runs edit and answers with the updated board.
func (e *webServer) editHints(w http.ResponseWriter, r *http.Request, edit func(gameID, userID string) error) {
	session, err := e.getSession(w, r)
	if err != nil {
		return
	}
	if err := edit(r.PathValue("id"), session.UserID); err != nil {
		e.hintError(w, err)
		return
	}
	e.renderHintBoard(w, r, session.UserID)
}

func (e *webServer) renderHintBoard(w http.ResponseWriter, r *http.Request, userID string) {
	state, err := e.emojixUsecase.GameState(r.Context(), r.PathValue("id"), userID)
	if err != nil {
		e.hintError(w, err)
		return
	}
	err = e.view.renderGameHint(w, GameHintViewParam{
		Hints:          state.Hints,
		IsTeller:       state.IsTeller,
		TellerNickname: state.TellerNickname,
	})
	if err != nil {
		e.handleError(w, err, "failed to render hint board")
	}
}

// hintError answers expected refusals with a line the picker shows as is.
func (e *webServer) hintError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, usecase.ErrNotEmoji):
		http.Error(w, "That emoji can't be sent.", http.StatusUnprocessableEntity)
	case errors.Is(err, usecase.ErrHintBoardFull):
		http.Error(w, "The board is full. Undo one to add more.", http.StatusConflict)
	case errors.Is(err, usecase.ErrSecondFlag):
		http.Error(w, "One country flag at a time. Undo to swap it.", http.StatusConflict)
	case errors.Is(err, usecase.ErrTurnNotRunning):
		http.Error(w, "This turn is over.", http.StatusConflict)
	case errors.Is(err, usecase.ErrNotTeller), errors.Is(err, usecase.ErrUserNotInGame):
		http.Error(w, "Only the teller can send hints.", http.StatusForbidden)
	default:
		e.handleError(w, err, "failed to handle hint")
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
