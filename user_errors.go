package emojix

import (
	"emojix/usecase"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"unicode"
)

var errBadForm = errors.New("invalid form")

var userErrors = []struct {
	err    error
	status int
	msg    string
}{
	{errBadForm, http.StatusBadRequest, "That didn't come through, try again."},
	{usecase.ErrTooFast, http.StatusTooManyRequests, "That was a bit fast. Wait a moment and try again."},
	{usecase.ErrInvalidPace, http.StatusBadRequest, "Pick one of the offered paces."},
	{usecase.ErrInvalidRounds, http.StatusBadRequest, "Pick one of the offered numbers of rounds."},
	{usecase.ErrUnknownList, http.StatusBadRequest, "Pick one of the offered word lists."},
	{usecase.ErrGameNotOver, http.StatusConflict, "This game is still running."},
	{usecase.ErrUserNotFound, http.StatusUnauthorized, "Your session expired, reload the page."},
	{usecase.ErrUserNotInGame, http.StatusForbidden, "You left this game. Reload to rejoin."},
	{usecase.ErrNotTeller, http.StatusForbidden, "Only the teller can do that."},
	{usecase.ErrTellerCannotGuess, http.StatusForbidden, "You're the teller, let others guess."},
	{usecase.ErrGameNotFound, http.StatusNotFound, "There is no game with this code."},
	{usecase.ErrJoinGameRoomFull, http.StatusConflict, "This game is full."},
	{usecase.ErrTooLateToSkip, http.StatusConflict, "Too late to skip: the others are guessing already."},
	{usecase.ErrAlreadyPicked, http.StatusConflict, "The word is already picked."},
	{usecase.ErrPickFirst, http.StatusConflict, "Pick a word first."},
	{usecase.ErrGuessFirst, http.StatusConflict, "Guess the word first."},
	{usecase.ErrTurnNotStarted, http.StatusConflict, "The turn hasn't started yet."},
	{usecase.ErrTurnOver, http.StatusConflict, "This turn is over."},
	{usecase.ErrAlreadyGuessed, http.StatusConflict, "You already got it."},
	{usecase.ErrMessageTooLong, http.StatusRequestEntityTooLarge, "That's too long, keep it under 200 characters."},
	{usecase.ErrInvalidOption, http.StatusUnprocessableEntity, "That word is not one of the options."},
	{usecase.ErrTellerNoChat, http.StatusForbidden, "You're the teller: give hints with emojis."},
	{usecase.ErrNotEmoji, http.StatusUnprocessableEntity, "That emoji can't be sent."},
	{usecase.ErrHintBoardFull, http.StatusConflict, "The board is full. Undo one to add more."},
	{usecase.ErrSecondFlag, http.StatusConflict, "One country flag at a time. Undo to swap it."},
	{usecase.ErrEmptyMessage, http.StatusUnprocessableEntity, "Type something first."},
	{usecase.ErrNicknameEmpty, http.StatusUnprocessableEntity, "Type a nickname first."},
	{usecase.ErrNicknameTooLong, http.StatusUnprocessableEntity, fmt.Sprintf("Keep your nickname to %d characters or fewer.", usecase.MaxNicknameLength)},
	{usecase.ErrNicknameInvalid, http.StatusUnprocessableEntity, "Your nickname has a hidden or unsupported character. Try retyping it."},
	{usecase.ErrNicknameNumbered, http.StatusUnprocessableEntity, "A number in brackets at the end is for repeated names. Leave it out."},
	{usecase.ErrNicknameReserved, http.StatusUnprocessableEntity, "“Got it” is reserved for correct guesses. Pick another nickname."},
	{usecase.ErrInvalidAvatar, http.StatusUnprocessableEntity, "Pick one of the avatars."},
	{usecase.ErrNicknameTaken, http.StatusConflict, "Someone in your game already uses that name."},
	{usecase.ErrSpoiler, http.StatusUnprocessableEntity, "Not sent: it gives the answer away."},
}

func userError(err error) (status int, msg string) {
	for _, ue := range userErrors {
		if errors.Is(err, ue.err) {
			return ue.status, ue.msg
		}
	}
	return http.StatusInternalServerError, ""
}

func (e *webServer) rejectInput(w http.ResponseWriter, err error, logMsg string) {
	status, msg := userError(err)
	if msg == "" {
		e.handleError(w, err, logMsg)
		return
	}
	trigger, _ := json.Marshal(map[string]any{"rejected": map[string]string{"message": msg}})
	w.Header().Set("Hx-Trigger", string(trigger))
	http.Error(w, msg, status)
}

func parseForm(r *http.Request) error {
	err := r.ParseForm()
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		return usecase.ErrMessageTooLong
	}
	if err != nil {
		log.Printf("parse form: %v", err)
		return errBadForm
	}
	return nil
}

func gameIDFrom(idOrLink string) string {
	if _, rest, isLink := strings.Cut(idOrLink, "/game/"); isLink {
		id, _, _ := strings.Cut(rest, "/")
		if end := strings.IndexFunc(id, func(r rune) bool { return r == '?' || r == '#' || unicode.IsSpace(r) }); end >= 0 {
			id = id[:end]
		}
		return id
	}
	return strings.TrimSpace(idOrLink)
}

func localPath(from string) string {
	if !strings.HasPrefix(from, "/") || strings.HasPrefix(from, "//") ||
		strings.Contains(from, `\`) || strings.ContainsFunc(from, unicode.IsControl) {
		return "/"
	}
	if u, err := url.Parse(from); err != nil || u.Host != "" || u.Scheme != "" {
		return "/"
	}
	return from
}
