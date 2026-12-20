package repository

import "context"

func (r *sqliteGameRepository) AddReaction(ctx context.Context, turnID, playerID string) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO reactions (turn_id, player_id) VALUES (?, ?) ON CONFLICT DO NOTHING`, turnID, playerID)
	return err
}

func (r *sqliteGameRepository) CountReactions(ctx context.Context, gameID string) (map[string]int, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT r.turn_id, COUNT(*) FROM reactions r JOIN game_turns t ON t.id = r.turn_id
		WHERE t.game_id = ? GROUP BY r.turn_id`, gameID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	counts := map[string]int{}
	for rows.Next() {
		var turnID string
		var count int
		if err := rows.Scan(&turnID, &count); err != nil {
			return nil, err
		}
		counts[turnID] = count
	}
	return counts, rows.Err()
}
