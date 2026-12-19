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
		var id, parent, unused int
		var plan string
		// The first step of the plan; a sort would be a second one.
		if err := db.QueryRow("EXPLAIN QUERY PLAN "+query).Scan(&id, &parent, &unused, &plan); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(plan, "SEARCH") {
			t.Errorf("%s: %s", query, plan)
		}
	}
}
