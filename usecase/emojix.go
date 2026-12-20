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

// ErrUserNotFound is returned when a user id is not present in the store
// (e.g. stale cookie after a DB reset).
var ErrUserNotFound = errors.New("user not found")

// ErrUserNotInGame is returned when the caller is not an active player in the game.
var ErrUserNotInGame = errors.New("user not in the game")

type EmojixUsecase interface {
	ProfileUsecase
	InitUser(ctx context.Context) (model.User, error)
	GetUser(ctx context.Context, userID string) (model.User, error)
	// TurnLength is how long guessing takes at a pace.
	TurnLength(pace string) time.Duration
	ListWordLists(ctx context.Context) ([]model.WordList, error)
	InitGame(ctx context.Context, userID string, listID string, rounds int, pace string) (model.Game, error)
	// InitGameWithWords creates a game with the words in text, see parseOwnWords.
	InitGameWithWords(ctx context.Context, userID, text string, rounds int, pace string) (model.Game, error)
	JoinGame(ctx context.Context, gameID string, userID string) error
	StartGame(ctx context.Context, gameID, userID string) error
	SkipTurn(ctx context.Context, gameID, userID, turnID string) error
	PlayAgain(ctx context.Context, gameID, userID string) (nextGameID string, err error)
	PickWord(ctx context.Context, gameID string, userID string, wordID string) error
	Guess(ctx context.Context, gameID string, userID string, word string) (GuessResult, error)
	Message(ctx context.Context, gameID string, userID string, word string) error
	// AddHint, UndoHint and ClearHint edit the teller's board for the running turn.
	AddHint(ctx context.Context, gameID, userID, emoji string) error
	UndoHint(ctx context.Context, gameID, userID string) error
	ClearHint(ctx context.Context, gameID, userID string) error
	// React sends one of Reactions to the story of a turn.
	React(ctx context.Context, gameID, userID, turnID, emoji string) error
	GameState(ctx context.Context, gameID string, userID string) (model.GameState, error)
	GameUpdates(ctx context.Context, gameID string, userID string, handler GameUpdateHandler) error
	CheckPlayer(ctx context.Context, gameID, userID string) error
	Leaderboard(ctx context.Context, gameID, userID string) ([]model.LeaderboardEntry, error)
	GameWord(ctx context.Context, gameID, userID string) (string, error)
}

// Timings are the durations that pace a game. They are configurable so e2e
// tests can play whole games in seconds. Turn and Pick are those at the normal
// pace, see Paces.
type Timings struct {
	Turn time.Duration // guessing time after the teller picks
	Pick time.Duration // after it a word is picked for the teller
	Gap  time.Duration // pause between turns; see gapAfter
	// Rejoin is how long a seated player may stay disconnected before losing
	// the seat. Zero means the default.
	Rejoin time.Duration
}

var DefaultTimings = Timings{
	Turn: 80 * time.Second,
	Pick: 20 * time.Second,
	Gap:  6 * time.Second, // for the next teller to read the recap; the others keep it longer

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
		limiter:           rateLimiter{burst: limitBurst, interval: limitInterval},
		gameLimiter:       rateLimiter{burst: gameBurst, interval: gameInterval},
		reactionLimiter:   rateLimiter{burst: reactionBurst, interval: reactionInterval},
	}
	for _, opt := range opts {
		opt(uc)
	}

	gameLoop.SetOnTurnEndHandler(func(ctx context.Context, gameID string) {
		uc.onTurnEnd(ctx, gameID)
	})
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
	startMu           sync.Mutex // held while deciding whether a game starts, goes on or pauses
	seats             seatWatcher
	limiter           rateLimiter
	gameLimiter       rateLimiter
	reactionLimiter   rateLimiter
}

func (e *emojixUsecase) GameUpdates(ctx context.Context, gameID string, userID string, handler GameUpdateHandler) error {
	gameSubCh, cleanup := e.gameNotifier.Sub(gameID, userID)
	defer cleanup()
	e.streamOpened(seat{gameID, userID})
	defer e.streamClosed(seat{gameID, userID})

	// Events published from here on are queued, so a state check now can't miss any.
	// Letters due during the check still get their event.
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

// GotItMessage is the public system line shown for a correct guess so the raw
// word is never leaked to unsolved players (or anyone via chat history).
func GotItMessage(nickname string) string {
	return nickname + " got it!"
}

const minPlayersToStart = 2 // host alone waits for a second player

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

	// Before any early return: chat stays visible while there is no word yet.
	gameState.Messages = chatLines(messages, scores, players, currentUserID)

	latestTurn, err := e.gameRepo.GetLatestTurn(ctx, gameID)
	paused := err == nil && len(activePlayers) < minPlayersToStart && !e.gameLoop.Running(gameID)
	if err != nil || paused {
		if paused || errors.Is(err, sql.ErrNoRows) {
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
		return gameState, err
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

	leaderboard := e.buildLeaderboard(currentUserID, latestTurn.ID, latestTurn.TellerID, scores, activePlayers)
	gameState.Leaderboard = leaderboard

	turns, err := e.gameRepo.CountTurnsByTeller(ctx, gameID)
	if err != nil {
		return gameState, err
	}
	told := roundsTold(players, turns)
	next, more := nextTeller(activePlayers, told, game.Rounds, latestTurn.TellerID)
	gameState.LastTurn = !more
	// announceNext goes with TurnEnded.
	announceNext := func() error {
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
		// Pick countdown starts when the turn row is created.
		gameState.TurnStartedAt = latestTurn.CreatedAt
		gameState.TurnDuration = e.paced(latestTurn.Pace).Pick
		if e.pickExpired(latestTurn) || !latestTurn.EndedAt.IsZero() {
			// The turn is being skipped, or begins by itself any moment: no options.
			gameState.TurnEnded = true
			return gameState, announceNext()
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

	// check if turn ended and decide to mask word or not
	var currPlayerEntry model.LeaderboardEntry
	allGuessed := true
	for _, entry := range leaderboard {
		if entry.Me {
			currPlayerEntry = entry
		}

		// Teller already knows the word; they don't need to guess.
		if entry.PlayerID == latestTurn.TellerID {
			continue
		}
		if !entry.GuessedWord {
			allGuessed = false
		}
	}
	// Solo teller (no guessers): turn is not "all guessed".
	if e.countGuessers(activePlayers, latestTurn.TellerID) == 0 {
		allGuessed = false
	}

	gameWord := word.Word
	turnOver := e.turnOver(latestTurn)
	// Teller always sees the real word; others after guessing or once the turn is over.
	if !gameState.IsTeller && !currPlayerEntry.GuessedWord && !turnOver {
		gameWord = e.guessersWord(latestTurn, gameWord)
	}

	gameState.TurnEnded = allGuessed || turnOver
	if gameState.IsTeller && !gameState.TurnEnded {
		// While telling, older lines would pass for guesses of this word.
		messages = slices.DeleteFunc(messages, func(m model.Message) bool { return m.CreatedAt.Before(latestTurn.StartedAt) })
		gameState.Messages = chatLines(messages, scores, players, currentUserID)
		// As in CutTurn.
		solved := slices.ContainsFunc(scores, func(s model.Score) bool { return s.TurnID == latestTurn.ID })
		gameState.CanSkip = latestTurn.EmojiHint == "" && !solved
		if latestTurn.HintedAt.IsZero() && !solved {
			gameState.AutoPicked = latestTurn.AutoPicked
			gameState.IdleAt = latestTurn.StartedAt.Add(e.idleAfter(latestTurn))
			gameState.IdleWarnAt = latestTurn.StartedAt.Add(e.idleAfter(latestTurn) * 2 / 3)
		}
	}
	gameState.Word = gameWord
	if gameState.TurnEnded {
		gameState.Recap = turnRecap(latestTurn, word.Word, scores, players, currentUserID)
		return gameState, announceNext()
	}

	return gameState, nil

}

func (e *emojixUsecase) loadWordOptions(ctx context.Context, turn model.GameTurn) ([]model.Word, error) {
	ids := []string{turn.OptionA, turn.OptionB, turn.OptionC}
	opts := make([]model.Word, 0, 3)
	for _, id := range ids {
		if id == "" {
			continue
		}
		w, err := e.wordRepo.FindByID(ctx, id)
		if err != nil {
			return nil, err
		}
		opts = append(opts, w)
	}
	return opts, nil
}

func (e *emojixUsecase) countGuessers(players []model.Player, tellerID string) int {
	n := 0
	for _, p := range players {
		if p.ID != tellerID {
			n++
		}
	}
	return n
}

// generateRandomID generates a secure random session ID
func generateRandomID() (string, error) {
	// Create a byte slice of size 16 (128 bits)
	bytes := make([]byte, 16)

	// Fill the byte slice with random values
	_, err := rand.Read(bytes)
	if err != nil {
		return "", err
	}

	// Encode the bytes to a hexadecimal string
	return hex.EncodeToString(bytes), nil
}

func (e *emojixUsecase) InitUser(ctx context.Context) (model.User, error) {
	ctx = context.WithoutCancel(ctx) // see "Disconnects" in access.go
	userID, err := generateRandomID()
	if err != nil {
		return model.User{}, err
	}

	nickname, avatar := generateNickname(), randomAvatar()

	err = e.userRepo.CreateOrUpdate(ctx, userID, repository.UserCreateOrUpdateParams{Nickname: nickname, Avatar: avatar})

	if err != nil {
		return model.User{}, err
	}

	return model.User{ID: userID, Nickname: nickname, Avatar: avatar}, nil
}

func (e *emojixUsecase) GetUser(ctx context.Context, userID string) (model.User, error) {
	user, err := e.userRepo.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.User{}, ErrUserNotFound
		}
		return model.User{}, err
	}
	return user, nil
}

func (e *emojixUsecase) InitGame(ctx context.Context, userID string, listID string, rounds int, pace string) (model.Game, error) {
	ctx = context.WithoutCancel(ctx) // see "Disconnects" in access.go
	if !slices.Contains(RoundOptions, rounds) {
		return model.Game{}, ErrInvalidRounds
	}
	if !validPace(pace) {
		return model.Game{}, ErrInvalidPace
	}
	lists, err := e.wordRepo.GetLists(ctx)
	if err != nil {
		return model.Game{}, err
	}
	// Also keeps the words someone typed for their own game out of others.
	if !slices.ContainsFunc(lists, func(l model.WordList) bool { return l.ID == listID }) {
		return model.Game{}, ErrUnknownList
	}
	if err := e.gameLimiter.allow(userID, e.clock.Now()); err != nil {
		return model.Game{}, err
	}

	uow, err := e.unitOfWorkFactory.New(ctx)
	if err != nil {
		return model.Game{}, err
	}
	defer uow.Rollback()

	return e.createGame(ctx, uow, userID, listID, rounds, pace)
}

// createGame seats the host and commits uow.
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

// pickExpired reports whether the teller ran out of time to pick a word.
func (e *emojixUsecase) pickExpired(turn model.GameTurn) bool {
	return e.clock.Now().After(turn.CreatedAt.Add(e.paced(turn.Pace).Pick))
}

func (e *emojixUsecase) PickWord(ctx context.Context, gameID, userID, wordID string) error {
	ctx = context.WithoutCancel(ctx) // see "Disconnects" in access.go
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
	IsClose  bool   `json:",omitempty"` // a guess that was nearly right
	OnlyFor  string `json:"-"`          // the one player who gets the line, empty for all
}

func (gmn *GameMsgNotification) GetType() string {
	return "msg"
}

// GetData is for the server only: it carries the sender's ID, which is their
// login, so it must be rendered (see ParseData) and never sent to clients as is.
func (gmn *GameMsgNotification) GetData() string {
	data, _ := json.Marshal(gmn) // plain strings and bools cannot fail
	return string(data)
}

func (gmn *GameMsgNotification) ParseData(data string) error {
	return json.Unmarshal([]byte(data), gmn)
}

type GameCorrectGuessNotification struct{}

func (gmn *GameCorrectGuessNotification) GetType() string { return "guessed" }
func (gmn *GameCorrectGuessNotification) GetData() string { return "" }

type GameTurnEndNotification struct {
}

func (gmn *GameTurnEndNotification) GetType() string {
	return "turnended"
}

func (gmn *GameTurnEndNotification) GetData() string {
	return ""
}

// GuessResult is what the player who guessed gets to know.
type GuessResult int

const (
	GuessWrong GuessResult = iota
	GuessCorrect
	// GuessClose is a near miss. The other guessers don't see it.
	GuessClose
	// GuessWordy is the answer itself with a few words around it ("is it Heat?").
	// Like a near miss, only its author and the teller know.
	GuessWordy
	// GuessAsChat is a line with too many words for a guess, posted as chat. If it
	// mentions the answer the other guessers don't get it, and as that would
	// confirm the answer, the result does not tell.
	GuessAsChat
)

// unstoredLineID is the id of a line only the teller gets. It is the same when
// the line is sent again, but no other line's id, which would hide it on the page.
func unstoredLineID(ctx context.Context, turnID, userID, content string) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%q", []string{model.LineID(ctx), turnID, userID, content}))
	return hex.EncodeToString(sum[:16])
}

func (e *emojixUsecase) Guess(ctx context.Context, gameID string, userID string, content string) (GuessResult, error) {
	ctx = context.WithoutCancel(ctx) // see "Disconnects" in access.go
	if err := e.limiter.allow(userID, e.clock.Now()); err != nil {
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
	// Teller already knows the word; ignore their guesses.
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
	result := GuessWrong
	if !guessedWord {
		// Wrong guesses are shown to everyone, except what would give the answer
		// away. That is not stored either: every player can load the chat.
		result = judgeWrongGuess(content, word)
		if anyAnswer(word, content, GivesAway) {
			e.gameNotifier.Pub(gameID, userID, &GameMsgNotification{
				ID: unstoredLineID(ctx, turnID, userID, content), UserID: userID, Nickname: currPlayer.Nickname, Content: content, IsClose: result == GuessClose || result == GuessWordy, OnlyFor: turn.TellerID,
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
		// Only publish after a successful commit so a failed commit does not
		// broadcast a chat message that was never persisted.
		if err = uow.Commit(); err != nil {
			return GuessWrong, err
		}
		e.gameNotifier.Pub(gameID, userID, &GameMsgNotification{ID: msg.ID, UserID: userID, Nickname: currPlayer.Nickname, Content: content})
		return result, nil
	}

	// check if the turn is ended
	players, err := gameRepo.GetPlayers(ctx, gameID)
	if err != nil {
		return GuessWrong, err
	}

	scores, err := gameRepo.GetScores(ctx, gameID)
	if err != nil {
		return GuessWrong, err
	}

	// Duplicate correct guess (double click): nothing is stored or announced
	// again, the SendMessage above is rolled back.
	if solvedTurn(scores, turnID, userID) {
		if sentAgain {
			return GuessCorrect, nil // the first answer got lost
		}
		return GuessWrong, ErrAlreadyGuessed
	}
	if sentAgain {
		// It was a chat line before the word was picked. Now it is the answer.
		msg, err = gameRepo.SendMessage(model.WithLineID(ctx, ""), gameID, turnID, userID, content)
		if err != nil {
			return GuessWrong, err
		}
	}

	// Count active non-teller players who already guessed this turn. Teller
	// bonus rows must not count — they are not guesses.
	// Neither must players who left: they'd end the turn for those still guessing.
	// Current user is about to be scored, so total after this AddScore is len+1.
	activePlayers := e.filterActivePlayers(players)
	totalGuessers := 1
	for _, p := range activePlayers {
		if p.ID != turn.TellerID && solvedTurn(scores, turnID, p.ID) {
			totalGuessers++
		}
	}

	turnLength := e.paced(turn.Pace).Turn
	left := turn.StartedAt.Add(turnLength).Sub(e.clock.Now())
	point := guessPoints(left, turnLength)
	if !slices.ContainsFunc(scores, func(s model.Score) bool { return s.TurnID == turnID }) {
		point += firstGuessPoints
	}

	err = gameRepo.AddScore(ctx, gameID, userID, msg.ID, turnID, point)
	if err != nil {
		return GuessWrong, err
	}

	// Teller scores per correct guess (more solvers → more teller points over the turn).
	if turn.TellerID != "" {
		err = gameRepo.AddScore(ctx, gameID, turn.TellerID, msg.ID, turnID, tellerPoints)
		if err != nil {
			return GuessWrong, err
		}
	}

	everyoneGuessed := totalGuessers == e.countGuessers(activePlayers, turn.TellerID)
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
	systemLine := GotItMessage(currPlayer.Nickname)
	e.gameNotifier.Pub(gameID, userID, &GameMsgNotification{
		ID: msg.ID, UserID: userID, Nickname: currPlayer.Nickname, Content: systemLine, IsSystem: true,
	})
	e.gameNotifier.Pub(gameID, userID, &GameCorrectGuessNotification{})

	if everyoneGuessed {
		e.gameLoop.EndGameTurn(gameID, turnID)
	}

	return GuessCorrect, nil
}

// shortGap is the pause when there is no more to read than why the turn ended.
const shortGap = 4 * time.Second

// gapAfter is the pause after the turn that just ended.
func (e *emojixUsecase) gapAfter(ctx context.Context, gameID string) time.Duration {
	turn, err := e.gameRepo.GetLatestTurn(ctx, gameID)
	if err == nil && (turn.WordID == "" || turn.EndReason != "") {
		return min(shortGap, e.timings.Gap)
	}
	// Nobody picks a word after the last turn, so the recap gets more time here.
	if players, err := e.gameRepo.GetPlayers(ctx, gameID); err == nil {
		if over, err := e.noTurnsLeft(ctx, gameID, e.filterActivePlayers(players)); err == nil && over {
			return e.timings.Gap * 4 / 3
		}
	}
	return e.timings.Gap
}

// onTurnEnd runs in the game's loop; ctx is done once that loop is stopped.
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
			// Pages reload on this and reconnect, which tries to resume the game.
			e.pauseGame(gameID)
		}
	}
}

// nextTurn seats the next teller. It finishes the game if no turn is left, or
// pauses it if too few players are.
func (e *emojixUsecase) nextTurn(ctx context.Context, gameID string) error {
	e.startMu.Lock()
	defer e.startMu.Unlock()
	if ctx.Err() != nil {
		return nil // stopped meanwhile; a newer loop may be running already
	}
	players, err := e.gameRepo.GetPlayers(ctx, gameID)
	if err != nil {
		return err
	}
	if len(e.filterActivePlayers(players)) < minPlayersToStart {
		e.pauseGame(gameID)
		return nil
	}
	game, err := e.gameRepo.FindByID(ctx, gameID)
	if err != nil {
		return err
	}
	err = e.newGameTurn(ctx, e.gameRepo, game)
	if errors.Is(err, errGameOver) {
		return e.finishGame(ctx, gameID)
	}
	if err != nil {
		return err
	}
	e.gameNotifier.PubAll(gameID, &NewTurnNotification{})
	return nil
}

// newGameTurn seats the next teller. It returns errGameOver when there is no
// turn left to play.
func (e *emojixUsecase) newGameTurn(ctx context.Context, gr repository.GameRepository, game model.Game) error {
	// Words come around again once all were played: everyone gets to tell as
	// often as the others, however short the list is.
	options, err := e.wordRepo.GetWordsToOffer(ctx, game.ListID, game.ID)
	if err != nil {
		return err
	}
	if len(options) == 0 {
		return errGameOver
	}
	// Pad to 3 slots by repeating the last option when the list is that short.
	for len(options) < 3 {
		options = append(options, options[len(options)-1])
	}

	players, err := gr.GetPlayers(ctx, game.ID)
	if err != nil {
		return err
	}
	active := e.filterActivePlayers(players)
	if len(active) == 0 {
		return errors.New("no active players")
	}
	turns, err := gr.CountTurnsByTeller(ctx, game.ID)
	if err != nil {
		return err
	}
	last, err := gr.GetLatestTurn(ctx, game.ID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	teller, ok := nextTeller(active, roundsTold(active, turns), game.Rounds, last.TellerID)
	if !ok || tooManyTurns(turns, game.Rounds) {
		return errGameOver
	}

	turn, err := gr.AddTurn(ctx, repository.AddTurnParams{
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
	ctx = context.WithoutCancel(ctx) // see "Disconnects" in access.go
	if err := e.limiter.allow(userID, e.clock.Now()); err != nil {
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
	// The teller speaks through the hint board only, until the game is over.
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
			// Keep it back without telling: a refusal would confirm the answer
			// to someone still guessing.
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
	isGuessedWord := func(playerID string) bool {
		if playerID == tellerID {
			return true // teller counts as "done" for display
		}
		for _, score := range scores {
			if score.PlayerID == playerID && score.TurnID == latestTurnID {
				return true
			}
		}
		return false
	}

	scoreMap := map[string]int{}
	turnPoints := map[string]int{}
	for _, score := range scores {
		scoreMap[score.PlayerID] += score.Score
		if score.TurnID == latestTurnID {
			turnPoints[score.PlayerID] += score.Score
		}
	}

	for _, player := range byJoinOrder(activePlayers) {
		entry := model.LeaderboardEntry{
			PlayerID:    player.ID,
			Nickname:    player.Nickname,
			Avatar:      player.Avatar,
			Me:          player.ID == currentUserID,
			GuessedWord: isGuessedWord(player.ID),
			IsTeller:    player.ID == tellerID,
			Score:       scoreMap[player.ID],
			TurnPoints:  turnPoints[player.ID],
		}

		leaderboardEntries = append(leaderboardEntries, entry)
	}

	slices.SortStableFunc(leaderboardEntries, func(a, b model.LeaderboardEntry) int {
		return cmp.Compare(b.Score, a.Score)
	})
	return leaderboardEntries

}

// wordShape returns letter count (the blanks of the mask) and whitespace-separated
// word count for the secret phrase shown under the mask blanks.
func wordShape(word string) (letters, words int) {
	return strings.Count(maskWord(word), "*"), len(strings.Fields(word))
}

func (e *emojixUsecase) filterActivePlayers(players []model.Player) []model.Player {
	activePlayers := []model.Player{}
	for _, p := range players {
		if p.State == model.InactivePlayerState {
			continue
		}

		activePlayers = append(activePlayers, p)
	}

	return activePlayers
}

func (e *emojixUsecase) isPlayerInGame(currentUserID string, activePlayers []model.Player) error {
	if len(activePlayers) == 0 {
		return ErrUserNotInGame
	}
	hasPlayer := slices.ContainsFunc(activePlayers, func(p model.Player) bool {
		return p.ID == currentUserID
	})
	if !hasPlayer {
		return ErrUserNotInGame
	}

	return nil
}

func (e *emojixUsecase) Leaderboard(ctx context.Context, gameID, currentUserID string) ([]model.LeaderboardEntry, error) {
	leaderboardEntries := []model.LeaderboardEntry{}
	players, err := e.gameRepo.GetPlayers(ctx, gameID)
	if err != nil {
		return leaderboardEntries, err
	}
	players = withDisplayNames(players)

	activePlayers := e.filterActivePlayers(players)
	err = e.isPlayerInGame(currentUserID, activePlayers)
	if err != nil {
		return leaderboardEntries, err
	}

	scores, err := e.gameRepo.GetScores(ctx, gameID)
	if err != nil {
		return leaderboardEntries, err
	}

	latestTurn, err := e.gameRepo.GetLatestTurn(ctx, gameID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return e.buildLeaderboard(currentUserID, "", "", scores, activePlayers), nil
		}
		return leaderboardEntries, err
	}

	leaderboardEntries = e.buildLeaderboard(currentUserID, latestTurn.ID, latestTurn.TellerID, scores, activePlayers)

	return leaderboardEntries, nil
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

	if latestTurn.TellerID == currentUserID {
		return word.Word, nil
	}

	scores, err := e.gameRepo.GetScores(ctx, gameID)
	if err != nil {
		return "", err
	}

	guessedWord := false
	for _, score := range scores {
		if score.PlayerID == currentUserID && score.TurnID == latestTurn.ID {
			guessedWord = true
			break
		}
	}

	gameWord := word.Word

	if !guessedWord {
		gameWord = e.guessersWord(latestTurn, gameWord)
	}

	return gameWord, nil
}
