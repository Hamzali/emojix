package repository

import "context"

func (r *sqliteGameRepository) SetFreeAvatar(ctx context.Context, userID, avatar string) error {
	// Saving a profile moves updated_at. This must not: it is no choice either.
	_, err := r.db.ExecContext(ctx, `UPDATE users SET avatar = ? WHERE id = ? AND updated_at = created_at`, avatar, userID)
	return err
}
