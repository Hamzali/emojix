package repository

import (
	"context"
	"time"
)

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
		`UPDATE game_turns SET emoji_hint = emoji_hint || ? || ' ', hinted_at = coalesce(hinted_at, ?)`+onRunningTurn+`
		AND length(emoji_hint) - length(replace(emoji_hint, ' ', '')) < ?
		AND NOT (? GLOB `+countryFlag+` AND emoji_hint GLOB `+countryFlag+`)`,
		emoji, time.Now().UnixMicro(), turnID, max, emoji,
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

// editTurnHint runs one UPDATE of a turn and reports whether it changed it.
func (r *sqliteGameRepository) editTurnHint(ctx context.Context, query string, args ...any) (bool, error) {
	res, err := r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (r *sqliteGameRepository) AutoPickWord(ctx context.Context, turnID string, wordID string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE game_turns SET word_id = ?, started_at = ?, auto_picked = 1 WHERE id = ? AND word_id IS NULL`,
		wordID, time.Now().UnixMicro(), turnID,
	)
	return err
}

// CutTurn and AppendTurnHint are single updates that exclude each other: an
// emoji either comes in time or finds the turn over.
func (r *sqliteGameRepository) CutTurn(ctx context.Context, turnID, reason string, cleared bool) (bool, error) {
	return r.editTurnHint(ctx, `
		UPDATE game_turns SET ended_at = ?, end_reason = ?
		WHERE id = ? AND ended_at IS NULL AND emoji_hint = '' AND (hinted_at IS NULL OR ?)
		AND NOT EXISTS (SELECT 1 FROM game_scores s WHERE s.game_id = game_turns.game_id AND s.turn_id = game_turns.id)
		AND id = (
			SELECT latest.id FROM game_turns latest
			WHERE latest.game_id = game_turns.game_id
			ORDER BY latest.created_at DESC LIMIT 1
		)`,
		time.Now().UnixMicro(), reason, turnID, cleared,
	)
}
