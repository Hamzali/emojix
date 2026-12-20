package usecase

import (
	"context"
	"database/sql"
	"emojix/model"
	"errors"
	"slices"
)

const DefaultRounds = 2

var RoundOptions = []int{1, 2, 3, 5}

var (
	ErrInvalidRounds = errors.New("invalid number of rounds")
	ErrGameNotOver   = errors.New("the game is not over yet")

	errGameOver = errors.New("no turns left to play")
)

func byJoinOrder(players []model.Player) []model.Player {
	sorted := slices.Clone(players)
	slices.SortStableFunc(sorted, func(a, b model.Player) int {
		return a.JoinedAt.Compare(b.JoinedAt)
	})
	return sorted
}

func roundsTold(players []model.Player, turns map[string]int) map[string]int {
	told := map[string]int{}
	for _, p := range players {
		told[p.ID] = turns[p.ID] + p.RoundsMissed
	}
	return told
}

func roundsMissed(userID string, players, seated []model.Player, turns map[string]int) int {
	told := roundsTold(players, turns)
	target := currentRound(told) - 1
	for _, p := range seated {
		target = min(target, told[p.ID])
	}
	newcomer, _ := findPlayer(players, userID)
	return max(newcomer.RoundsMissed, target-turns[userID])
}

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

func tooManyTurns(turns map[string]int, rounds int) bool {
	total := 0
	for _, n := range turns {
		total += n
	}
	return total >= rounds*maxRoomCapacity
}

func currentRound(told map[string]int) int {
	round := 0
	for _, n := range told {
		round = max(round, n)
	}
	return round
}

func (e *emojixUsecase) noTurnsLeft(ctx context.Context, gameID string, players []model.Player) (bool, error) {
	game, err := e.gameRepo.FindByID(ctx, gameID)
	if err != nil {
		return false, err
	}
	turns, err := e.gameRepo.CountTurnsByTeller(ctx, gameID)
	if err != nil {
		return false, err
	}
	_, more := nextTeller(players, roundsTold(players, turns), game.Rounds, "")
	return !more || tooManyTurns(turns, game.Rounds), nil
}

func (e *emojixUsecase) finishGameLocked(ctx context.Context, gameID string) error {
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
	e.gameNotifier.PubAll(gameID, GameOver)
	return nil
}

func (e *emojixUsecase) isFinished(ctx context.Context, gameID string) bool {
	game, err := e.gameRepo.FindByID(ctx, gameID)
	return err == nil && !game.FinishedAt.IsZero()
}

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
	reactions, err := e.gameRepo.CountReactions(ctx, game.ID)
	if err != nil {
		return state, err
	}
	for _, turn := range turns {
		if turn.EndReason != "" {
			continue
		}
		recap := turnRecap(turn.GameTurn, turn.Word, scores, players, currentUserID)
		recap.Loved = reactions[turn.ID]
		state.Gallery = append(state.Gallery, recap)
	}
	state.Awards = awards(state.Gallery, state.Standings)

	messages, err := e.gameRepo.GetMessages(ctx, game.ID)
	if err != nil {
		return state, err
	}
	state.Messages = chatLines(messages, scores, players, currentUserID)
	return state, nil
}

func chatLines(messages []model.Message, scores []model.Score, players []model.Player, currentUserID string) []model.GameStateMessage {
	correct := correctGuesses(scores)
	lines := []model.GameStateMessage{}
	for _, msg := range messages {
		author, _ := findPlayer(players, msg.PlayerID)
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

func (e *emojixUsecase) PlayAgain(ctx context.Context, gameID, userID string) (nextGameID string, err error) {
	ctx = context.WithoutCancel(ctx)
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

	if game.ListID, err = e.rematchList(ctx, game.ListID); err != nil {
		return "", err
	}

	uow, err := e.unitOfWorkFactory.New(ctx)
	if err != nil {
		return "", err
	}
	defer uow.Rollback()
	gameRepo := uow.GameRepository()

	next, err := gameRepo.Create(ctx, game.ListID, game.Rounds, game.Pace)
	if err != nil {
		return "", err
	}
	first, err := gameRepo.SetNextGame(ctx, gameID, next.ID)
	if err != nil {
		return "", err
	}
	if !first {
		game, err := gameRepo.FindByID(ctx, gameID)
		return game.NextGameID, err
	}
	if err := gameRepo.AddPlayer(ctx, next.ID, userID); err != nil {
		return "", err
	}
	if err := gameRepo.StartGame(ctx, next.ID); err != nil {
		return "", err
	}
	if err := uow.Commit(); err != nil {
		return "", err
	}
	e.seatAbsent(seat{next.ID, userID})
	e.gameNotifier.PubAll(gameID, PlayingAgain)
	return next.ID, nil
}

func (e *emojixUsecase) rematchList(ctx context.Context, listID string) (string, error) {
	list, err := e.wordRepo.FindList(ctx, listID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !list.Hidden) {
		return listID, nil
	}
	if err != nil {
		return "", err
	}
	offered, err := e.wordRepo.GetLists(ctx)
	if err != nil || len(offered) == 0 {
		return listID, err
	}
	return offered[0].ID, nil
}
