package emojix

import (
	"emojix/model"
	"emojix/usecase"
	"errors"
	"net/http"
)

type ProfileViewParam struct {
	Nickname    string
	Avatar      string
	Avatars     []usecase.Avatar
	MaxLength   int
	Error       string
	AvatarError string
	Saved       bool
	Pending     bool
}

func newProfileViewParam(nickname, avatar string) ProfileViewParam {
	return ProfileViewParam{
		Nickname:  nickname,
		Avatar:    avatar,
		Avatars:   usecase.Avatars,
		MaxLength: usecase.MaxNicknameLength,
	}
}

func (e *webServer) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	session, err := e.getSession(w, r)
	if err != nil {
		return
	}
	err = parseForm(r)
	nickname, avatar := r.PostForm.Get("nickname"), r.PostForm.Get("avatar")
	if err == nil {
		err = e.emojixUsecase.UpdateProfile(r.Context(), session.UserID, nickname, avatar)
	}
	if errors.Is(err, usecase.ErrProfileLocked) {
		if pageRetriesByItself := r.PostForm.Get("pending") != ""; pageRetriesByItself {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		param := newProfileViewParam(nickname, avatar)
		param.Pending = true
		e.renderFragment(w, http.StatusAccepted, "profile-form", param)
		return
	}
	if err != nil {
		status, msg := userError(err)
		if msg == "" {
			e.handleError(w, err, "failed to save profile")
			return
		}
		param := newProfileViewParam(nickname, avatar)
		if errors.Is(err, usecase.ErrAvatarTaken) || errors.Is(err, usecase.ErrInvalidAvatar) {
			param.Avatar, param.AvatarError = session.Avatar, msg
		} else {
			param.Error = msg
		}
		e.renderFragment(w, status, "profile-form", param)
		return
	}

	if !isHtmx(r) {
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
	e.renderFragment(w, http.StatusOK, "profile-form", param)
}

func (e *webServer) signMessage(r *http.Request, gameID, userID string, msg *model.GameStateMessage) {
	player, err := e.emojixUsecase.GamePlayer(r.Context(), gameID, userID)
	if err != nil {
		return
	}
	msg.Nickname, msg.Avatar = player.Nickname, player.Avatar
}
