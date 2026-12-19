package emojix

import (
	"emojix/model"
	"emojix/usecase"
	"errors"
	"net/http"
	"slices"
)

type ProfileViewParam struct {
	Nickname  string
	Avatar    string
	Avatars   []usecase.Avatar
	MaxLength int
	Error     string // why the last save was rejected, shown to the player
	Saved     bool
}

func newProfileViewParam(nickname, avatar string) ProfileViewParam {
	return ProfileViewParam{
		Nickname:  nickname,
		Avatar:    avatar,
		Avatars:   usecase.Avatars,
		MaxLength: usecase.MaxNicknameLength,
	}
}

// profileErrors are the player's to fix; anything else is our failure.
var profileErrors = []error{
	usecase.ErrNicknameEmpty,
	usecase.ErrNicknameTooLong,
	usecase.ErrNicknameInvalid,
	usecase.ErrNicknameReserved,
	usecase.ErrInvalidAvatar,
	usecase.ErrNicknameNumbered,
	usecase.ErrNicknameTaken,
	usecase.ErrProfileLocked,
}

// UpdateProfile saves the name and avatar and answers with the form again, so
// it works the same in the lobby and in a running game.
func (e *webServer) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	session, err := e.getSession(w, r)
	if err != nil {
		return
	}
	if err := r.ParseForm(); err != nil {
		e.handleError(w, err, "failed to parse form")
		return
	}
	nickname, avatar := r.PostForm.Get("nickname"), r.PostForm.Get("avatar")

	err = e.emojixUsecase.UpdateProfile(r.Context(), session.UserID, nickname, avatar)
	if err != nil {
		if !slices.ContainsFunc(profileErrors, func(target error) bool { return errors.Is(err, target) }) {
			e.handleError(w, err, "failed to save profile")
			return
		}
		param := newProfileViewParam(nickname, avatar)
		param.Error = err.Error()
		w.WriteHeader(http.StatusUnprocessableEntity)
		_ = e.view.renderProfileForm(w, param)
		return
	}

	if r.Header.Get("HX-Request") == "" { // htmx did not load
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	user, err := e.emojixUsecase.GetUser(r.Context(), session.UserID)
	if err != nil {
		e.handleError(w, err, "failed to load profile")
		return
	}
	param := newProfileViewParam(user.Nickname, user.Avatar)
	param.Saved = true
	w.Header().Set("HX-Trigger", "profilesaved")
	if err := e.view.renderProfileForm(w, param); err != nil {
		e.handleError(w, err, "failed to render profile form")
	}
}

// signMessage puts the author's current room name and avatar on msg. If they
// cannot be loaded, msg keeps the name it came with.
func (e *webServer) signMessage(r *http.Request, gameID, userID string, msg *model.GameStateMessage) {
	player, err := e.emojixUsecase.GamePlayer(r.Context(), gameID, userID)
	if err != nil {
		return
	}
	msg.Nickname, msg.Avatar = player.Nickname, player.Avatar
}
