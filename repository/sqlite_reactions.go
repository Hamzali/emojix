package repository

import "context"

func (r *sqliteGameRepository) AddReaction(ctx context.Context, turnID, playerID string) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO reactions (turn_id, player_id) VALUES (?, ?) ON CONFLICT DO NOTHING`, turnID, playerID)
	return err
}

func (r *sqliteGameRepository) CountReactions(ctx context.Context, gameID string) (map[string]int, error) {
	return countByID(ctx, r.db, `
		SELECT r.turn_id, COUNT(*) FROM reactions r JOIN game_turns t ON t.id = r.turn_id
		WHERE t.game_id = ? GROUP BY r.turn_id`, gameID)
}
