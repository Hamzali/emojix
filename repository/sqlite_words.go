package repository

import (
	"context"
	"emojix/model"
	"fmt"
)

type sqliteWordRepository struct {
	db DBTX
}

func NewWordRepository(db DBTX) WordRepository {
	return &sqliteWordRepository{db}
}

func (r *sqliteWordRepository) GetLists(ctx context.Context) ([]model.WordList, error) {
	return findAll(ctx, r.db, func(l *model.WordList) []any { return []any{&l.ID, &l.Title} },
		"SELECT id, title FROM word_lists WHERE private = 0 ORDER BY position, title")
}

func wordColumns(w *model.Word) []any {
	return []any{&w.ID, &w.ListID, &w.Word, &w.Hint, alternativesColumn{&w.Alternatives}}
}

func (r *sqliteWordRepository) FindByID(ctx context.Context, id string) (model.Word, error) {
	return findOne(ctx, r.db, wordColumns,
		"SELECT id, COALESCE(list_id, ''), word, hint, alternatives FROM words WHERE id = ?", id)
}

func (r *sqliteWordRepository) GetWordsToOffer(ctx context.Context, listID, gameID string) ([]model.Word, error) {
	return findAll(ctx, r.db, wordColumns, `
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
		ORDER BY played.last NULLS FIRST, RANDOM()`, gameID, listID, listID)
}

func (r *sqliteWordRepository) CreatePrivateList(ctx context.Context, words []string) (string, error) {
	listID := generateRandomID()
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
