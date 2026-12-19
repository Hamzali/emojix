package usecase

import (
	"cmp"
	"context"
	"database/sql"
	"emojix/model"
	"errors"
	"log"
	"slices"
)

const DefaultRounds = 2

// RoundOptions are the game lengths a host can choose from.
var RoundOptions = []int{1, 2, 3, 5}

var (
	ErrInvalidRounds = errors.New("invalid number of rounds")
	ErrTurnOver      = errors.New("the turn is over")
	ErrGameNotOver   = errors.New("the game is not over yet")

	errGameOver = errors.New("no turns left to play")
)

type GameOverNotification struct{}

func (n *GameOverNotification) GetType() string { return "gameover" }
func (n *GameOverNotification) GetData() string { return "" }

// PlayAgainNotification tells the final screens that the rematch exists.
type PlayAgainNotification struct{}

func (n *PlayAgainNotification) GetType() string { return "playagain" }
func (n *PlayAgainNotification) GetData() string { return "" }

// byJoinOrder returns the players sorted by when they joined.
func byJoinOrder(players []model.Player) []model.Player {
	sorted := slices.Clone(players)
	slices.SortStableFunc(sorted, func(a, b model.Player) int {
		return a.JoinedAt.Compare(b.JoinedAt)
	})
	return sorted
}

// nextTeller picks the player who told the fewest times, ties by join order.
// ok is false when everyone has told for all rounds (or nobody is there).
func nextTeller(active []model.Player, told map[string]int, rounds int) (teller model.Player, ok bool) {
	if len(active) == 0 {
		return model.Player{}, false
	}
	teller = slices.MinFunc(byJoinOrder(active), func(a, b model.Player) int {
		return cmp.Compare(told[a.ID], told[b.ID])
	})
	return teller, told[teller.ID] < rounds
}

// tooManyTurns caps a game where players keep coming and going.
func tooManyTurns(told map[string]int, rounds int) bool {
	turns := 0
	for _, n := range told {
		turns += n
	}
	return turns >= rounds*maxRoomCapacity
}

// currentRound is the furthest anyone got, so a late joiner does not turn it back.
func currentRound(told map[string]int) int {
	round := 0
	for _, n := range told {
		round = max(round, n)
	}
	return round
}

// turnOver reports whether guessing has closed and the word may be shown to all.
func (e *emojixUsecase) turnOver(turn model.GameTurn) bool {
	if !turn.EndedAt.IsZero() {
		return true
	}
	return !turn.StartedAt.IsZero() && e.clock.Now().After(turn.StartedAt.Add(e.timings.Turn))
}

func (e *emojixUsecase) endLatestTurn(ctx context.Context, gameID string) {
	turn, err := e.gameRepo.GetLatestTurn(ctx, gameID)
	if err == nil {
		err = e.gameRepo.EndTurn(ctx, turn.ID)
	}
	if err != nil {
		log.Printf("failed to end turn: %v", err)
	}
}

// everyoneTold reports whether the players still here are done telling.
// An empty room is not done: they may all be reconnecting.
func (e *emojixUsecase) everyoneTold(ctx context.Context, game model.Game, active []model.Player) bool {
	told, err := e.gameRepo.CountTurnsByTeller(ctx, game.ID)
	if err != nil {
		log.Printf("everyoneTold: %v", err)
		return false
	}
	_, more := nextTeller(active, told, game.Rounds)
	return len(active) > 0 && !more
}

// finishGame persists the end before stopping the loop, so nothing can start a
// new turn in between.
func (e *emojixUsecase) finishGame(ctx context.Context, gameID string) {
	err := e.gameRepo.FinishGame(ctx, gameID)
	e.gameLoop.StopGame(gameID)
	if err != nil {
		log.Printf("failed to finish game: %v", err)
		return
	}
	go e.gameNotifier.PubAll(gameID, &GameOverNotification{})
}

// isFinished is for callers that behave as before when the game can't be read.
func (e *emojixUsecase) isFinished(ctx context.Context, gameID string) bool {
	game, err := e.gameRepo.FindByID(ctx, gameID)
	return err == nil && !game.FinishedAt.IsZero()
}

// finalState is the final screen. Everybody who played is ranked, also those who
// left, so it stays the same on every reload. Anyone with the link may see it.
func (e *emojixUsecase) finalState(ctx context.Context, game model.Game, currentUserID string) (model.GameState, error) {
	state := model.GameState{
		GameID:        game.ID,
		CurrentUserID: currentUserID,
		Finished:      true,
		NextGameID:    game.NextGameID,
	}
	players, err := e.gameRepo.GetPlayers(ctx, game.ID)
	if err != nil {
		return state, err
	}
	state.Spectator = e.isPlayerInGame(currentUserID, e.filterActivePlayers(players)) != nil

	scores, err := e.gameRepo.GetScores(ctx, game.ID)
	if err != nil {
		return state, err
	}
	state.Standings = rank(e.buildLeaderboard(currentUserID, "", "", scores, players))

	messages, err := e.gameRepo.GetMessages(ctx, game.ID)
	if err != nil {
		return state, err
	}
	turn, err := e.gameRepo.GetLatestTurn(ctx, game.ID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return state, err
	}
	word := ""
	if turn.WordID != "" {
		w, err := e.wordRepo.FindByID(ctx, turn.WordID)
		if err != nil {
			return state, err
		}
		word = w.Word
	}
	nicknames := map[string]string{}
	for _, p := range players {
		nicknames[p.ID] = p.Nickname
	}
	for _, msg := range messages {
		display, isSystem := MaskMessage(msg.Content, word, nicknames[msg.PlayerID])
		state.Messages = append(state.Messages, model.GameStateMessage{
			Me:       msg.PlayerID == currentUserID,
			Content:  display,
			Nickname: nicknames[msg.PlayerID],
			IsSystem: isSystem,
		})
	}
	return state, nil
}

// rank numbers a leaderboard already sorted by score.
func rank(sorted []model.LeaderboardEntry) []model.Standing {
	standings := make([]model.Standing, len(sorted))
	for i, entry := range sorted {
		r := i + 1
		if i > 0 && entry.Score == sorted[i-1].Score {
			r = standings[i-1].Rank
		}
		standings[i] = model.Standing{LeaderboardEntry: entry, Rank: r, Winner: r == 1 && entry.Score > 0}
	}
	return standings
}

// PlayAgain returns the one rematch of a finished game, creating it for the first
// player who asks.
func (e *emojixUsecase) PlayAgain(ctx context.Context, gameID, userID string) (nextGameID string, err error) {
	game, err := e.gameRepo.FindByID(ctx, gameID)
	if err != nil {
		return "", err
	}
	if game.FinishedAt.IsZero() {
		return "", ErrGameNotOver
	}
	if game.NextGameID != "" {
		return game.NextGameID, nil
	}
	players, err := e.gameRepo.GetPlayers(ctx, gameID)
	if err != nil {
		return "", err
	}
	if err := e.isPlayerInGame(userID, e.filterActivePlayers(players)); err != nil {
		return "", err
	}

	uow, err := e.unitOfWorkFactory.New(ctx)
	if err != nil {
		return "", err
	}
	defer uow.Rollback()
	gameRepo := uow.GameRepository()

	next, err := gameRepo.Create(ctx, game.ListID, game.Rounds)
	if err != nil {
		return "", err
	}
	first, err := gameRepo.SetNextGame(ctx, gameID, next.ID)
	if err != nil {
		return "", err
	}
	if !first {
		// Someone else was faster: drop ours and join theirs.
		game, err := gameRepo.FindByID(ctx, gameID)
		return game.NextGameID, err
	}
	if err := gameRepo.AddPlayer(ctx, next.ID, userID); err != nil {
		return "", err
	}
	if err := uow.Commit(); err != nil {
		return "", err
	}
	go e.gameNotifier.PubAll(gameID, &PlayAgainNotification{})
	return next.ID, nil
}
