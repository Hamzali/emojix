package repository

import (
	"strings"
	"testing"
)

func TestGameLookupsUseIndexes(t *testing.T) {
	db := newTestDB(t)
	for _, query := range []string{
		"SELECT * FROM players WHERE game_id = 'g'",
		"SELECT DISTINCT game_id FROM players WHERE player_id = 'p'",
		"SELECT * FROM messages WHERE game_id = 'g'",
		"SELECT * FROM game_scores WHERE game_id = 'g'",
		"SELECT * FROM game_turns WHERE game_id = 'g' ORDER BY created_at DESC LIMIT 1",
	} {
		steps, err := findAll(t.Context(), db, func(step *string) []any { return []any{new(int), new(int), new(int), step} }, "EXPLAIN QUERY PLAN "+query)
		if err != nil {
			t.Fatal(err)
		}
		plan := strings.Join(steps, ", ")
		if !strings.HasPrefix(plan, "SEARCH") || strings.Contains(plan, "FOR ORDER BY") {
			t.Errorf("%s: %s, want a search without a sort", query, plan)
		}
	}
}
