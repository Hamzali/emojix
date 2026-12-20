package repository

import (
	"context"
	"emojix/model"
	"time"
)

func (r *sqliteGameRepository) CountTurnsByTeller(ctx context.Context, gameID string) (map[string]int, error) {
	return countByID(ctx, r.db, `SELECT teller_id, COUNT(*) FROM game_turns WHERE game_id = ? GROUP BY teller_id`, gameID)
}

func (r *sqliteGameRepository) StartGame(ctx context.Context, gameID string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE games SET started_at = ? WHERE id = ? AND started_at IS NULL`, time.Now().UnixMicro(), gameID)
	return err
}

func (r *sqliteGameRepository) FinishGame(ctx context.Context, gameID string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE games SET finished_at = ? WHERE id = ? AND finished_at IS NULL`, time.Now().UnixMicro(), gameID)
	return err
}

func (r *sqliteGameRepository) SetNextGame(ctx context.Context, gameID, nextGameID string) (isFirst bool, err error) {
	return changedRow(ctx, r.db, `UPDATE games SET next_game_id = ? WHERE id = ? AND next_game_id IS NULL`, nextGameID, gameID)
}

func (r *sqliteGameRepository) SetRoundsMissed(ctx context.Context, gameID, userID string, rounds int) error {
	_, err := r.db.ExecContext(ctx, `UPDATE players SET rounds_missed = ? WHERE game_id = ? AND player_id = ?`, rounds, gameID, userID)
	return err
}

const playedTurnColumnNames = `t.id, t.game_id, COALESCE(t.word_id, ''), t.teller_id, t.emoji_hint, t.started_at, t.ended_at, t.end_reason, COALESCE(w.word, '')`

func playedTurnColumns(t *model.PlayedTurn) []any {
	return []any{&t.ID, &t.GameID, &t.WordID, &t.TellerID, &t.EmojiHint, TimeColumn(&t.StartedAt), TimeColumn(&t.EndedAt), &t.EndReason, &t.Word}
}

func (r *sqliteGameRepository) GetPlayedTurns(ctx context.Context, gameID string) ([]model.PlayedTurn, error) {
	return findAll(ctx, r.db, playedTurnColumns, `
		SELECT `+playedTurnColumnNames+`
		FROM game_turns t JOIN words w ON w.id = t.word_id
		WHERE t.game_id = ? AND t.started_at IS NOT NULL ORDER BY t.created_at`, gameID)
}

func (r *sqliteGameRepository) GetTurnBefore(ctx context.Context, turn model.GameTurn) (model.PlayedTurn, error) {
	return findOne(ctx, r.db, playedTurnColumns, `
		SELECT `+playedTurnColumnNames+`
		FROM game_turns t LEFT JOIN words w ON w.id = t.word_id
		WHERE t.game_id = ? AND t.created_at < ? ORDER BY t.created_at DESC LIMIT 1`, turn.GameID, turn.CreatedAt.UnixMicro())
}
