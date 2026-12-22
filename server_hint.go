package emojix

import (
	"bytes"
	"fmt"
	"hash/crc32"
	"net/http"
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
		e.rejectForm(w, r, err, "failed to skip the turn")
		return
	}
	http.Redirect(w, r, gameURL(gameID), http.StatusSeeOther)
}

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
	e.renderFragment(w, http.StatusOK, "hint-board", state)
}

var emojiETag = fmt.Sprintf(`W/"%x"`, crc32.ChecksumIEEE(emoji.JSON))

func (e *webServer) EmojiData(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "max-age=3600")
	w.Header().Set("ETag", emojiETag)
	w.Header().Set("Vary", "Accept-Encoding")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(emoji.JSON))
}
