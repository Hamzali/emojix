package repository

import "context"

// The board is stored in game_turns.emoji_hint with a space after every emoji,
// so multi-rune emoji stay whole. Each edit is a single UPDATE, which keeps
// concurrent edits from losing each other.

// onRunningTurn limits an edit to a picked turn that is still the game's latest.
const onRunningTurn = `
	WHERE id = ? AND word_id IS NOT NULL AND id = (
		SELECT latest.id FROM game_turns latest
		WHERE latest.game_id = game_turns.game_id
		ORDER BY latest.created_at DESC LIMIT 1
	)`

func (r *sqliteGameRepository) AppendTurnHint(ctx context.Context, turnID string, emoji string, max int) (bool, error) {
	res, err := r.db.ExecContext(ctx,
		`UPDATE game_turns SET emoji_hint = emoji_hint || ? || ' '`+onRunningTurn+`
		AND length(emoji_hint) - length(replace(emoji_hint, ' ', '')) < ?`,
		emoji, turnID, max,
	)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (r *sqliteGameRepository) UndoTurnHint(ctx context.Context, turnID string) error {
	// Trimming every non-space character from the right stops at the space
	// that ends the previous emoji.
	_, err := r.db.ExecContext(ctx,
		`UPDATE game_turns SET emoji_hint = rtrim(rtrim(emoji_hint, ' '), replace(emoji_hint, ' ', ''))`+onRunningTurn,
		turnID,
	)
	return err
}

func (r *sqliteGameRepository) ClearTurnHint(ctx context.Context, turnID string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE game_turns SET emoji_hint = ''`+onRunningTurn, turnID)
	return err
}
