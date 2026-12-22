package repository

import "context"

func (r *sqliteGameRepository) SetAvatar(ctx context.Context, userID, avatar string) error {
	_, err := r.db.ExecContext(ctx, "UPDATE users SET avatar = ? WHERE id = ?", avatar, userID)
	return err
}
