package repository

import "context"

const neverSavedProfile = "updated_at = created_at"

func (r *sqliteGameRepository) SetFreeAvatar(ctx context.Context, userID, avatar string) error {
	_, err := r.db.ExecContext(ctx, "UPDATE users SET avatar = ? WHERE id = ? AND "+neverSavedProfile, avatar, userID)
	return err
}
