package repository

import (
	"context"
	"time"
)

const (
	isLatestTurn = `id = (
		SELECT latest.id FROM game_turns latest
		WHERE latest.game_id = game_turns.game_id
		ORDER BY latest.created_at DESC LIMIT 1
	)`
	isRunningTurn    = `id = ? AND word_id IS NOT NULL AND ended_at IS NULL AND ` + isLatestTurn
	emojiOnBoard     = `length(emoji_hint) - length(replace(emoji_hint, ' ', ''))`
	boardWithoutLast = `rtrim(rtrim(emoji_hint, ' '), replace(emoji_hint, ' ', ''))`
	hasCountryFlag   = `GLOB '*[🇦-🇿]*'`
)

func (r *sqliteGameRepository) AppendTurnHint(ctx context.Context, turnID string, emoji string, limit int) (bool, error) {
	return changedRow(ctx, r.db, `
		UPDATE game_turns SET emoji_hint = emoji_hint || ? || ' ', hinted_at = COALESCE(hinted_at, ?)
		WHERE `+isRunningTurn+` AND `+emojiOnBoard+` < ?
		AND NOT (? `+hasCountryFlag+` AND emoji_hint `+hasCountryFlag+`)`,
		emoji, time.Now().UnixMicro(), turnID, limit, emoji,
	)
}

func (r *sqliteGameRepository) UndoTurnHint(ctx context.Context, turnID string) (bool, error) {
	return changedRow(ctx, r.db, `UPDATE game_turns SET emoji_hint = `+boardWithoutLast+` WHERE `+isRunningTurn+` AND emoji_hint != ''`, turnID)
}

func (r *sqliteGameRepository) ClearTurnHint(ctx context.Context, turnID string) (bool, error) {
	return changedRow(ctx, r.db, `UPDATE game_turns SET emoji_hint = '' WHERE `+isRunningTurn+` AND emoji_hint != ''`, turnID)
}

func (r *sqliteGameRepository) CutTurn(ctx context.Context, turnID, reason string, evenIfCleared bool) (bool, error) {
	return changedRow(ctx, r.db, `
		UPDATE game_turns SET ended_at = ?, end_reason = ?
		WHERE id = ? AND ended_at IS NULL AND emoji_hint = '' AND (hinted_at IS NULL OR ?)
		AND NOT EXISTS (SELECT 1 FROM game_scores s WHERE s.game_id = game_turns.game_id AND s.turn_id = game_turns.id)
		AND `+isLatestTurn,
		time.Now().UnixMicro(), reason, turnID, evenIfCleared,
	)
}
