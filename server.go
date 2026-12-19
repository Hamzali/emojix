package emojix

import (
	"context"
	"emojix/model"
	"emojix/usecase"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

type webServer struct {
	view          View
	emojixUsecase usecase.EmojixUsecase
	// kickDelay is how long the Sse handler waits before kicking an
	// inactive user. It is a field (rather than a package var) so server
	// tests can inject a near-zero duration without touching global state.
	kickDelay time.Duration

	readTimeout time.Duration               // to receive a whole request; 0: no limit
	healthCheck func(context.Context) error // nil: always healthy
	stopping    context.Context             // done when the server shuts down
}

func NewWebServer(emojixUsecase usecase.EmojixUsecase, view View, opts ...Option) *webServer {
	e := &webServer{
		view:          view,
		emojixUsecase: emojixUsecase,
		kickDelay:     defaultKickDelay,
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
	mux.HandleFunc("POST /game/{id}/message", e.Message)
	mux.HandleFunc("POST /game/{id}/guess", e.Guess)
	mux.HandleFunc("POST /game/{id}/pick", e.PickWord)
	mux.HandleFunc("POST /game/{id}/again", e.PlayAgain)
	mux.HandleFunc("GET /game/{id}/sse", e.longLived(e.Sse))
	mux.HandleFunc("GET /init", e.InitSession)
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

const nicknameCookieKey = "nickname"

// defaultKickDelay is how long the Sse handler waits before kicking an
// inactive user in production.
const defaultKickDelay = time.Second * 30

type Session struct {
	UserID   string
	Nickname string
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

	nicknameCookie, err := r.Cookie(nicknameCookieKey)
	if err != nil {
		redirectToInit()
		return Session{}, err
	}

	// Cookies can outlive the DB (common when resetting local state). If the
	// user row is gone, force a fresh /init instead of failing later with an FK error.
	_, err = e.emojixUsecase.GetUser(r.Context(), userIdCookie.Value)
	if err != nil {
		redirectToInit()
		return Session{}, err
	}

	return Session{
		UserID:   userIdCookie.Value,
		Nickname: nicknameCookie.Value,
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
		if _, err := r.Cookie(nicknameCookieKey); err == nil {
			if _, err := e.emojixUsecase.GetUser(r.Context(), userIDCookie.Value); err == nil {
				http.Redirect(w, r, fromUrl, http.StatusFound)
				return
			}
		}
	}

	user, err := e.emojixUsecase.InitUser(r.Context())
	if err != nil {
		e.handleError(w, err, "failed to init user")
		return
	}

	w.Header().Add("Set-Cookie", setCookie(userIdCookieKey, user.ID))
	w.Header().Add("Set-Cookie", setCookie(nicknameCookieKey, user.Nickname))

	http.Redirect(w, r, fromUrl, http.StatusFound)
}

func (e *webServer) Index(w http.ResponseWriter, r *http.Request) {
	session, err := e.getSession(w, r)
	if err != nil {
		log.Println("no session redirecting to /init")
		return
	}

	lists, err := e.emojixUsecase.ListWordLists(r.Context())
	if err != nil {
		e.handleError(w, err, "failed to load word lists")
		return
	}

	err = e.view.renderIndexPage(w, IndexPageViewParam{Title: "Emojix!", Nickname: session.Nickname, Lists: lists, Rounds: roundChoices()})
	if err != nil {
		e.handleError(w, err, "failed to render template")
		return
	}
}

func (e *webServer) JoinGame(w http.ResponseWriter, r *http.Request) {
	session, err := e.getSession(w, r)
	if err != nil {
		return
	}
	gameID := r.PathValue("id")
	if gameID == "" {
		gameID = r.URL.Query().Get("game-id")
	}

	ctx := r.Context()

	err = e.emojixUsecase.JoinGame(ctx, gameID, session.UserID)
	// A player following the link again just wants to get back in.
	if err != nil && !errors.Is(err, usecase.ErrJoinGameUserAlreadyJoined) {
		e.handleError(w, err, "failed to join")
		return
	}

	gameUrl := fmt.Sprintf("/game/%s", gameID)
	http.Redirect(w, r, gameUrl, http.StatusFound)
}

func (e *webServer) NewGame(w http.ResponseWriter, r *http.Request) {
	session, err := e.getSession(w, r)
	if err != nil {
		return
	}
	ctx := r.Context()

	if err := parseForm(r); err != nil {
		e.handleError(w, err, "failed to parse form")
		return
	}
	listID := r.PostForm.Get("list-id")
	if listID == "" {
		http.Error(w, "list-id required", http.StatusBadRequest)
		return
	}

	rounds, err := parseRounds(r.PostForm.Get("rounds"))
	if err != nil {
		e.handleError(w, err, "failed to read rounds")
		return
	}

	game, err := e.emojixUsecase.InitGame(ctx, session.UserID, listID, rounds)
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
	if gameState.Finished && gameState.NextGameID != "" && r.Header.Get("HX-Request") != "" {
		w.Header().Set("HX-Redirect", "/game/"+gameState.NextGameID)
		return
	}

	pageData := GamePageViewParam{
		GameID:            gameState.GameID,
		Leaderboard:       gameState.Leaderboard,
		Messages:          gameState.Messages,
		MaskedWord:        strings.Split(gameState.Word, ""),
		EmojiHint:         gameState.Hint,
		TurnStartedAt:     gameState.TurnStartedAt,
		TurnDuration:      gameState.TurnDuration,
		AwaitingPick:      gameState.AwaitingPick,
		WaitingForPlayers: gameState.WaitingForPlayers,
		IsTeller:          gameState.IsTeller,
		TellerNickname:    gameState.TellerNickname,
		LetterCount:       gameState.LetterCount,
		WordCount:         gameState.WordCount,
		WordOptions:       gameState.WordOptions,
		TurnEnded:         gameState.TurnEnded,
		EmojiKeyboard:     TellerEmojiKeyboard,
		Round:             gameState.Round,
		Rounds:            gameState.Rounds,
		LastTurn:          gameState.LastTurn,
		Finished:          gameState.Finished,
		Headline:          headline(gameState.Standings),
		Standings:         gameState.Standings,
		Spectator:         gameState.Spectator,
		NextGameID:        gameState.NextGameID,
	}
	err = e.view.renderGamePage(w, pageData)
	if err != nil {
		e.handleError(w, err, "failed to render page")
		return
	}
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

	err = e.emojixUsecase.Message(ctx, gameID, session.UserID, content)
	if err != nil {
		e.rejectInput(w, err, "failed to send message")
		return
	}

	msg := model.GameStateMessage{Me: true, Content: content, Nickname: session.Nickname}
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
	if err := e.emojixUsecase.PickWord(r.Context(), gameID, session.UserID, wordID); err != nil &&
		// A double click already picked: show the running turn.
		!errors.Is(err, usecase.ErrAlreadyPicked) {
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
	correct, err := e.emojixUsecase.Guess(ctx, gameID, session.UserID, content)
	if err != nil {
		e.rejectInput(w, err, "failed to process guess")
		return
	}

	msg := model.GameStateMessage{Me: true, Nickname: session.Nickname}
	if correct {
		w.Header().Set("Hx-Trigger", "guessed")
		msg.Content = usecase.GotItMessage(session.Nickname)
		msg.IsSystem = true
	} else {
		w.Header().Set("Hx-Trigger", "wrongguess")
		msg.Content = content
		msg.IsGuess = true
	}
	err = e.view.renderGameMsg(w, msg)
	if err != nil {
		e.handleError(w, err, "failed to render")
		return
	}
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

	pageParam := GameWordViewParam{strings.Split(gameWord, "")}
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
		// No kick is scheduled here: an outsider must not affect the game. The
		// page reacts to the refusal by rejoining, see game.gohtml.
		status, msg := userError(err)
		log.Printf("sse refused for game %s: %v", gameID, err)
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

	sendSseMsg := func(msgType string, content string) error {
		safeContent := strings.ReplaceAll(content, "\n", "")
		sseContent := fmt.Sprintf("event: %s\ndata: %s\n\n", msgType, safeContent)
		io.WriteString(w, sseContent)
		err := rc.Flush()
		return err

	}

	err = sendSseMsg("init", "")
	if err != nil {
		log.Printf("failed to flush with err: %v", err)
		return
	}

	err = e.emojixUsecase.GameUpdates(r.Context(), gameID, userID, func(notifType string, data string) error {
		if notifType == "msg" {
			msgNotif := usecase.GameMsgNotification{}

			err := msgNotif.ParseData(data)
			if err != nil {
				return err
			}

			gameMsg := model.GameStateMessage{
				Me:       userID == msgNotif.UserID,
				Nickname: msgNotif.Nickname,
				Content:  msgNotif.Content,
				IsSystem: msgNotif.IsSystem,
			}
			var sseContent strings.Builder
			err = e.view.renderGameMsg(&sseContent, gameMsg)
			if err != nil {
				return err
			}

			sseMsg := sseContent.String()

			err = sendSseMsg(notifType, sseMsg)

			return err
		}

		err := sendSseMsg(notifType, data)

		return err
	})

	if err != nil {
		log.Printf("failed to send message: %v", err)
	}

	go func() {
		// TODO: experiment and find a better wait amount
		// NOTE: should be higher than the turn start wait time
		time.Sleep(e.kickDelay)

		ctx := context.Background()
		err := e.emojixUsecase.KickInactiveUser(ctx, gameID, userID)
		if err != nil {
			log.Println("failed to kick inactive user", err)
		}
	}()
}
