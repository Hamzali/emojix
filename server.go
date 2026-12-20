package emojix

import (
	"context"
	"crypto/rand"
	"emojix/model"
	"emojix/usecase"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

type webServer struct {
	view          View
	emojixUsecase usecase.EmojixUsecase

	readTimeout time.Duration               // to receive a whole request; 0: no limit
	healthCheck func(context.Context) error // nil: always healthy
	stopping    context.Context             // done when the server shuts down
}

func NewWebServer(emojixUsecase usecase.EmojixUsecase, view View, opts ...Option) *webServer {
	e := &webServer{
		view:          view,
		emojixUsecase: emojixUsecase,
		readTimeout:   defaultReadTimeout,
	}
	for _, opt := range opts {
		opt(e)
	}
	return e
}

// mux returns the router with every route registered. It is shared by Serve
// and by routing tests so the test exercises the real route table.
func (e *webServer) mux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("GET /static/", staticHandler())
	mux.HandleFunc("GET /healthz", e.Healthz)
	mux.HandleFunc("POST /game/new", e.NewGame)
	mux.HandleFunc("GET /game/join", e.JoinGame)
	mux.HandleFunc("GET /game/{id}/join", e.JoinGame)
	mux.HandleFunc("GET /game/{id}", e.Game)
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
	mux.HandleFunc("GET /game/{id}/sse", e.longLived(e.Sse))
	mux.HandleFunc("GET /init", e.InitSession)
	mux.HandleFunc("POST /profile", e.UpdateProfile)
	mux.HandleFunc("GET /", e.Index)
	return mux
}

func (e *webServer) handleError(w http.ResponseWriter, err error, msg string) {
	log.Printf("%s: %v\n", msg, err)
	status, userMsg := userError(err)
	w.WriteHeader(status)
	_ = e.view.renderErrorPage(w, userMsg)
}

const userIdCookieKey = "userid"

type Session struct {
	UserID   string
	Nickname string
	Avatar   string
}

func (e *webServer) getSession(w http.ResponseWriter, r *http.Request) (Session, error) {
	redirectToInit := func() {
		// POST/non-GET targets are not safe to replay after /init (which always
		// finishes with a GET redirect), so fall back to home in that case.
		from := r.URL.Path
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			from = "/"
		}
		toUrl := fmt.Sprintf("/init?from=%s", from)
		http.Redirect(w, r, toUrl, http.StatusFound)
	}

	userIdCookie, err := r.Cookie(userIdCookieKey)
	if err != nil {
		redirectToInit()
		return Session{}, err
	}

	// Cookies can outlive the DB (common when resetting local state). If the
	// user row is gone, force a fresh /init instead of failing later with an FK error.
	user, err := e.emojixUsecase.GetUser(r.Context(), userIdCookie.Value)
	if err != nil {
		redirectToInit()
		return Session{}, err
	}

	return Session{
		UserID:   userIdCookie.Value,
		Nickname: user.Nickname,
		Avatar:   user.Avatar,
	}, nil
}

func setCookie(key string, value string) string {
	cookieOptions := []string{"Path=/", "HttpOnly", "SameSite=Lax", "Max-Age=31536000"}

	// TODO: setup a general config and consume here
	if os.Getenv("ENV") == "prod" {
		cookieOptions = append(cookieOptions, "Secure")
	}

	return fmt.Sprintf("%s=%s; %s", key, value, strings.Join(cookieOptions, "; "))
}

func (e *webServer) InitSession(w http.ResponseWriter, r *http.Request) {
	fromUrl := localPath(r.URL.Query().Get("from"))

	// Reuse a still-valid session instead of minting a new user every visit.
	if userIDCookie, err := r.Cookie(userIdCookieKey); err == nil {
		if _, err := e.emojixUsecase.GetUser(r.Context(), userIDCookie.Value); err == nil {
			http.Redirect(w, r, fromUrl, http.StatusFound)
			return
		}
	}

	user, err := e.emojixUsecase.InitUser(r.Context())
	if err != nil {
		e.handleError(w, err, "failed to init user")
		return
	}

	w.Header().Add("Set-Cookie", setCookie(userIdCookieKey, user.ID))

	http.Redirect(w, r, fromUrl, http.StatusFound)
}

func (e *webServer) Index(w http.ResponseWriter, r *http.Request) {
	session, err := e.getSession(w, r)
	if err != nil {
		log.Println("no session redirecting to /init")
		return
	}

	e.renderLobby(w, r, session, http.StatusOK, lobbyForm{Rounds: usecase.DefaultRounds})
}

func (e *webServer) JoinGame(w http.ResponseWriter, r *http.Request) {
	session, err := e.getSession(w, r)
	if err != nil {
		return
	}
	gameID := r.PathValue("id")
	if gameID == "" {
		gameID = gameIDFrom(r.URL.Query().Get("game-id"))
	}

	ctx := r.Context()

	err = e.emojixUsecase.JoinGame(ctx, gameID, session.UserID)
	// A player following the link again just wants to get back in.
	if err != nil && !errors.Is(err, usecase.ErrJoinGameUserAlreadyJoined) {
		e.handleError(w, err, "failed to join")
		return
	}

	gameUrl := "/game/" + url.PathEscape(gameID)
	http.Redirect(w, r, gameUrl, http.StatusFound)
}

func (e *webServer) NewGame(w http.ResponseWriter, r *http.Request) {
	session, err := e.getSession(w, r)
	if err != nil {
		return
	}
	ctx := r.Context()

	if err := parseForm(r); errors.Is(err, usecase.ErrMessageTooLong) {
		// The text did not arrive, so only the browser can bring it back.
		e.renderLobby(w, r, session, http.StatusRequestEntityTooLarge, lobbyForm{
			ListID: ownWordsID, Rounds: usecase.DefaultRounds,
			Error: fmt.Sprintf("That's far too much text: %d words is the most. Go back to get it and shorten it.", usecase.MaxOwnWords),
		})
		return
	} else if err != nil {
		e.handleError(w, err, "failed to parse form")
		return
	}
	form, err := readLobbyForm(r.PostForm)
	if err != nil {
		e.handleError(w, err, "failed to read rounds")
		return
	}
	if form.ListID == "" {
		http.Error(w, "list-id required", http.StatusBadRequest)
		return
	}

	var game model.Game
	if form.ListID == ownWordsID {
		game, err = e.emojixUsecase.InitGameWithWords(ctx, session.UserID, form.OwnWords, form.Rounds, form.Pace)
	} else {
		game, err = e.emojixUsecase.InitGame(ctx, session.UserID, form.ListID, form.Rounds, form.Pace)
	}
	var wordsErr usecase.OwnWordsError
	if errors.As(err, &wordsErr) {
		form.Error = wordsErr.Error()
		e.renderLobby(w, r, session, http.StatusUnprocessableEntity, form)
		return
	}
	if errors.Is(err, usecase.ErrTooFast) && form.ListID == ownWordsID { // keep the typed text
		var status int
		status, form.Error = userError(err)
		e.renderLobby(w, r, session, status, form)
		return
	}
	if err != nil {
		e.handleError(w, err, "failed to create game")
		return
	}

	http.Redirect(w, r, fmt.Sprintf("/game/%s", game.ID), http.StatusSeeOther)
}

func (e *webServer) Game(w http.ResponseWriter, r *http.Request) {
	session, err := e.getSession(w, r)
	if err != nil {
		return
	}
	gameID := r.PathValue("id")

	ctx := r.Context()

	gameState, err := e.emojixUsecase.GameState(ctx, gameID, session.UserID)
	if err != nil {
		if errors.Is(err, usecase.ErrUserNotInGame) {
			if joinErr := e.emojixUsecase.JoinGame(ctx, gameID, session.UserID); joinErr != nil && !errors.Is(joinErr, usecase.ErrJoinGameUserAlreadyJoined) {
				e.handleError(w, joinErr, "failed to join")
				return
			}
			http.Redirect(w, r, fmt.Sprintf("/game/%s", gameID), http.StatusFound)
			return
		}
		e.handleError(w, err, "failed to load game")
		return
	}

	// A final screen refreshes itself when the rematch is created: take it there.
	// Not when it only redraws the names ("final" is the id of that element).
	if gameState.Finished && gameState.NextGameID != "" && r.Header.Get("HX-Request") != "" && r.Header.Get("HX-Trigger") != "final" {
		w.Header().Set("HX-Redirect", "/game/"+gameState.NextGameID)
		return
	}

	// Coming back to an old copy of the page would set its clock wrong.
	w.Header().Set("Cache-Control", "no-store")
	pageData := GamePageViewParam{
		Now:               time.Now(),
		GameID:            gameState.GameID,
		Version:           stateVersion(gameState),
		NamesVersion:      namesVersion(gameState),
		HintsVersion:      hintsVersion(gameState),
		TurnID:            gameState.TurnID,
		Leaderboard:       gameState.Leaderboard,
		Messages:          gameState.Messages,
		MaskedWord:        wordLetters(gameState.Word),
		Hints:             gameState.Hints,
		TurnStartedAt:     gameState.TurnStartedAt,
		TurnDuration:      gameState.TurnDuration,
		AwaitingPick:      gameState.AwaitingPick,
		WaitingRoom:       gameState.WaitingRoom,
		CanStart:          gameState.CanStart,
		WaitingForPlayers: gameState.WaitingForPlayers,
		LeftPlayers:       gameState.LeftPlayers,
		EndReason:         gameState.EndReason,
		AutoPicked:        gameState.AutoPicked,
		CanSkip:           gameState.CanSkip,
		IdleWarnAt:        gameState.IdleWarnAt,
		IdleAt:            gameState.IdleAt,
		IsTeller:          gameState.IsTeller,
		TellerNickname:    gameState.TellerNickname,
		TellerAvatar:      gameState.TellerAvatar,
		LetterCount:       gameState.LetterCount,
		WordCount:         gameState.WordCount,
		WordOptions:       gameState.WordOptions,
		TurnEnded:         gameState.TurnEnded,
		Round:             gameState.Round,
		Rounds:            gameState.Rounds,
		LastTurn:          gameState.LastTurn,
		Recap:             gameState.Recap,
		NextTeller:        gameState.NextTeller,
		NextIsMe:          gameState.NextTeller.ID == session.UserID,
		Finished:          gameState.Finished,
		Headline:          headline(gameState.Standings),
		Standings:         gameState.Standings,
		Spectator:         gameState.Spectator,
		NextGameID:        gameState.NextGameID,
		Gallery:           gameState.Gallery,
		Awards:            gameState.Awards,
		Profile:           newProfileViewParam(session.Nickname, session.Avatar),
	}
	if pageData.WaitingRoom {
		pageData.Invite = newInvite(r, gameID)
		pageData.Pace = usecase.PaceLabel(gameState.Pace)
		// Without points the leaderboard is in the order of joining.
		pageData.Joined = len(gameState.Leaderboard) > 0 && !gameState.Leaderboard[0].Me
	}
	err = e.view.renderGamePage(w, pageData)
	if err != nil {
		e.handleError(w, err, "failed to render page")
		return
	}
}

var lineIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

// lineID returns the id the page made up for its line. Every line gets one, also
// those that are kept back: without it they would stand out.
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
	ctx := r.Context()

	// get message content from form body content field
	err = parseForm(r)
	if err != nil {
		e.rejectInput(w, err, "failed to parse form")
		return
	}

	content := r.PostForm.Get("content")

	id := lineID(r)
	err = e.emojixUsecase.Message(model.WithLineID(ctx, id), gameID, session.UserID, content)
	if err != nil {
		e.rejectInput(w, err, "failed to send message")
		return
	}

	msg := model.GameStateMessage{ID: id, Me: true, Content: content, Nickname: session.Nickname}
	e.signMessage(r, gameID, session.UserID, &msg)
	err = e.view.renderGameMsg(w, msg)
	if err != nil {
		e.handleError(w, err, "failed to render")
		return
	}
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
	wordID := r.PostForm.Get("word-id")
	err = e.emojixUsecase.PickWord(r.Context(), gameID, session.UserID, wordID)
	// Late or double clicks are no failure: just show how the game went on.
	if err != nil && !errors.Is(err, usecase.ErrPickTooLate) && !errors.Is(err, usecase.ErrAlreadyPicked) {
		if r.Header.Get("HX-Request") != "" {
			e.rejectInput(w, err, "failed to pick word")
			return
		}
		e.handleError(w, err, "failed to pick word")
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/game/%s", gameID), http.StatusSeeOther)
}

func (e *webServer) Guess(w http.ResponseWriter, r *http.Request) {
	session, err := e.getSession(w, r)
	if err != nil {
		return
	}
	gameID := r.PathValue("id")
	ctx := r.Context()

	// get message content from form body content field
	err = parseForm(r)
	if err != nil {
		e.rejectInput(w, err, "failed to parse form")
		return
	}

	content := r.PostForm.Get("content")

	// process message
	id := lineID(r)
	result, err := e.emojixUsecase.Guess(model.WithLineID(ctx, id), gameID, session.UserID, content)
	if err != nil {
		e.rejectInput(w, err, "failed to process guess")
		return
	}

	msg := model.GameStateMessage{ID: id, Me: true, Nickname: session.Nickname}
	e.signMessage(r, gameID, session.UserID, &msg)
	msg.Content = content
	switch result {
	case usecase.GuessCorrect:
		w.Header().Set("Hx-Trigger", "guessed")
		msg.Content = usecase.GotItMessage(msg.Nickname)
		msg.IsSystem = true
	case usecase.GuessClose:
		w.Header().Set("Hx-Trigger", "closeguess")
		msg.IsGuess, msg.IsClose = true, true
	case usecase.GuessWordy:
		w.Header().Set("Hx-Trigger", "wordyguess")
		msg.IsGuess, msg.IsClose = true, true
	case usecase.GuessAsChat:
		w.Header().Set("Hx-Trigger", "notaguess")
	default:
		w.Header().Set("Hx-Trigger", "wrongguess")
		msg.IsGuess = true
	}
	err = e.view.renderGameMsg(w, msg)
	if err != nil {
		e.handleError(w, err, "failed to render")
		return
	}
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
	w.WriteHeader(http.StatusNoContent) // the sender gets it like everyone else
}

func (e *webServer) Leaderboard(w http.ResponseWriter, r *http.Request) {
	session, err := e.getSession(w, r)
	if err != nil {
		return
	}
	gameID := r.PathValue("id")
	ctx := r.Context()

	leaderboardEntries, err := e.emojixUsecase.Leaderboard(ctx, gameID, session.UserID)
	if err != nil {
		e.handleError(w, err, "failed to fetch leaderboard")
		return
	}

	vieaParam := GameLeaderboardViewParam{leaderboardEntries}
	err = e.view.renderGameLeaderboard(w, vieaParam)
	if err != nil {
		e.handleError(w, err, "failed to render leaderboard")
		return
	}
}

func (e *webServer) GameWord(w http.ResponseWriter, r *http.Request) {
	session, err := e.getSession(w, r)
	if err != nil {
		return
	}
	gameID := r.PathValue("id")
	ctx := r.Context()

	gameWord, err := e.emojixUsecase.GameWord(ctx, gameID, session.UserID)
	if err != nil {
		e.handleError(w, err, "failed to fetch word")
		return
	}

	pageParam := GameWordViewParam{wordLetters(gameWord)}
	err = e.view.renderGameWord(w, pageParam)
	if err != nil {
		e.handleError(w, err, "failed to render word")
		return
	}
}

// checkSsePlayer returns the session's user if they are playing the game.
func (e *webServer) checkSsePlayer(r *http.Request, gameID string) (string, error) {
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
		// The page reacts to the refusal by rejoining, see game.gohtml.
		status, msg := userError(err)
		log.Printf("sse refused for game %q: %v", gameID, err)
		http.Error(w, msg, status)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")

	// Never log the user ID: it is the whole session credential.
	log.Printf("sse connected, game %q", gameID)

	rc := http.NewResponseController(w)
	if rc == nil {
		w.WriteHeader(http.StatusInternalServerError)
		log.Println("failed to intialize the response controller")
		return
	}

	// The connection may serve other requests after this one.
	defer func() { _ = rc.SetWriteDeadline(time.Time{}) }()
	sendSseMsg := func(msgType string, content string) error {
		// A client that stopped reading must not hold this handler forever.
		_ = rc.SetWriteDeadline(time.Now().Add(sseWriteTimeout))
		if _, err := io.WriteString(w, formatSseMsg(msgType, content)); err != nil {
			return err
		}
		return rc.Flush()
	}

	sendGameMsg := func(m model.GameStateMessage) error {
		var html strings.Builder
		if err := e.view.renderGameMsg(&html, m); err != nil {
			return err
		}
		return sendSseMsg("msg", html.String())
	}

	// With an ID, a browser that loses the stream sends it when it reconnects.
	_, err = io.WriteString(w, "id: open\n")
	if err == nil {
		err = sendSseMsg("init", "")
	}
	if err != nil {
		log.Printf("failed to flush with err: %v", err)
		return
	}

	err = e.emojixUsecase.GameUpdates(r.Context(), gameID, userID, func(notifType string, data string) error {
		if notifType == usecase.SyncEvent {
			missed, stale, renamed, hinted := e.checkPage(r, gameID, userID)
			if stale {
				return sendSseMsg("resync", "")
			}
			if renamed {
				if err := sendSseMsg((&usecase.ProfileNotification{}).GetType(), ""); err != nil {
					return err
				}
			}
			if hinted {
				if err := sendSseMsg((&usecase.HintNotification{}).GetType(), ""); err != nil {
					return err
				}
			}
			for _, m := range missed {
				if err := sendGameMsg(m); err != nil {
					return err
				}
			}
			return nil
		}
		if notifType == "msg" {
			msgNotif := usecase.GameMsgNotification{}

			err := msgNotif.ParseData(data)
			if err != nil {
				return err
			}

			msg := model.GameStateMessage{
				ID:       msgNotif.ID,
				Me:       userID == msgNotif.UserID,
				Nickname: msgNotif.Nickname,
				Content:  msgNotif.Content,
				IsSystem: msgNotif.IsSystem,
				IsClose:  msgNotif.IsClose,
			}
			e.signMessage(r, gameID, msgNotif.UserID, &msg)
			return sendGameMsg(msg)
		}

		if notifType == "reaction" {
			reaction := usecase.ReactionNotification{}
			if err := reaction.ParseData(data); err != nil {
				return err
			}
			var html strings.Builder
			if err := e.view.renderReaction(&html, reaction); err != nil {
				return err
			}
			return sendSseMsg(notifType, html.String())
		}

		err := sendSseMsg(notifType, data)

		return err
	})

	if err != nil {
		log.Printf("failed to send message: %v", err)
	}
}
