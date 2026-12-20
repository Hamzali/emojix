package emojix

import (
	"context"
	"emojix/model"
	"emojix/usecase"
	"io"
	"sync"
	"time"
)

// MockEmojixUsecase is a per-method func-field mock of usecase.EmojixUsecase.
//
// Every method has a func field that defaults to a defensive no-op (or
// zero-returning) implementation so that a server test only has to set the
// methods it cares about. Each method also records how often it was called
// and (where useful) the args of the last call.
//
// It is intentionally not part of a reusable mock package: it is only used by
// server tests in this package.
type MockEmojixUsecase struct {
	mu sync.Mutex

	InitUserFn      func(ctx context.Context) (model.User, error)
	InitUserCalls   int
	InitUserLastCtx context.Context

	GetUserFn         func(ctx context.Context, userID string) (model.User, error)
	GetUserCalls      int
	GetUserLastUserID string

	InitGameFn         func(ctx context.Context, userID string, listID string, rounds int, pace string) (model.Game, error)
	InitGameCalls      int
	InitGameLastUserID string
	InitGameLastListID string
	InitGameLastRounds int

	InitGameWithWordsFn func(ctx context.Context, userID, text string, rounds int, pace string) (model.Game, error)

	PlayAgainFn func(ctx context.Context, gameID, userID string) (string, error)

	ListWordListsFn    func(ctx context.Context) ([]model.WordList, error)
	ListWordListsCalls int

	PickWordFn         func(ctx context.Context, gameID, userID, wordID string) error
	PickWordCalls      int
	PickWordLastGameID string
	PickWordLastUserID string
	PickWordLastWordID string

	JoinGameFn         func(ctx context.Context, gameID string, userID string) error
	JoinGameCalls      int
	JoinGameLastGameID string
	JoinGameLastUserID string

	GuessFn         func(ctx context.Context, gameID string, userID string, word string) (usecase.GuessResult, error)
	GuessCalls      int
	GuessLastGameID string
	GuessLastUserID string
	GuessLastWord   string

	MessageFn         func(ctx context.Context, gameID string, userID string, word string) error
	MessageCalls      int
	MessageLastGameID string
	MessageLastUserID string
	MessageLastWord   string

	SkipTurnFn  func(ctx context.Context, gameID, userID, turnID string) error
	StartGameFn func(ctx context.Context, gameID, userID string) error

	AddHintFn   func(ctx context.Context, gameID, userID, emoji string) error
	UndoHintFn  func(ctx context.Context, gameID, userID string) error
	ClearHintFn func(ctx context.Context, gameID, userID string) error

	GameStateFn         func(ctx context.Context, gameID string, userID string) (model.GameState, error)
	GameStateCalls      int
	GameStateLastGameID string
	GameStateLastUserID string

	GameUpdatesFn         func(ctx context.Context, gameID string, userID string, handler usecase.GameUpdateHandler) error
	GameUpdatesCalls      int
	GameUpdatesLastGameID string
	GameUpdatesLastUserID string

	CheckPlayerFn func(ctx context.Context, gameID, userID string) error

	LeaderboardFn         func(ctx context.Context, gameID, userID string) ([]model.LeaderboardEntry, error)
	LeaderboardCalls      int
	LeaderboardLastGameID string
	LeaderboardLastUserID string

	GameWordFn         func(ctx context.Context, gameID, userID string) (string, error)
	GameWordCalls      int
	GameWordLastGameID string
	GameWordLastUserID string

	UpdateProfileFn func(ctx context.Context, userID, nickname, avatar string) error
	GamePlayerFn    func(ctx context.Context, gameID, userID string) (model.Player, error)
}

func newMockUsecase() *MockEmojixUsecase {
	m := &MockEmojixUsecase{}
	// defensive no-op / zero defaults
	m.InitUserFn = func(ctx context.Context) (model.User, error) {
		return model.User{}, nil
	}
	m.GetUserFn = func(ctx context.Context, userID string) (model.User, error) {
		// Default: session user exists so existing handler tests keep working.
		return model.User{ID: userID, Nickname: "sillyCat"}, nil
	}
	m.InitGameFn = func(ctx context.Context, userID string, listID string, rounds int, pace string) (model.Game, error) {
		return model.Game{}, nil
	}
	m.ListWordListsFn = func(ctx context.Context) ([]model.WordList, error) {
		return nil, nil
	}
	m.PickWordFn = func(ctx context.Context, gameID, userID, wordID string) error {
		return nil
	}
	m.JoinGameFn = func(ctx context.Context, gameID, userID string) error {
		return nil
	}
	m.GuessFn = func(ctx context.Context, gameID, userID, word string) (usecase.GuessResult, error) {
		return usecase.GuessCorrect, nil
	}
	m.MessageFn = func(ctx context.Context, gameID, userID, word string) error {
		return nil
	}
	m.StartGameFn = func(context.Context, string, string) error { return nil }
	m.SkipTurnFn = func(context.Context, string, string, string) error { return nil }
	m.AddHintFn = func(ctx context.Context, gameID, userID, emoji string) error {
		return nil
	}
	m.UndoHintFn = func(ctx context.Context, gameID, userID string) error {
		return nil
	}
	m.ClearHintFn = func(ctx context.Context, gameID, userID string) error {
		return nil
	}
	m.GameStateFn = func(ctx context.Context, gameID, userID string) (model.GameState, error) {
		return model.GameState{}, nil
	}
	m.GameUpdatesFn = func(ctx context.Context, gameID, userID string, handler usecase.GameUpdateHandler) error {
		return nil
	}
	m.LeaderboardFn = func(ctx context.Context, gameID, userID string) ([]model.LeaderboardEntry, error) {
		return nil, nil
	}
	m.GameWordFn = func(ctx context.Context, gameID, userID string) (string, error) {
		return "", nil
	}
	m.UpdateProfileFn = func(context.Context, string, string, string) error { return nil }
	// Default: not seated, so handlers fall back to the name they have.
	m.GamePlayerFn = func(context.Context, string, string) (model.Player, error) {
		return model.Player{}, usecase.ErrUserNotInGame
	}
	return m
}

func (m *MockEmojixUsecase) React(ctx context.Context, gameID, userID, turnID, emoji string) error {
	return nil
}

func (m *MockEmojixUsecase) SkipTurn(ctx context.Context, gameID, userID, turnID string) error {
	return m.SkipTurnFn(ctx, gameID, userID, turnID)
}

func (m *MockEmojixUsecase) TurnLength(string) time.Duration { return 80 * time.Second }

func (m *MockEmojixUsecase) StartGame(ctx context.Context, gameID, userID string) error {
	return m.StartGameFn(ctx, gameID, userID)
}

func (m *MockEmojixUsecase) UpdateProfile(ctx context.Context, userID, nickname, avatar string) error {
	return m.UpdateProfileFn(ctx, userID, nickname, avatar)
}

func (m *MockEmojixUsecase) GamePlayer(ctx context.Context, gameID, userID string) (model.Player, error) {
	return m.GamePlayerFn(ctx, gameID, userID)
}

func (m *MockEmojixUsecase) InitUser(ctx context.Context) (model.User, error) {
	m.mu.Lock()
	m.InitUserCalls++
	m.InitUserLastCtx = ctx
	m.mu.Unlock()
	return m.InitUserFn(ctx)
}

func (m *MockEmojixUsecase) GetUser(ctx context.Context, userID string) (model.User, error) {
	m.mu.Lock()
	m.GetUserCalls++
	m.GetUserLastUserID = userID
	m.mu.Unlock()
	return m.GetUserFn(ctx, userID)
}

func (m *MockEmojixUsecase) InitGame(ctx context.Context, userID string, listID string, rounds int, pace string) (model.Game, error) {
	m.mu.Lock()
	m.InitGameCalls++
	m.InitGameLastUserID = userID
	m.InitGameLastListID = listID
	m.InitGameLastRounds = rounds
	m.mu.Unlock()
	return m.InitGameFn(ctx, userID, listID, rounds, pace)
}

func (m *MockEmojixUsecase) InitGameWithWords(ctx context.Context, userID, text string, rounds int, pace string) (model.Game, error) {
	return m.InitGameWithWordsFn(ctx, userID, text, rounds, pace)
}

func (m *MockEmojixUsecase) PlayAgain(ctx context.Context, gameID, userID string) (string, error) {
	return m.PlayAgainFn(ctx, gameID, userID)
}

func (m *MockEmojixUsecase) ListWordLists(ctx context.Context) ([]model.WordList, error) {
	m.mu.Lock()
	m.ListWordListsCalls++
	m.mu.Unlock()
	return m.ListWordListsFn(ctx)
}

func (m *MockEmojixUsecase) PickWord(ctx context.Context, gameID, userID, wordID string) error {
	m.mu.Lock()
	m.PickWordCalls++
	m.PickWordLastGameID = gameID
	m.PickWordLastUserID = userID
	m.PickWordLastWordID = wordID
	m.mu.Unlock()
	return m.PickWordFn(ctx, gameID, userID, wordID)
}

func (m *MockEmojixUsecase) JoinGame(ctx context.Context, gameID string, userID string) error {
	m.mu.Lock()
	m.JoinGameCalls++
	m.JoinGameLastGameID = gameID
	m.JoinGameLastUserID = userID
	m.mu.Unlock()
	return m.JoinGameFn(ctx, gameID, userID)
}

func (m *MockEmojixUsecase) Guess(ctx context.Context, gameID string, userID string, word string) (usecase.GuessResult, error) {
	m.mu.Lock()
	m.GuessCalls++
	m.GuessLastGameID = gameID
	m.GuessLastUserID = userID
	m.GuessLastWord = word
	m.mu.Unlock()
	return m.GuessFn(ctx, gameID, userID, word)
}

func (m *MockEmojixUsecase) Message(ctx context.Context, gameID string, userID string, word string) error {
	m.mu.Lock()
	m.MessageCalls++
	m.MessageLastGameID = gameID
	m.MessageLastUserID = userID
	m.MessageLastWord = word
	m.mu.Unlock()
	return m.MessageFn(ctx, gameID, userID, word)
}

func (m *MockEmojixUsecase) AddHint(ctx context.Context, gameID, userID, emoji string) error {
	return m.AddHintFn(ctx, gameID, userID, emoji)
}

func (m *MockEmojixUsecase) UndoHint(ctx context.Context, gameID, userID string) error {
	return m.UndoHintFn(ctx, gameID, userID)
}

func (m *MockEmojixUsecase) ClearHint(ctx context.Context, gameID, userID string) error {
	return m.ClearHintFn(ctx, gameID, userID)
}

func (m *MockEmojixUsecase) GameState(ctx context.Context, gameID string, userID string) (model.GameState, error) {
	m.mu.Lock()
	m.GameStateCalls++
	m.GameStateLastGameID = gameID
	m.GameStateLastUserID = userID
	m.mu.Unlock()
	return m.GameStateFn(ctx, gameID, userID)
}

func (m *MockEmojixUsecase) GameUpdates(ctx context.Context, gameID string, userID string, handler usecase.GameUpdateHandler) error {
	m.mu.Lock()
	m.GameUpdatesCalls++
	m.GameUpdatesLastGameID = gameID
	m.GameUpdatesLastUserID = userID
	m.mu.Unlock()
	return m.GameUpdatesFn(ctx, gameID, userID, handler)
}

func (m *MockEmojixUsecase) CheckPlayer(ctx context.Context, gameID, userID string) error {
	if m.CheckPlayerFn == nil {
		return nil
	}
	return m.CheckPlayerFn(ctx, gameID, userID)
}

func (m *MockEmojixUsecase) Leaderboard(ctx context.Context, gameID, userID string) ([]model.LeaderboardEntry, error) {
	m.mu.Lock()
	m.LeaderboardCalls++
	m.LeaderboardLastGameID = gameID
	m.LeaderboardLastUserID = userID
	m.mu.Unlock()
	return m.LeaderboardFn(ctx, gameID, userID)
}

func (m *MockEmojixUsecase) GameWord(ctx context.Context, gameID, userID string) (string, error) {
	m.mu.Lock()
	m.GameWordCalls++
	m.GameWordLastGameID = gameID
	m.GameWordLastUserID = userID
	m.mu.Unlock()
	return m.GameWordFn(ctx, gameID, userID)
}

// Compile-time guard.
var _ usecase.EmojixUsecase = (*MockEmojixUsecase)(nil)

// MockView is a per-method func-field mock of the (unexported) View interface.
//
// Each render method records how often it was called, the last args it saw,
// and (if the corresponding func field is set) delegates to it — which lets a
// test opt into writing canned bytes to the io.Writer.
type MockView struct {
	mu sync.Mutex

	renderErrorPageFn     func(wr io.Writer) error
	renderErrorPageCalls  int
	renderErrorPageWriter io.Writer
	renderErrorPageMsg    string

	renderIndexPageFn        func(wr io.Writer, params IndexPageViewParam) error
	renderIndexPageCalls     int
	renderIndexPageLastParam IndexPageViewParam
	renderIndexPageWriter    io.Writer

	renderGamePageFn        func(wr io.Writer, params GamePageViewParam) error
	renderGamePageCalls     int
	renderGamePageLastParam GamePageViewParam
	renderGamePageWriter    io.Writer

	renderGameWordFn        func(wr io.Writer, params GameWordViewParam) error
	renderGameWordCalls     int
	renderGameWordLastParam GameWordViewParam
	renderGameWordWriter    io.Writer

	renderGameMsgFn        func(wr io.Writer, params GameMsgViewParam) error
	renderGameMsgCalls     int
	renderGameMsgLastParam GameMsgViewParam
	renderGameMsgWriter    io.Writer

	renderGameLeaderboardFn        func(wr io.Writer, params GameLeaderboardViewParam) error
	renderGameLeaderboardCalls     int
	renderGameLeaderboardLastParam GameLeaderboardViewParam
	renderGameLeaderboardWriter    io.Writer

	renderProfileFormCalls int
}

func (m *MockView) renderProfileForm(io.Writer, ProfileViewParam) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.renderProfileFormCalls++
	return nil
}

func (m *MockView) renderErrorPage(wr io.Writer, msg string) error {
	m.mu.Lock()
	m.renderErrorPageCalls++
	m.renderErrorPageWriter = wr
	m.renderErrorPageMsg = msg
	m.mu.Unlock()
	if m.renderErrorPageFn != nil {
		return m.renderErrorPageFn(wr)
	}
	return nil
}

func (m *MockView) renderIndexPage(wr io.Writer, params IndexPageViewParam) error {
	m.mu.Lock()
	m.renderIndexPageCalls++
	m.renderIndexPageLastParam = params
	m.renderIndexPageWriter = wr
	m.mu.Unlock()
	if m.renderIndexPageFn != nil {
		return m.renderIndexPageFn(wr, params)
	}
	return nil
}

func (m *MockView) renderGamePage(wr io.Writer, params GamePageViewParam) error {
	m.mu.Lock()
	m.renderGamePageCalls++
	m.renderGamePageLastParam = params
	m.renderGamePageWriter = wr
	m.mu.Unlock()
	if m.renderGamePageFn != nil {
		return m.renderGamePageFn(wr, params)
	}
	return nil
}

func (m *MockView) renderGameWord(wr io.Writer, params GameWordViewParam) error {
	m.mu.Lock()
	m.renderGameWordCalls++
	m.renderGameWordLastParam = params
	m.renderGameWordWriter = wr
	m.mu.Unlock()
	if m.renderGameWordFn != nil {
		return m.renderGameWordFn(wr, params)
	}
	return nil
}

func (m *MockView) renderReaction(io.Writer, usecase.ReactionNotification) error { return nil }

func (m *MockView) renderGameHint(wr io.Writer, params GameHintViewParam) error {
	return nil
}

func (m *MockView) renderGameMsg(wr io.Writer, params GameMsgViewParam) error {
	m.mu.Lock()
	m.renderGameMsgCalls++
	m.renderGameMsgLastParam = params
	m.renderGameMsgWriter = wr
	m.mu.Unlock()
	if m.renderGameMsgFn != nil {
		return m.renderGameMsgFn(wr, params)
	}
	return nil
}

func (m *MockView) renderGameLeaderboard(wr io.Writer, params GameLeaderboardViewParam) error {
	m.mu.Lock()
	m.renderGameLeaderboardCalls++
	m.renderGameLeaderboardLastParam = params
	m.renderGameLeaderboardWriter = wr
	m.mu.Unlock()
	if m.renderGameLeaderboardFn != nil {
		return m.renderGameLeaderboardFn(wr, params)
	}
	return nil
}

// Compile-time guard.
var _ View = (*MockView)(nil)
