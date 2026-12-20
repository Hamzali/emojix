package repository

import (
	"context"
	"emojix/model"
	"fmt"
	"strings"
)

func (r *sqliteWordRepository) GetWordsToOffer(ctx context.Context, listID, gameID string) ([]model.Word, error) {
	// NULL sorts first, so words without a last play lead.
	rows, err := r.db.QueryContext(ctx, `
		WITH RECURSIVE series(id) AS (
		  VALUES (?)
		  UNION
		  SELECT g.id FROM games g JOIN series ON g.next_game_id = series.id
		), played AS (
		  SELECT word_id, MAX(started_at) AS last FROM game_turns
		  WHERE game_id IN (SELECT id FROM series) AND word_id IS NOT NULL
		  GROUP BY word_id
		)
		SELECT w.id, w.list_id, w.word, w.hint, w.alternatives
		FROM words w
		LEFT JOIN played ON played.word_id = w.id
		WHERE w.retired = 0
		  AND w.list_id IN (SELECT id FROM word_lists WHERE id = ? OR mix_id = ?)
		ORDER BY played.last, RANDOM()`, gameID, listID, listID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	words := []model.Word{}
	for rows.Next() {
		var word model.Word
		var alternatives string
		if err := rows.Scan(&word.ID, &word.ListID, &word.Word, &word.Hint, &alternatives); err != nil {
			return nil, err
		}
		word.Alternatives = splitAlternatives(alternatives)
		words = append(words, word)
	}
	return words, rows.Err()
}

func splitAlternatives(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == '|' })
}

func (r *sqliteWordRepository) CreatePrivateList(ctx context.Context, words []string) (string, error) {
	listID, err := generateRandomID()
	if err != nil {
		return "", err
	}
	if _, err := r.db.ExecContext(ctx, "INSERT INTO word_lists (id, title, private) VALUES (?, 'Own words', 1)", listID); err != nil {
		return "", err
	}
	for i, word := range words {
		_, err := r.db.ExecContext(ctx, "INSERT INTO words (id, list_id, word, hint) VALUES (?, ?, ?, '')", fmt.Sprintf("%s-%d", listID, i), listID, word)
		if err != nil {
			return "", err
		}
	}
	return listID, nil
}
