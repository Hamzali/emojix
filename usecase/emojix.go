package usecase

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"emojix/model"
	"emojix/repository"
	"emojix/service"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"sync"
	"time"
)

type GameUpdateHandler = func(notifType string, data string) error

var ErrUserNotFound = errors.New("user not found")

var ErrUserNotInGame = errors.New("user not in the game")

type EmojixUsecase interface {
	InitUser(ctx context.Context) (model.User, error)
	GetUser(ctx context.Context, userID string) (model.User, error)
	TurnLength(pace string) time.Duration
	ListWordLists(ctx context.Context) ([]model.WordList, error)
	InitGame(ctx context.Context, userID string, listID string, rounds int, pace string) (model.Game, error)
	InitGameWithWords(ctx context.Context, userID, text string, rounds int, pace string) (model.Game, error)
	JoinGame(ctx context.Context, gameID string, userID string) error
	StartGame(ctx context.Context, gameID, userID string) error
	SkipTurn(ctx context.Context, gameID, userID, turnID string) error
	PlayAgain(ctx context.Context, gameID, userID string) (nextGameID string, err error)
	PickWord(ctx context.Context, gameID string, userID string, wordID string) error
	Guess(ctx context.Context, gameID string, userID string, word string) (GuessResult, error)
	Message(ctx context.Context, gameID string, userID string, word string) error
	AddHint(ctx context.Context, gameID, userID, emoji string) error
	UndoHint(ctx context.Context, gameID, userID string) error
	ClearHint(ctx context.Context, gameID, userID string) error
	React(ctx context.Context, gameID, userID, turnID, emoji string) error
	GameState(ctx context.Context, gameID string, userID string) (model.GameState, error)
	GameUpdates(ctx context.Context, gameID string, userID string, handler GameUpdateHandler) error
	CheckPlayer(ctx context.Context, gameID, userID string) error
	Leaderboard(ctx context.Context, gameID, userID string) ([]model.LeaderboardEntry, error)
	GameWord(ctx context.Context, gameID, userID string) (string, error)
	UpdateProfile(ctx context.Context, userID, nickname, avatar string) error
	GamePlayer(ctx context.Context, gameID, userID string) (model.Player, error)
}

type Timings struct {
	Turn   time.Duration
	Pick   time.Duration
	Gap    time.Duration
	Rejoin time.Duration
}

var DefaultTimings = Timings{
	Turn:   80 * time.Second,
	Pick:   20 * time.Second,
	Gap:    6 * time.Second,
	Rejoin: 30 * time.Second,
}

type Option func(*emojixUsecase)

func WithTimings(t Timings) Option {
	if t.Rejoin == 0 {
		t.Rejoin = DefaultTimings.Rejoin
	}
	return func(e *emojixUsecase) { e.timings = t }
}

func NewEmojixUsecase(
	userRepo repository.UserRepository,
	gameRepo repository.GameRepository,
	wordRepo repository.WordRepository,
	unitOfWorkFactory repository.UnitOfWorkFactory,
	gameNotifier service.GameNotifier,
	gameLoop service.GameLoop,
	clock service.Clock,
	opts ...Option,
) EmojixUsecase {
	uc := &emojixUsecase{
		userRepo:          userRepo,
		gameRepo:          gameRepo,
		wordRepo:          wordRepo,
		unitOfWorkFactory: unitOfWorkFactory,
		gameNotifier:      gameNotifier,
		gameLoop:          gameLoop,
		clock:             clock,
		timings:           DefaultTimings,
		actionLimiter:     rateLimiter{burst: actionBurst, interval: actionInterval},
		newGameLimiter:    rateLimiter{burst: newGameBurst, interval: newGameInterval},
		reactionLimiter:   rateLimiter{burst: reactionBurst, interval: reactionInterval},
	}
	for _, opt := range opts {
		opt(uc)
	}

	gameLoop.SetOnTurnEndHandler(uc.onTurnEnd)
	gameLoop.SetOnPickTimeoutHandler(uc.onPickTimeout)

	return uc
}

type emojixUsecase struct {
	userRepo          repository.UserRepository
	gameRepo          repository.GameRepository
	wordRepo          repository.WordRepository
	unitOfWorkFactory repository.UnitOfWorkFactory
	gameNotifier      service.GameNotifier
	gameLoop          service.GameLoop
	clock             service.Clock
	timings           Timings
	startMu           sync.Mutex
	seats             seatWatcher
	actionLimiter     rateLimiter
	newGameLimiter    rateLimiter
	reactionLimiter   rateLimiter
}

func (e *emojixUsecase) GameUpdates(ctx context.Context, gameID string, userID string, handler GameUpdateHandler) error {
	gameSubCh, cleanup := e.gameNotifier.Sub(gameID, userID)
	defer cleanup()
	e.streamOpened(seat{gameID, userID})
	defer e.streamClosed(seat{gameID, userID})

	letters := e.nextLetters(ctx, gameID)
	if err := handler(SyncEvent, ""); err != nil {
		return err
	}
	e.playerConnected(ctx, gameID)

	for {
		select {
		case <-letters:
			if e.lettersDue(ctx, gameID) {
				if err := handler((&LettersNotification{}).GetType(), ""); err != nil {
					return err
				}
			}
			letters = e.nextLetters(ctx, gameID)
		case notif, ok := <-gameSubCh:
			if !ok {
				return ErrFellBehind
			}
			switch n := notif.(type) {
			case *WordPickedNotification:
				letters = e.nextLetters(ctx, gameID)
			case *GameMsgNotification:
				if n.OnlyFor != "" && n.OnlyFor != userID {
					continue
				}
			case *ReactionNotification:
				if !n.isFor(userID) {
					continue
				}
			}
			err := handler(notif.GetType(), notif.GetData())
			if err != nil {
				return err
			}
		case <-ctx.Done():
			return nil
		}
	}
}

func GotItMessage(nickname string) string {
	return nickname + " got it!"
}

const minPlayersToStart = 2

func (e *emojixUsecase) ListWordLists(ctx context.Context) ([]model.WordList, error) {
	return e.wordRepo.GetLists(ctx)
}

func (e *emojixUsecase) GameState(ctx context.Context, gameID string, currentUserID string) (model.GameState, error) {
	gameState := model.GameState{}
	game, err := e.gameRepo.FindByID(ctx, gameID)
	if errors.Is(err, sql.ErrNoRows) {
		return gameState, ErrGameNotFound
	}
	if err != nil {
		return gameState, err
	}
	if !game.FinishedAt.IsZero() {
		return e.finalState(ctx, game, currentUserID)
	}

	players, err := e.gameRepo.GetPlayers(ctx, gameID)
	if err != nil {
		return gameState, err
	}
	players = withDisplayNames(players)

	activePlayers := e.filterActivePlayers(players)
	err = e.isPlayerInGame(currentUserID, activePlayers)
	if err != nil {
		return gameState, err
	}

	if game.StartedAt.IsZero() {
		return e.waitingRoom(game, currentUserID, activePlayers), nil
	}

	messages, err := e.gameRepo.GetMessages(ctx, gameID)
	if err != nil {
		return gameState, err
	}

	scores, err := e.gameRepo.GetScores(ctx, gameID)
	if err != nil {
		return gameState, err
	}

	gameState.Messages = chatLines(messages, scores, players, currentUserID)

	latestTurn, err := e.gameRepo.GetLatestTurn(ctx, gameID)
	noTurnYet := errors.Is(err, sql.ErrNoRows)
	if err != nil && !noTurnYet {
		return gameState, err
	}
	if noTurnYet || (len(activePlayers) < minPlayersToStart && !e.gameLoop.Running(gameID)) {
		gameState.GameID = gameID
		gameState.CurrentUserID = currentUserID
		gameState.WaitingForPlayers = true
		for _, p := range players {
			if p.State == model.InactivePlayerState {
				gameState.LeftPlayers = append(gameState.LeftPlayers, p.Nickname)
			}
		}
		gameState.Leaderboard = e.buildLeaderboard(currentUserID, "", "", scores, activePlayers)
		return gameState, nil
	}

	gameState.TurnID = latestTurn.ID
	gameState.GameID = gameID
	gameState.CurrentUserID = currentUserID
	gameState.IsTeller = latestTurn.TellerID == currentUserID
	gameState.AwaitingPick = latestTurn.WordID == ""
	gameState.EndReason = latestTurn.EndReason
	if teller, err := findPlayer(activePlayers, latestTurn.TellerID); err == nil {
		gameState.TellerNickname, gameState.TellerAvatar = teller.Nickname, teller.Avatar
	}

	gameState.Leaderboard = e.buildLeaderboard(currentUserID, latestTurn.ID, latestTurn.TellerID, scores, activePlayers)

	turns, err := e.gameRepo.CountTurnsByTeller(ctx, gameID)
	if err != nil {
		return gameState, err
	}
	told := roundsTold(players, turns)
	next, more := nextTeller(activePlayers, told, game.Rounds, latestTurn.TellerID)
	gameState.LastTurn = !more
	endTurn := func() error {
		gameState.TurnEnded = true
		over, err := e.noTurnsLeft(ctx, gameID, activePlayers)
		if err != nil {
			return err
		}
		gameState.LastTurn = over
		if !over && len(activePlayers) >= minPlayersToStart {
			gameState.NextTeller = next
		}
		return nil
	}
	gameState.Round, gameState.Rounds = currentRound(told), game.Rounds

	if gameState.AwaitingPick {
		gameState.TurnStartedAt = latestTurn.CreatedAt
		gameState.TurnDuration = e.paced(latestTurn.Pace).Pick
		if e.pickExpired(latestTurn) || !latestTurn.EndedAt.IsZero() {
			return gameState, endTurn()
		}
		if gameState.IsTeller {
			opts, err := e.loadWordOptions(ctx, latestTurn)
			if err != nil {
				return gameState, err
			}
			gameState.WordOptions = opts
			return gameState, nil
		}
		story, ok, err := e.storyBefore(ctx, latestTurn)
		if ok {
			gameState.Recap = turnRecap(story.GameTurn, story.Word, scores, players, currentUserID)
		}
		return gameState, err
	}

	word, err := e.wordRepo.FindByID(ctx, latestTurn.WordID)
	if err != nil {
		return gameState, err
	}

	gameState.Hints = strings.Fields(latestTurn.EmojiHint)
	gameState.TurnStartedAt = latestTurn.StartedAt
	gameState.TurnDuration = e.paced(latestTurn.Pace).Turn
	gameState.LetterCount, gameState.WordCount = wordShape(word.Word)

	if e.turnOver(latestTurn) || allGuessed(activePlayers, scores, latestTurn) {
		gameState.Word = word.Word
		gameState.Recap = turnRecap(latestTurn, word.Word, scores, players, currentUserID)
		return gameState, endTurn()
	}

	gameState.Word = e.wordShownTo(currentUserID, latestTurn, word.Word, scores)
	if gameState.IsTeller {
		messages = slices.DeleteFunc(messages, func(m model.Message) bool { return m.CreatedAt.Before(latestTurn.StartedAt) })
		gameState.Messages = chatLines(messages, scores, players, currentUserID)
		solved := anyoneSolved(scores, latestTurn.ID)
		gameState.CanSkip = latestTurn.EmojiHint == "" && !solved
		if latestTurn.HintedAt.IsZero() && !solved {
			gameState.AutoPicked = latestTurn.AutoPicked
			gameState.IdleAt = latestTurn.StartedAt.Add(e.idleAfter(latestTurn))
			gameState.IdleWarnAt = latestTurn.StartedAt.Add(e.idleAfter(latestTurn) * 2 / 3)
		}
	}
	return gameState, nil
}

func (e *emojixUsecase) loadWordOptions(ctx context.Context, turn model.GameTurn) ([]model.Word, error) {
	opts := make([]model.Word, 0, optionsPerTurn)
	for _, id := range []string{turn.OptionA, turn.OptionB, turn.OptionC} {
		w, err := e.wordRepo.FindByID(ctx, id)
		if err != nil {
			return nil, err
		}
		opts = append(opts, w)
	}
	return opts, nil
}

func generateRandomID() (string, error) {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}

func (e *emojixUsecase) InitUser(ctx context.Context) (model.User, error) {
	ctx = context.WithoutCancel(ctx)
	id, err := generateRandomID()
	if err != nil {
		return model.User{}, err
	}
	user := model.User{ID: id, Nickname: generateNickname(), Avatar: randomAvatar()}
	err = e.userRepo.CreateOrUpdate(ctx, user.ID, repository.UserCreateOrUpdateParams{Nickname: user.Nickname, Avatar: user.Avatar})
	if err != nil {
		return model.User{}, err
	}
	return user, nil
}

func (e *emojixUsecase) GetUser(ctx context.Context, userID string) (model.User, error) {
	user, err := e.userRepo.FindByID(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return model.User{}, ErrUserNotFound
	}
	return user, err
}

func (e *emojixUsecase) InitGame(ctx context.Context, userID string, listID string, rounds int, pace string) (model.Game, error) {
	ctx = context.WithoutCancel(ctx)
	if err := checkLength(rounds, pace); err != nil {
		return model.Game{}, err
	}
	lists, err := e.wordRepo.GetLists(ctx)
	if err != nil {
		return model.Game{}, err
	}
	if !slices.ContainsFunc(lists, func(l model.WordList) bool { return l.ID == listID }) {
		return model.Game{}, ErrUnknownList
	}
	if err := e.newGameLimiter.allow(userID, e.clock.Now()); err != nil {
		return model.Game{}, err
	}

	uow, err := e.unitOfWorkFactory.New(ctx)
	if err != nil {
		return model.Game{}, err
	}
	defer uow.Rollback()

	return e.createGame(ctx, uow, userID, listID, rounds, pace)
}

func checkLength(rounds int, pace string) error {
	if !slices.Contains(RoundOptions, rounds) {
		return ErrInvalidRounds
	}
	if !slices.ContainsFunc(Paces, func(p Pace) bool { return p.ID == pace }) {
		return ErrInvalidPace
	}
	return nil
}

func (e *emojixUsecase) createGame(ctx context.Context, uow repository.UnitOfWork, userID, listID string, rounds int, pace string) (model.Game, error) {
	gameRepo := uow.GameRepository()

	game, err := gameRepo.Create(ctx, listID, rounds, pace)
	if err != nil {
		return model.Game{}, err
	}

	err = gameRepo.AddPlayer(ctx, game.ID, userID)
	if err != nil {
		return model.Game{}, err
	}

	if err = uow.Commit(); err != nil {
		return model.Game{}, err
	}
	e.seatAbsent(seat{game.ID, userID})
	return game, nil
}

var (
	ErrUnknownList   = errors.New("no such word list")
	ErrNotTeller     = errors.New("only the teller can do that")
	ErrAlreadyPicked = errors.New("word already picked for this turn")
	ErrInvalidOption = errors.New("word is not one of the turn options")
	ErrTellerNoChat  = errors.New("teller cannot chat, only send emoji hints")
	ErrEmptyMessage  = errors.New("message is empty")
	ErrPickTooLate   = errors.New("too late to pick a word for this turn")
	ErrPickFirst     = errors.New("pick a word before sending hints")
)

type WordPickedNotification struct{}

func (n *WordPickedNotification) GetType() string { return "wordpicked" }
func (n *WordPickedNotification) GetData() string { return "" }

type NewTurnNotification struct{}

func (n *NewTurnNotification) GetType() string { return "newturn" }
func (n *NewTurnNotification) GetData() string { return "" }

func (e *emojixUsecase) pickExpired(turn model.GameTurn) bool {
	return e.clock.Now().After(turn.CreatedAt.Add(e.paced(turn.Pace).Pick))
}

func (e *emojixUsecase) PickWord(ctx context.Context, gameID, userID, wordID string) error {
	ctx = context.WithoutCancel(ctx)
	turn, err := e.playerTurn(ctx, gameID, userID)
	if err != nil {
		return err
	}
	if turn.WordID != "" {
		return ErrAlreadyPicked
	}
	if turn.TellerID != userID {
		return ErrNotTeller
	}
	if wordID != turn.OptionA && wordID != turn.OptionB && wordID != turn.OptionC {
		return ErrInvalidOption
	}
	err = e.beginTurn(gameID, turn, func() error { return e.gameRepo.SetTurnWord(ctx, turn.ID, wordID) })
	if errors.Is(err, service.ErrTurnOver) {
		return ErrPickTooLate
	}
	return err
}

type GameMsgNotification struct {
	ID       string
	UserID   string
	Nickname string
	Content  string
	IsSystem bool
	IsClose  bool
	OnlyFor  string `json:"-"`
}

func (gmn *GameMsgNotification) GetType() string { return "msg" }

func (gmn *GameMsgNotification) GetData() string {
	data, _ := json.Marshal(gmn)
	return string(data)
}

func (gmn *GameMsgNotification) ParseData(data string) error {
	return json.Unmarshal([]byte(data), gmn)
}

type GameCorrectGuessNotification struct{}

func (gmn *GameCorrectGuessNotification) GetType() string { return "guessed" }
func (gmn *GameCorrectGuessNotification) GetData() string { return "" }

type GameTurnEndNotification struct{}

func (gmn *GameTurnEndNotification) GetType() string { return "turnended" }
func (gmn *GameTurnEndNotification) GetData() string { return "" }

type GuessResult int

const (
	GuessWrong GuessResult = iota
	GuessCorrect
	GuessClose
	GuessWordy
	GuessAsChat
)

func unstoredLineID(ctx context.Context, turnID, userID, content string) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%q", []string{model.LineID(ctx), turnID, userID, content}))
	return fmt.Sprintf("%x", sum[:16])
}

func (e *emojixUsecase) Guess(ctx context.Context, gameID string, userID string, content string) (GuessResult, error) {
	ctx = context.WithoutCancel(ctx)
	if err := e.actionLimiter.allow(userID, e.clock.Now()); err != nil {
		return GuessWrong, err
	}
	content, err := checkContent(content)
	if err != nil {
		return GuessWrong, err
	}

	currPlayer, err := e.userRepo.FindByID(ctx, userID)
	if err != nil {
		return GuessWrong, err
	}

	turn, err := e.playerTurn(ctx, gameID, userID)
	if err != nil {
		return GuessWrong, err
	}
	if turn.WordID == "" {
		return GuessWrong, ErrTurnNotStarted
	}
	if turn.TellerID == userID {
		return GuessWrong, ErrTellerCannotGuess
	}
	turnID := turn.ID
	word, err := e.wordRepo.FindByID(ctx, turn.WordID)
	if err != nil {
		return GuessWrong, err
	}

	uow, err := e.unitOfWorkFactory.New(ctx)
	if err != nil {
		return GuessWrong, err
	}
	defer uow.Rollback()

	gameRepo := uow.GameRepository()

	if err := e.checkTurnOpen(ctx, gameRepo, gameID, turnID); err != nil {
		return GuessWrong, err
	}

	guessedWord := anyAnswer(word, content, AnswerMatches)
	result := GuessCorrect
	if !guessedWord {
		result = judgeWrongGuess(content, word)
		if anyAnswer(word, content, GivesAway) {
			e.gameNotifier.Pub(gameID, userID, &GameMsgNotification{
				ID: unstoredLineID(ctx, turnID, userID, content), UserID: userID, Nickname: currPlayer.Nickname, Content: content,
				IsClose: result == GuessClose || result == GuessWordy, OnlyFor: turn.TellerID,
			})
			return result, nil
		}
	}

	msg, err := gameRepo.SendMessage(ctx, gameID, turnID, userID, content)
	sentAgain := errors.Is(err, repository.ErrLineStored)
	if sentAgain && !guessedWord {
		return result, nil
	}
	if err != nil && !sentAgain {
		return GuessWrong, err
	}

	if !guessedWord {
		if err = uow.Commit(); err != nil {
			return GuessWrong, err
		}
		e.gameNotifier.Pub(gameID, userID, &GameMsgNotification{ID: msg.ID, UserID: userID, Nickname: currPlayer.Nickname, Content: content})
		return result, nil
	}

	players, err := gameRepo.GetPlayers(ctx, gameID)
	if err != nil {
		return GuessWrong, err
	}

	scores, err := gameRepo.GetScores(ctx, gameID)
	if err != nil {
		return GuessWrong, err
	}

	if solvedTurn(scores, turnID, userID) {
		if sentAgain {
			return result, nil
		}
		return GuessWrong, ErrAlreadyGuessed
	}
	if sentAgain {
		msg, err = gameRepo.SendMessage(model.WithLineID(ctx, ""), gameID, turnID, userID, content)
		if err != nil {
			return GuessWrong, err
		}
	}

	turnLength := e.paced(turn.Pace).Turn
	left := turn.StartedAt.Add(turnLength).Sub(e.clock.Now())
	point := guessPoints(left, turnLength)
	if !anyoneSolved(scores, turnID) {
		point += firstGuessPoints
	}

	err = gameRepo.AddScore(ctx, gameID, userID, msg.ID, turnID, point)
	if err != nil {
		return GuessWrong, err
	}

	err = gameRepo.AddScore(ctx, gameID, turn.TellerID, msg.ID, turnID, tellerPoints)
	if err != nil {
		return GuessWrong, err
	}

	scores = append(scores, model.Score{PlayerID: userID, TurnID: turnID})
	everyoneGuessed := allGuessed(e.filterActivePlayers(players), scores, turn)
	if everyoneGuessed {
		if err := gameRepo.EndTurn(ctx, turnID); err != nil {
			return GuessWrong, err
		}
	}

	err = uow.Commit()
	if err != nil {
		return GuessWrong, err
	}

	if p, err := findPlayer(withDisplayNames(players), userID); err == nil {
		currPlayer.Nickname = p.Nickname
	}
	e.gameNotifier.Pub(gameID, userID, &GameMsgNotification{
		ID: msg.ID, UserID: userID, Nickname: currPlayer.Nickname, Content: GotItMessage(currPlayer.Nickname), IsSystem: true,
	})
	e.gameNotifier.Pub(gameID, userID, &GameCorrectGuessNotification{})

	if everyoneGuessed {
		e.gameLoop.EndGameTurn(gameID, turnID)
	}

	return result, nil
}

const shortGap = 4 * time.Second

func (e *emojixUsecase) gapAfter(ctx context.Context, gameID string) time.Duration {
	turn, err := e.gameRepo.GetLatestTurn(ctx, gameID)
	if err == nil && (turn.WordID == "" || turn.EndReason != "") {
		return min(shortGap, e.timings.Gap)
	}
	if players, err := e.gameRepo.GetPlayers(ctx, gameID); err == nil {
		if over, err := e.noTurnsLeft(ctx, gameID, e.filterActivePlayers(players)); err == nil && over {
			return e.timings.Gap * 4 / 3
		}
	}
	return e.timings.Gap
}

func (e *emojixUsecase) onTurnEnd(ctx context.Context, gameID string) {
	e.gameNotifier.PubAll(gameID, &GameTurnEndNotification{})
	<-e.clock.After(e.gapAfter(ctx, gameID))

	err := e.nextTurn(ctx, gameID)
	if err != nil {
		log.Printf("failed to create new turn, retrying: %v", err)
		<-e.clock.After(time.Second)
		err = e.nextTurn(ctx, gameID)
	}
	if err != nil {
		log.Printf("failed to create new turn after retry, stopping game: %v", err)
		e.startMu.Lock()
		defer e.startMu.Unlock()
		if ctx.Err() == nil {
			e.pauseGameLocked(gameID)
		}
	}
}

func (e *emojixUsecase) nextTurn(ctx context.Context, gameID string) error {
	e.startMu.Lock()
	defer e.startMu.Unlock()
	if ctx.Err() != nil {
		return nil
	}
	players, err := e.gameRepo.GetPlayers(ctx, gameID)
	if err != nil {
		return err
	}
	if len(e.filterActivePlayers(players)) < minPlayersToStart {
		e.pauseGameLocked(gameID)
		return nil
	}
	game, err := e.gameRepo.FindByID(ctx, gameID)
	if err != nil {
		return err
	}
	err = e.newGameTurn(ctx, game)
	if errors.Is(err, errGameOver) {
		return e.finishGameLocked(ctx, gameID)
	}
	if err != nil {
		return err
	}
	e.gameNotifier.PubAll(gameID, &NewTurnNotification{})
	return nil
}

const optionsPerTurn = 3

func (e *emojixUsecase) newGameTurn(ctx context.Context, game model.Game) error {
	options, err := e.wordRepo.GetWordsToOffer(ctx, game.ListID, game.ID)
	if err != nil {
		return err
	}
	if len(options) == 0 {
		return errGameOver
	}
	for len(options) < optionsPerTurn {
		options = append(options, options[len(options)-1])
	}

	players, err := e.gameRepo.GetPlayers(ctx, game.ID)
	if err != nil {
		return err
	}
	active := e.filterActivePlayers(players)
	if len(active) == 0 {
		return errors.New("no active players")
	}
	turns, err := e.gameRepo.CountTurnsByTeller(ctx, game.ID)
	if err != nil {
		return err
	}
	last, err := e.gameRepo.GetLatestTurn(ctx, game.ID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	teller, ok := nextTeller(active, roundsTold(active, turns), game.Rounds, last.TellerID)
	if !ok || tooManyTurns(turns, game.Rounds) {
		return errGameOver
	}

	turn, err := e.gameRepo.AddTurn(ctx, repository.AddTurnParams{
		GameID:   game.ID,
		TellerID: teller.ID,
		OptionA:  options[0].ID,
		OptionB:  options[1].ID,
		OptionC:  options[2].ID,
	})
	if err != nil {
		return err
	}
	e.gameLoop.NextTurn(game.ID, turn.ID)
	return nil
}

func (e *emojixUsecase) Message(ctx context.Context, gameID string, userID string, content string) error {
	ctx = context.WithoutCancel(ctx)
	if err := e.actionLimiter.allow(userID, e.clock.Now()); err != nil {
		return err
	}
	content, err := checkContent(content)
	if err != nil {
		return err
	}

	turn, err := e.playerTurn(ctx, gameID, userID)
	if err != nil {
		return err
	}
	if turn.TellerID == userID && !e.isFinished(ctx, gameID) {
		return ErrTellerNoChat
	}

	currPlayer, err := e.userRepo.FindByID(ctx, userID)
	if err != nil {
		return err
	}

	if turn.WordID != "" && !e.turnOver(turn) {
		word, err := e.wordRepo.FindByID(ctx, turn.WordID)
		if err != nil {
			return err
		}
		if anyAnswer(word, content, GivesAway) {
			scores, err := e.gameRepo.GetScores(ctx, gameID)
			if err != nil {
				return err
			}
			if solvedTurn(scores, turn.ID, userID) {
				return ErrSpoiler
			}
			return nil
		}
	}

	msg, err := e.gameRepo.SendMessage(ctx, gameID, turn.ID, userID, content)
	if errors.Is(err, repository.ErrLineStored) {
		return nil
	}
	if err != nil {
		return err
	}

	e.gameNotifier.Pub(gameID, userID, &GameMsgNotification{ID: msg.ID, UserID: userID, Nickname: currPlayer.Nickname, Content: content})

	return nil
}

func (e *emojixUsecase) buildLeaderboard(currentUserID string, latestTurnID string, tellerID string, scores []model.Score, activePlayers []model.Player) []model.LeaderboardEntry {
	leaderboardEntries := []model.LeaderboardEntry{}
	scoreMap := map[string]int{}
	turnPoints := map[string]int{}
	for _, score := range scores {
		scoreMap[score.PlayerID] += score.Score
		if score.TurnID == latestTurnID {
			turnPoints[score.PlayerID] += score.Score
		}
	}

	for _, player := range byJoinOrder(activePlayers) {
		isTeller := player.ID == tellerID
		leaderboardEntries = append(leaderboardEntries, model.LeaderboardEntry{
			PlayerID:    player.ID,
			Nickname:    player.Nickname,
			Avatar:      player.Avatar,
			Me:          player.ID == currentUserID,
			GuessedWord: isTeller || solvedTurn(scores, latestTurnID, player.ID),
			IsTeller:    isTeller,
			Score:       scoreMap[player.ID],
			TurnPoints:  turnPoints[player.ID],
		})
	}

	slices.SortStableFunc(leaderboardEntries, func(a, b model.LeaderboardEntry) int {
		return cmp.Compare(b.Score, a.Score)
	})
	return leaderboardEntries
}

func wordShape(word string) (letters, words int) {
	return strings.Count(maskWord(word), "*"), len(strings.Fields(word))
}

func (e *emojixUsecase) filterActivePlayers(players []model.Player) []model.Player {
	return slices.DeleteFunc(slices.Clone(players), func(p model.Player) bool { return p.State == model.InactivePlayerState })
}

func (e *emojixUsecase) isPlayerInGame(userID string, players []model.Player) error {
	_, err := findPlayer(players, userID)
	return err
}

func (e *emojixUsecase) Leaderboard(ctx context.Context, gameID, currentUserID string) ([]model.LeaderboardEntry, error) {
	players, err := e.gameRepo.GetPlayers(ctx, gameID)
	if err != nil {
		return nil, err
	}
	activePlayers := e.filterActivePlayers(withDisplayNames(players))
	if err := e.isPlayerInGame(currentUserID, activePlayers); err != nil {
		return nil, err
	}

	scores, err := e.gameRepo.GetScores(ctx, gameID)
	if err != nil {
		return nil, err
	}
	latestTurn, err := e.gameRepo.GetLatestTurn(ctx, gameID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	return e.buildLeaderboard(currentUserID, latestTurn.ID, latestTurn.TellerID, scores, activePlayers), nil
}

func (e *emojixUsecase) GameWord(ctx context.Context, gameID, currentUserID string) (string, error) {
	latestTurn, err := e.playerTurn(ctx, gameID, currentUserID)
	if err != nil {
		return "", err
	}
	if latestTurn.WordID == "" {
		return "", nil
	}

	word, err := e.wordRepo.FindByID(ctx, latestTurn.WordID)
	if err != nil {
		return "", err
	}

	scores, err := e.gameRepo.GetScores(ctx, gameID)
	if err != nil {
		return "", err
	}
	return e.wordShownTo(currentUserID, latestTurn, word.Word, scores), nil
}
