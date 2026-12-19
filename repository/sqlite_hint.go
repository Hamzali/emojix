package repository

import "context"

// The board is stored in game_turns.emoji_hint with a space after every emoji,
// so multi-rune emoji stay whole. Each edit is a single UPDATE, which keeps
// concurrent edits from losing each other.

// onRunningTurn limits an edit to a picked turn that has not ended and is still
// the game's latest.
const onRunningTurn = `
	WHERE id = ? AND word_id IS NOT NULL AND ended_at IS NULL AND id = (
		SELECT latest.id FROM game_turns latest
		WHERE latest.game_id = game_turns.game_id
		ORDER BY latest.created_at DESC LIMIT 1
	)`

// countryFlag matches text with a country flag in it: flags are regional letters.
const countryFlag = `'*[🇦-🇿]*'`

func (r *sqliteGameRepository) AppendTurnHint(ctx context.Context, turnID string, emoji string, max int) (bool, error) {
	// One country flag at a time: their two-letter codes can spell the answer.
	return r.editTurnHint(ctx,
		`UPDATE game_turns SET emoji_hint = emoji_hint || ? || ' '`+onRunningTurn+`
		AND length(emoji_hint) - length(replace(emoji_hint, ' ', '')) < ?
		AND NOT (? GLOB `+countryFlag+` AND emoji_hint GLOB `+countryFlag+`)`,
		emoji, turnID, max, emoji,
	)
}

func (r *sqliteGameRepository) UndoTurnHint(ctx context.Context, turnID string) (bool, error) {
	// Trimming every non-space character from the right stops at the space
	// that ends the previous emoji.
	return r.editTurnHint(ctx,
		`UPDATE game_turns SET emoji_hint = rtrim(rtrim(emoji_hint, ' '), replace(emoji_hint, ' ', ''))`+onRunningTurn+`
		AND emoji_hint != ''`,
		turnID,
	)
}

func (r *sqliteGameRepository) ClearTurnHint(ctx context.Context, turnID string) (bool, error) {
	return r.editTurnHint(ctx, `UPDATE game_turns SET emoji_hint = ''`+onRunningTurn+` AND emoji_hint != ''`, turnID)
}

// editTurnHint runs one board UPDATE and reports whether it changed the board.
func (r *sqliteGameRepository) editTurnHint(ctx context.Context, query string, args ...any) (bool, error) {
	res, err := r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}
