package usecase

import (
	"context"
	"database/sql"
	"emojix/model"
	"errors"
	"slices"
)

const DefaultRounds = 2

// RoundOptions are the game lengths a host can choose from.
var RoundOptions = []int{1, 2, 3, 5}

var (
	ErrInvalidRounds = errors.New("invalid number of rounds")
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

// roundsTold is how far each player got: the turns they told plus the rounds
// they missed. Turn order, round display and game end all go by it.
func roundsTold(players []model.Player, turns map[string]int) map[string]int {
	told := map[string]int{}
	for _, p := range players {
		told[p.ID] = turns[p.ID] + p.RoundsMissed
	}
	return told
}

// roundsMissed is the RoundsMissed of a player who sits down now, so that they
// tell from the current round on. That is the lowest count among those seated,
// but never the current round itself: its last teller alone would already count
// as "everyone", and the newcomer would lose a turn they can still have.
func roundsMissed(userID string, players, seated []model.Player, turns map[string]int) int {
	told := roundsTold(players, turns)
	target := currentRound(told) - 1
	for _, p := range seated {
		target = min(target, told[p.ID])
	}
	missed := 0
	for _, p := range players {
		if p.ID == userID {
			missed = p.RoundsMissed
		}
	}
	return max(missed, target-turns[userID])
}

// nextTeller picks the player who told the fewest times, ties by join order.
// The last teller only goes again when nobody else has a turn left.
// ok is false when everyone has told for all rounds (or nobody is there).
func nextTeller(active []model.Player, told map[string]int, rounds int, last string) (teller model.Player, ok bool) {
	for _, p := range byJoinOrder(active) {
		if told[p.ID] >= rounds {
			continue
		}
		if !ok || teller.ID == last || (p.ID != last && told[p.ID] < told[teller.ID]) {
			teller, ok = p, true
		}
	}
	return teller, ok
}

// tooManyTurns caps a game where players keep coming and going.
func tooManyTurns(turns map[string]int, rounds int) bool {
	total := 0
	for _, n := range turns {
		total += n
	}
	return total >= rounds*maxRoomCapacity
}

// currentRound is the furthest anyone got, so a late joiner does not turn it back.
func currentRound(told map[string]int) int {
	round := 0
	for _, n := range told {
		round = max(round, n)
	}
	return round
}

// noTurnsLeft reports whether the game is over for these players: each of them
// told all rounds, the words ran out, or the turn cap is reached.
func (e *emojixUsecase) noTurnsLeft(ctx context.Context, gameID string, players []model.Player) (bool, error) {
	game, err := e.gameRepo.FindByID(ctx, gameID)
	if err != nil {
		return false, err
	}
	unused, err := e.wordRepo.GetUnusedByList(ctx, game.ListID, gameID)
	if err != nil {
		return false, err
	}
	turns, err := e.gameRepo.CountTurnsByTeller(ctx, gameID)
	if err != nil {
		return false, err
	}
	_, more := nextTeller(players, roundsTold(players, turns), game.Rounds, "")
	return !more || len(unused) == 0 || tooManyTurns(turns, game.Rounds), nil
}

// finishGame persists the end before stopping the loop; on error the loop still
// runs. It also closes a turn cut off by a restart, so nobody scores on it later.
// Callers hold startMu.
func (e *emojixUsecase) finishGame(ctx context.Context, gameID string) error {
	turn, err := e.gameRepo.GetLatestTurn(ctx, gameID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err == nil && !e.turnOver(turn) {
		if err := e.gameRepo.EndTurn(ctx, turn.ID); err != nil {
			return err
		}
	}
	if err := e.gameRepo.FinishGame(ctx, gameID); err != nil {
		return err
	}
	e.gameLoop.StopGame(gameID)
	e.gameNotifier.PubAll(gameID, &GameOverNotification{})
	return nil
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
	players = withDisplayNames(players)
	state.Spectator = e.isPlayerInGame(currentUserID, players) != nil

	scores, err := e.gameRepo.GetScores(ctx, game.ID)
	if err != nil {
		return state, err
	}
	state.Standings = rank(e.buildLeaderboard(currentUserID, "", "", scores, players))

	turns, err := e.gameRepo.GetPlayedTurns(ctx, game.ID)
	if err != nil {
		return state, err
	}
	for _, turn := range turns {
		recap := turnRecap(turn.GameTurn, turn.Word, scores, players, currentUserID)
		if turn.EndReason != "" && len(recap.Solvers) == 0 {
			continue // cut short before anything was told
		}
		state.Gallery = append(state.Gallery, recap)
	}
	state.Awards = awards(state.Gallery, len(players))

	messages, err := e.gameRepo.GetMessages(ctx, game.ID)
	if err != nil {
		return state, err
	}
	state.Messages = chatLines(messages, scores, players, currentUserID)
	return state, nil
}

// chatLines turns stored messages into what currentUserID sees, oldest first.
func chatLines(messages []model.Message, scores []model.Score, players []model.Player, currentUserID string) []model.GameStateMessage {
	correct := correctGuesses(messages, scores)
	lines := []model.GameStateMessage{}
	for _, msg := range messages {
		author, _ := findPlayer(players, msg.PlayerID) // includes players who left
		line := model.GameStateMessage{
			ID:       msg.ID,
			Me:       msg.PlayerID == currentUserID,
			Content:  msg.Content,
			Nickname: author.Nickname,
			Avatar:   author.Avatar,
			IsSystem: correct[msg.ID],
		}
		if line.IsSystem {
			line.Content = GotItMessage(line.Nickname)
		}
		lines = append(lines, line)
	}
	return lines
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
	ctx = context.WithoutCancel(ctx) // see "Disconnects" in access.go
	game, err := e.gameRepo.FindByID(ctx, gameID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrGameNotFound
	}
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
	if err := e.isPlayerInGame(userID, players); err != nil {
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
	// No waiting room: the group is there already.
	if err := gameRepo.StartGame(ctx, next.ID); err != nil {
		return "", err
	}
	if err := uow.Commit(); err != nil {
		return "", err
	}
	e.seatAbsent(seat{next.ID, userID})
	e.gameNotifier.PubAll(gameID, &PlayAgainNotification{})
	return next.ID, nil
}
