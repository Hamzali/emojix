package emojix

import (
	"emojix/model"
	"emojix/usecase"
	"errors"
	"net/http"
)

type ProfileViewParam struct {
	Nickname  string
	Avatar    string
	Avatars   []usecase.Avatar
	MaxLength int
	Error     string // why the last save was rejected, shown to the player
	Saved     bool
	Pending   bool // the page saves it by itself once the turn is over
}

func newProfileViewParam(nickname, avatar string) ProfileViewParam {
	return ProfileViewParam{
		Nickname:  nickname,
		Avatar:    avatar,
		Avatars:   usecase.Avatars,
		MaxLength: usecase.MaxNicknameLength,
	}
}

// UpdateProfile saves the name and avatar and answers with the form again, so
// it works the same in the lobby and in a running game.
func (e *webServer) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	session, err := e.getSession(w, r)
	if err != nil {
		return
	}
	// Reading a form that failed to parse just gives empty values.
	err = parseForm(r)
	nickname, avatar := r.PostForm.Get("nickname"), r.PostForm.Get("avatar")
	if err == nil {
		err = e.emojixUsecase.UpdateProfile(r.Context(), session.UserID, nickname, avatar)
	}
	if errors.Is(err, usecase.ErrProfileLocked) {
		if r.PostForm.Get("pending") != "" { // the page is asking again, see profile-form
			w.WriteHeader(http.StatusNoContent)
			return
		}
		param := newProfileViewParam(nickname, avatar)
		param.Pending = true
		w.WriteHeader(http.StatusAccepted)
		_ = e.view.renderProfileForm(w, param)
		return
	}
	if err != nil {
		status, msg := userError(err)
		if msg == "" {
			e.handleError(w, err, "failed to save profile")
			return
		}
		param := newProfileViewParam(nickname, avatar)
		param.Error = msg
		w.WriteHeader(status)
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
