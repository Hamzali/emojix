package emojix

import (
	"context"
	"crypto/rand"
	"emojix/model"
	"emojix/usecase"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"time"
)

type webServer struct {
	view          *htmlView
	emojixUsecase usecase.EmojixUsecase
	readTimeout   time.Duration
	checkHealth   func(context.Context) error
	stopping      context.Context
	admin         usecase.AdminUsecase
}

func NewWebServer(emojixUsecase usecase.EmojixUsecase, view *htmlView, opts ...Option) *webServer {
	e := &webServer{
		view:          view,
		emojixUsecase: emojixUsecase,
		readTimeout:   defaultReadTimeout,
		checkHealth:   func(context.Context) error { return nil },
		stopping:      context.Background(),
	}
	for _, opt := range opts {
		opt(e)
	}
	return e
}

func (e *webServer) mux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /static/", serveStatic)
	mux.HandleFunc("GET /healthz", e.Healthz)
	mux.HandleFunc("POST /game/new", e.NewGame)
	mux.HandleFunc("GET /game/{id}/join", e.orLinkPreview(e.JoinGame))
	mux.HandleFunc("GET /game/{id}", e.orLinkPreview(e.Game))
	mux.HandleFunc("GET /game/{id}/leaderboard", e.Leaderboard)
	mux.HandleFunc("GET /game/{id}/word", e.GameWord)
	mux.HandleFunc("POST /game/{id}/start", e.StartGame)
	mux.HandleFunc("POST /game/{id}/message", e.Message)
	mux.HandleFunc("POST /game/{id}/guess", e.Guess)
	mux.HandleFunc("POST /game/{id}/pick", e.PickWord)
	mux.HandleFunc("POST /game/{id}/skip", e.SkipTurn)
	mux.HandleFunc("POST /game/{id}/react", e.React)
	mux.HandleFunc("GET /game/{id}/hint", e.HintBoard)
	mux.HandleFunc("POST /game/{id}/hint", e.AddHint)
	mux.HandleFunc("POST /game/{id}/hint/undo", e.UndoHint)
	mux.HandleFunc("POST /game/{id}/hint/clear", e.ClearHint)
	mux.HandleFunc("GET /emoji.json", e.EmojiData)
	mux.HandleFunc("POST /game/{id}/again", e.PlayAgain)
	mux.HandleFunc("GET /game/{id}/sse", e.untilShutdown(e.Sse))
	mux.HandleFunc("GET /init", e.InitSession)
	mux.HandleFunc("POST /profile", e.UpdateProfile)
	e.adminRoutes(mux)
	mux.HandleFunc("GET /{$}", e.Index)
	e.webRoutes(mux)
	return mux
}

func (e *webServer) handleError(w http.ResponseWriter, err error, msg string) {
	log.Printf("%s: %v", msg, err)
	status, userMsg := userError(err)
	e.renderPage(w, status, e.view.failure, failure{Message: userMsg, Full: errors.Is(err, usecase.ErrJoinGameRoomFull)})
}

func isHtmx(r *http.Request) bool { return r.Header.Get("HX-Request") != "" }

func (e *webServer) rejectForm(w http.ResponseWriter, r *http.Request, err error, logMsg string) {
	if isHtmx(r) {
		e.rejectInput(w, err, logMsg)
		return
	}
	e.handleError(w, err, logMsg)
}

type failure struct {
	Message  string
	TryAgain string
	Full     bool
	Offline  bool
}

const userIdCookieKey = "userid"

type Session struct {
	UserID   string
	Nickname string
	Avatar   string
}

func (e *webServer) getSession(w http.ResponseWriter, r *http.Request) (Session, error) {
	user, err := e.cookieUser(r)
	if err == nil {
		return Session{UserID: user.ID, Nickname: user.Nickname, Avatar: user.Avatar}, nil
	}
	if !errors.Is(err, usecase.ErrUserNotFound) {
		e.handleError(w, err, "failed to get user")
		return Session{}, err
	}
	returnTo := "/"
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		returnTo = r.URL.RequestURI()
	}
	e.checkCookies(w, r, returnTo)
	return Session{}, err
}

func (e *webServer) cookieUser(r *http.Request) (model.User, error) {
	cookie, err := r.Cookie(userIdCookieKey)
	if err != nil {
		return model.User{}, usecase.ErrUserNotFound
	}
	user, err := e.emojixUsecase.GetUser(r.Context(), cookie.Value)
	user.ID = cookie.Value
	return user, err
}

const cookieCheckKey = "cookies"

func (e *webServer) InitSession(w http.ResponseWriter, r *http.Request) {
	from := localPath(r.URL.Query().Get("from"))
	_, err := e.cookieUser(r)
	if err == nil {
		http.Redirect(w, r, from, http.StatusFound)
		return
	}
	if !errors.Is(err, usecase.ErrUserNotFound) {
		e.handleError(w, err, "failed to get user")
		return
	}

	if _, err := r.Cookie(cookieCheckKey); err != nil {
		if r.URL.Query().Has(cookieCheckKey) {
			e.renderPage(w, http.StatusBadRequest, e.view.failure, failure{
				Message:  "Emojix needs cookies to know who you are. Allow them for this site, then try again.",
				TryAgain: "/init?from=" + url.QueryEscape(from),
			})
			return
		}
		e.checkCookies(w, r, from)
		return
	}

	if _, err := e.newSession(w, r); err != nil {
		return
	}
	e.setCookie(w, cookieCheckKey, "", -time.Second)
	http.Redirect(w, r, from, http.StatusFound)
}

func (e *webServer) checkCookies(w http.ResponseWriter, r *http.Request, from string) {
	e.setCookie(w, cookieCheckKey, "1", time.Minute)
	http.Redirect(w, r, "/init?"+cookieCheckKey+"&from="+url.QueryEscape(from), http.StatusFound)
}

func (e *webServer) newSession(w http.ResponseWriter, r *http.Request) (Session, error) {
	user, err := e.emojixUsecase.InitUser(r.Context())
	if err != nil {
		e.handleError(w, err, "failed to init user")
		return Session{}, err
	}
	e.setCookie(w, userIdCookieKey, user.ID, 365*24*time.Hour)
	return Session{UserID: user.ID, Nickname: user.Nickname, Avatar: user.Avatar}, nil
}

func (e *webServer) setCookie(w http.ResponseWriter, name, value string, maxAge time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value,
		Path: "/", MaxAge: int(maxAge.Seconds()), HttpOnly: true, SameSite: http.SameSiteLaxMode,
		Secure: os.Getenv("ENV") == "prod",
	})
}

func (e *webServer) Index(w http.ResponseWriter, r *http.Request) {
	session := Session{Nickname: "Player", Avatar: usecase.Avatars[0].ID}
	if _, err := r.Cookie(userIdCookieKey); err == nil || isBrowser(r) {
		user, err := e.cookieUser(r)
		switch {
		case errors.Is(err, usecase.ErrUserNotFound):
			if session, err = e.newSession(w, r); err != nil {
				return
			}
		case err != nil:
			e.handleError(w, err, "failed to get user")
			return
		default:
			session = Session{UserID: user.ID, Nickname: user.Nickname, Avatar: user.Avatar}
		}
	}
	e.renderLobby(w, r, session, http.StatusOK, lobbyForm{})
}

func (e *webServer) JoinGame(w http.ResponseWriter, r *http.Request) {
	session, err := e.getSession(w, r)
	if err != nil {
		return
	}
	e.seat(w, r, r.PathValue("id"), session.UserID)
}

func (e *webServer) seat(w http.ResponseWriter, r *http.Request, gameID, userID string) {
	err := e.emojixUsecase.JoinGame(r.Context(), gameID, userID)
	if err != nil && !errors.Is(err, usecase.ErrJoinGameUserAlreadyJoined) {
		e.handleError(w, err, "failed to join")
		return
	}
	http.Redirect(w, r, gameURL(gameID), http.StatusFound)
}

func gameURL(gameID string) string { return "/game/" + url.PathEscape(gameID) }

func (e *webServer) NewGame(w http.ResponseWriter, r *http.Request) {
	session, err := e.getSession(w, r)
	if err != nil {
		return
	}
	ctx := r.Context()

	err = parseForm(r)
	if errors.Is(err, usecase.ErrMessageTooLong) {
		e.renderLobby(w, r, session, http.StatusRequestEntityTooLarge, lobbyForm{
			ListID: ownWordsID,
			Error:  fmt.Sprintf("That's far too much text: %d words is the most. Go back to get it and shorten it.", usecase.MaxOwnWords),
		})
		return
	}
	if err != nil {
		e.handleError(w, err, "failed to parse form")
		return
	}
	form := lobbyForm{ListID: r.PostForm.Get("list-id"), OwnWords: r.PostForm.Get("own-words")}

	var game model.Game
	if form.ListID == ownWordsID {
		game, err = e.emojixUsecase.InitGameWithWords(ctx, session.UserID, form.OwnWords)
	} else {
		game, err = e.emojixUsecase.InitGame(ctx, session.UserID, form.ListID)
	}
	var wordsErr usecase.OwnWordsError
	if errors.As(err, &wordsErr) {
		form.Error = wordsErr.Error()
		e.renderLobby(w, r, session, http.StatusUnprocessableEntity, form)
		return
	}
	if typedTextWouldBeLost := form.ListID == ownWordsID; typedTextWouldBeLost && errors.Is(err, usecase.ErrTooFast) {
		var status int
		status, form.Error = userError(err)
		e.renderLobby(w, r, session, status, form)
		return
	}
	if err != nil {
		e.handleError(w, err, "failed to create game")
		return
	}

	http.Redirect(w, r, gameURL(game.ID), http.StatusSeeOther)
}

func (e *webServer) Game(w http.ResponseWriter, r *http.Request) {
	session, err := e.getSession(w, r)
	if err != nil {
		return
	}
	gameID := r.PathValue("id")

	gs, err := e.emojixUsecase.GameState(r.Context(), gameID, session.UserID)
	if errors.Is(err, usecase.ErrUserNotInGame) {
		e.seat(w, r, gameID, session.UserID)
		return
	}
	if err != nil {
		e.handleError(w, err, "failed to load game")
		return
	}

	onlyRedrawsNames := r.Header.Get("HX-Trigger") == "final"
	if gs.Finished && gs.NextGameID != "" && isHtmx(r) && !onlyRedrawsNames {
		w.Header().Set("HX-Redirect", gameURL(gs.NextGameID))
		return
	}

	page := GamePageViewParam{
		GameState:    gs,
		Now:          time.Now(),
		Version:      stateVersion(gs),
		NamesVersion: namesVersion(gs),
		HintsVersion: hintsVersion(gs),
		MaskedWord:   wordLetters(gs.Word),
		NextIsMe:     gs.NextTeller.ID == session.UserID,
		Headline:     headline(gs.Standings),
		Profile:      newProfileViewParam(session.Nickname, session.Avatar),
	}
	if gs.WaitingRoom {
		page.Invite = newInvite(r, gameID)
		openedTheGame := len(gs.Leaderboard) > 0 && gs.Leaderboard[0].Me
		page.Joined = !openedTheGame
	}
	w.Header().Set("Cache-Control", "no-store")
	e.renderPage(w, http.StatusOK, e.view.game, page)
}

var lineIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

func lineID(r *http.Request) string {
	if id := r.PostForm.Get("id"); lineIDPattern.MatchString(id) {
		return id
	}
	id := make([]byte, 16)
	rand.Read(id)
	return hex.EncodeToString(id)
}

func (e *webServer) Message(w http.ResponseWriter, r *http.Request) {
	session, err := e.getSession(w, r)
	if err != nil {
		return
	}
	gameID := r.PathValue("id")
	if err := parseForm(r); err != nil {
		e.rejectInput(w, err, "failed to parse form")
		return
	}

	msg := model.GameStateMessage{ID: lineID(r), Me: true, Content: r.PostForm.Get("content"), Nickname: session.Nickname}
	err = e.emojixUsecase.Message(model.WithLineID(r.Context(), msg.ID), gameID, session.UserID, msg.Content)
	if err != nil {
		e.rejectInput(w, err, "failed to send message")
		return
	}
	e.signMessage(r, gameID, session.UserID, &msg)
	e.renderFragment(w, http.StatusOK, "game-msg", msg)
}

func (e *webServer) PickWord(w http.ResponseWriter, r *http.Request) {
	session, err := e.getSession(w, r)
	if err != nil {
		return
	}
	gameID := r.PathValue("id")
	if err := parseForm(r); err != nil {
		e.handleError(w, err, "failed to parse form")
		return
	}
	err = e.emojixUsecase.PickWord(r.Context(), gameID, session.UserID, r.PostForm.Get("word-id"))
	wentOnAlready := errors.Is(err, usecase.ErrPickTooLate) || errors.Is(err, usecase.ErrAlreadyPicked)
	if err != nil && !wentOnAlready {
		e.rejectForm(w, r, err, "failed to pick word")
		return
	}
	http.Redirect(w, r, gameURL(gameID), http.StatusSeeOther)
}

func (e *webServer) Guess(w http.ResponseWriter, r *http.Request) {
	session, err := e.getSession(w, r)
	if err != nil {
		return
	}
	gameID := r.PathValue("id")
	if err := parseForm(r); err != nil {
		e.rejectInput(w, err, "failed to parse form")
		return
	}

	msg := model.GameStateMessage{ID: lineID(r), Me: true, Content: r.PostForm.Get("content"), Nickname: session.Nickname}
	result, err := e.emojixUsecase.Guess(model.WithLineID(r.Context(), msg.ID), gameID, session.UserID, msg.Content)
	if err != nil {
		e.rejectInput(w, err, "failed to process guess")
		return
	}
	e.signMessage(r, gameID, session.UserID, &msg)

	trigger := ""
	switch result {
	case usecase.GuessCorrect:
		trigger = "guessed"
		msg.Content, msg.IsSystem = usecase.GotItMessage(msg.Nickname), true
	case usecase.GuessClose:
		trigger = "closeguess"
		msg.IsGuess, msg.IsClose = true, true
	case usecase.GuessWordy:
		trigger = "wordyguess"
		msg.IsGuess, msg.IsClose = true, true
	case usecase.GuessAsChat:
		trigger = "notaguess"
	default:
		trigger = "wrongguess"
		msg.IsGuess = true
	}
	w.Header().Set("Hx-Trigger", trigger)
	e.renderFragment(w, http.StatusOK, "game-msg", msg)
}

func (e *webServer) React(w http.ResponseWriter, r *http.Request) {
	session, err := e.getSession(w, r)
	if err != nil {
		return
	}
	if err := parseForm(r); err != nil {
		e.rejectInput(w, err, "failed to parse form")
		return
	}
	err = e.emojixUsecase.React(r.Context(), r.PathValue("id"), session.UserID, r.PostForm.Get("turn-id"), r.PostForm.Get("emoji"))
	if err != nil {
		e.rejectInput(w, err, "failed to react")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (e *webServer) Leaderboard(w http.ResponseWriter, r *http.Request) {
	session, err := e.getSession(w, r)
	if err != nil {
		return
	}
	entries, err := e.emojixUsecase.Leaderboard(r.Context(), r.PathValue("id"), session.UserID)
	if err != nil {
		e.handleError(w, err, "failed to fetch leaderboard")
		return
	}
	e.renderFragment(w, http.StatusOK, "leaderboard", entries)
}

func (e *webServer) GameWord(w http.ResponseWriter, r *http.Request) {
	session, err := e.getSession(w, r)
	if err != nil {
		return
	}
	word, err := e.emojixUsecase.GameWord(r.Context(), r.PathValue("id"), session.UserID)
	if err != nil {
		e.handleError(w, err, "failed to fetch word")
		return
	}
	e.renderFragment(w, http.StatusOK, "game-word", wordLetters(word))
}
