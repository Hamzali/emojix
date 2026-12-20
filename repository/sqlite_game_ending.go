package repository

import (
	"context"
	"database/sql"
	"emojix/model"
	"time"
)

// CountTurnsByTeller returns how many turns each player was the teller of,
// skipped picks included.
func (r *sqliteGameRepository) CountTurnsByTeller(ctx context.Context, gameID string) (map[string]int, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT teller_id, COUNT(*) FROM game_turns WHERE game_id = ? GROUP BY teller_id`, gameID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	told := map[string]int{}
	for rows.Next() {
		var tellerID string
		var n int
		if err := rows.Scan(&tellerID, &n); err != nil {
			return nil, err
		}
		told[tellerID] = n
	}
	return told, rows.Err()
}

func (r *sqliteGameRepository) StartGame(ctx context.Context, gameID string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE games SET started_at = ? WHERE id = ? AND started_at IS NULL`, time.Now().UnixMicro(), gameID)
	return err
}

func (r *sqliteGameRepository) FinishGame(ctx context.Context, gameID string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE games SET finished_at = ? WHERE id = ? AND finished_at IS NULL`, time.Now().UnixMicro(), gameID)
	return err
}

// SetNextGame links the rematch. It reports false when another one was linked first.
func (r *sqliteGameRepository) SetNextGame(ctx context.Context, gameID, nextGameID string) (bool, error) {
	res, err := r.db.ExecContext(ctx, `UPDATE games SET next_game_id = ? WHERE id = ? AND next_game_id IS NULL`, nextGameID, gameID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func (r *sqliteGameRepository) SetRoundsMissed(ctx context.Context, gameID, userID string, rounds int) error {
	_, err := r.db.ExecContext(ctx, `UPDATE players SET rounds_missed = ? WHERE game_id = ? AND player_id = ?`, rounds, gameID, userID)
	return err
}

func (r *sqliteGameRepository) GetPlayedTurns(ctx context.Context, gameID string) ([]model.PlayedTurn, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT t.id, t.teller_id, t.emoji_hint, t.started_at, t.end_reason, w.word
		FROM game_turns t JOIN words w ON w.id = t.word_id
		WHERE t.game_id = ? AND t.started_at IS NOT NULL ORDER BY t.created_at`, gameID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	turns := []model.PlayedTurn{}
	for rows.Next() {
		var t model.PlayedTurn
		var startedAt int64
		if err := rows.Scan(&t.ID, &t.TellerID, &t.EmojiHint, &startedAt, &t.EndReason, &t.Word); err != nil {
			return nil, err
		}
		t.StartedAt = time.UnixMicro(startedAt)
		turns = append(turns, t)
	}
	return turns, rows.Err()
}

func (r *sqliteGameRepository) GetTurnBefore(ctx context.Context, turn model.GameTurn) (model.PlayedTurn, error) {
	var t model.PlayedTurn
	var wordID sql.NullString
	var startedAt, endedAt sql.NullInt64
	err := r.db.QueryRowContext(ctx, `
		SELECT t.id, t.word_id, t.teller_id, t.emoji_hint, t.started_at, t.ended_at, t.end_reason, COALESCE(w.word, '')
		FROM game_turns t LEFT JOIN words w ON w.id = t.word_id
		WHERE t.game_id = ? AND t.created_at < ? ORDER BY t.created_at DESC LIMIT 1`, turn.GameID, turn.CreatedAt.UnixMicro(),
	).Scan(&t.ID, &wordID, &t.TellerID, &t.EmojiHint, &startedAt, &endedAt, &t.EndReason, &t.Word)
	if err != nil {
		return t, err
	}
	t.GameID, t.WordID = turn.GameID, wordID.String
	if startedAt.Valid {
		t.StartedAt = time.UnixMicro(startedAt.Int64)
	}
	if endedAt.Valid {
		t.EndedAt = time.UnixMicro(endedAt.Int64)
	}
	return t, nil
}
