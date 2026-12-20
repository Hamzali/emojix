package repository

import "testing"

func TestGetWordsToOffer_FreshOnesOfTheWholeSeriesFirst(t *testing.T) {
	db := newTestDB(t)
	if _, err := db.Exec(`
		INSERT INTO word_lists (id, title, mix_id) VALUES ('mix', 'Mix', NULL), ('l1', 'One', 'mix'), ('l2', 'Two', 'mix'), ('l3', 'Three', NULL);
		INSERT INTO words (id, list_id, word, hint, retired) VALUES
			('a', 'l1', 'a', '', 0), ('b', 'l1', 'b', '', 0), ('c', 'l2', 'c', '', 0), ('old', 'l2', 'old', '', 1), ('no', 'l3', 'no', '', 0);
		INSERT INTO games (id, list_id, next_game_id, created_at, updated_at) VALUES
			('third', 'mix', NULL, 1, 1), ('second', 'mix', 'third', 1, 1), ('first', 'mix', 'second', 1, 1), ('other', 'mix', NULL, 1, 1);
		INSERT INTO game_turns (id, game_id, word_id, teller_id, option_a, option_b, option_c, created_at, started_at) VALUES
			('t1', 'first', 'b', 'x', '', '', '', 1, 10), ('t2', 'second', 'a', 'x', '', '', '', 2, 20),
			('t3', 'third', NULL, 'x', 'c', 'c', 'c', 3, NULL), ('t4', 'other', 'c', 'x', '', '', '', 4, 40);`); err != nil {
		t.Fatal(err)
	}
	for game, want := range map[string]string{"third": "cba", "second": "cba", "first": "", "other": ""} {
		words, err := NewWordRepository(db).GetWordsToOffer(t.Context(), "mix", game)
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		for _, w := range words {
			got += w.ID
		}
		switch {
		case want != "" && got != want:
			t.Errorf("%s: %q, want %q", game, got, want)
		case game == "first" && (len(got) != 3 || got[2] != 'b'), game == "other" && (len(got) != 3 || got[2] != 'c'):
			t.Errorf("%s: %q, want the played word last", game, got)
		}
	}
}
