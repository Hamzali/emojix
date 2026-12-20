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

func listColumns(l *model.WordList) []any {
	return []any{&l.ID, &l.Title, &l.Hidden, &l.MixID, &l.Words}
}

const selectLists = `
	SELECT l.id, l.title, l.hidden, COALESCE(l.mix_id, ''), (
	  SELECT COUNT(*) FROM words w JOIN word_lists m ON m.id = w.list_id
	  WHERE w.retired = 0 AND (m.id = l.id OR (m.mix_id = l.id AND m.hidden = 0))
	)
	FROM word_lists l WHERE l.private = 0 `

func (r *sqliteWordRepository) GetLists(ctx context.Context) ([]model.WordList, error) {
	return findAll(ctx, r.db, listColumns, selectLists+"AND l.hidden = 0 ORDER BY l.position, l.title")
}

func (r *sqliteWordRepository) AllLists(ctx context.Context) ([]model.WordList, error) {
	return findAll(ctx, r.db, listColumns, selectLists+"ORDER BY l.position, l.title")
}

func (r *sqliteWordRepository) FindList(ctx context.Context, id string) (model.WordList, error) {
	return findOne(ctx, r.db, listColumns, selectLists+"AND l.id = ?", id)
}

func wordColumns(w *model.Word) []any {
	return []any{&w.ID, &w.ListID, &w.Word, &w.Hidden, alternativesColumn{&w.Alternatives}}
}

func (r *sqliteWordRepository) FindByID(ctx context.Context, id string) (model.Word, error) {
	return findOne(ctx, r.db, wordColumns,
		"SELECT id, COALESCE(list_id, ''), word, retired, alternatives FROM words WHERE id = ?", id)
}

func (r *sqliteWordRepository) ListWords(ctx context.Context, listID string) ([]model.Word, error) {
	return findAll(ctx, r.db, wordColumns,
		"SELECT id, list_id, word, retired, alternatives FROM words WHERE list_id = ? ORDER BY retired, word COLLATE NOCASE", listID)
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
		SELECT w.id, w.list_id, w.word, w.retired, w.alternatives
		FROM words w
		LEFT JOIN played ON played.word_id = w.id
		WHERE w.retired = 0
		  AND w.list_id IN (SELECT id FROM word_lists WHERE id = ? OR (mix_id = ? AND hidden = 0))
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

func (r *sqliteWordRepository) CreateList(ctx context.Context, title string) (string, error) {
	listID := generateRandomID()
	_, err := r.db.ExecContext(ctx, "INSERT INTO word_lists (id, title, hidden) VALUES (?, ?, 1)", listID, title)
	return listID, err
}

func (r *sqliteWordRepository) UpdateList(ctx context.Context, id, title string, hidden bool) error {
	_, err := r.db.ExecContext(ctx, "UPDATE word_lists SET title = ?, hidden = ? WHERE id = ? AND private = 0", title, hidden, id)
	return err
}

func (r *sqliteWordRepository) AddWords(ctx context.Context, listID string, words []string) ([]string, error) {
	ids := make([]string, 0, len(words))
	for _, word := range words {
		id := generateRandomID()
		if _, err := r.db.ExecContext(ctx, "INSERT INTO words (id, list_id, word, hint) VALUES (?, ?, ?, '')", id, listID, word); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func (r *sqliteWordRepository) UpdateWord(ctx context.Context, id, word string, hidden bool) error {
	_, err := r.db.ExecContext(ctx, "UPDATE words SET word = ?, retired = ? WHERE id = ?", word, hidden, id)
	return err
}
