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

func TestHiddenContent_IsNeitherListedNorDealt(t *testing.T) {
	db := newTestDB(t)
	exec(t, db, `
		INSERT INTO word_lists (id, title, mix_id, hidden, private) VALUES
			('mix', 'Mix', NULL, 0, 0), ('l1', 'One', 'mix', 0, 0), ('l2', 'Two', 'mix', 1, 0), ('own', 'Own words', NULL, 0, 1);
		INSERT INTO words (id, list_id, word, hint, retired) VALUES
			('a', 'l1', 'a', '', 0), ('b', 'l1', 'b', '', 1), ('c', 'l2', 'c', '', 0), ('d', 'own', 'd', '', 0);`)
	repo := NewWordRepository(db)

	lists, err := repo.GetLists(t.Context())
	if err != nil || len(lists) != 2 || lists[0].ID != "mix" || lists[0].Words != 1 || lists[1].ID != "l1" || lists[1].Words != 1 {
		t.Errorf("players see %+v, %v", lists, err)
	}
	all, err := repo.AllLists(t.Context())
	if err != nil || len(all) != 3 || all[2].ID != "l2" || !all[2].Hidden || all[2].Words != 1 || all[2].MixID != "mix" {
		t.Errorf("the admin sees %+v, %v", all, err)
	}
	for list, want := range map[string]string{"mix": "a", "l1": "a", "l2": "c"} {
		words, err := repo.GetWordsToOffer(t.Context(), list, "g")
		if err != nil || len(words) != 1 || words[0].ID != want {
			t.Errorf("%s deals %+v, %v", list, words, err)
		}
	}
	if _, err := repo.FindList(t.Context(), "own"); err == nil {
		t.Error("the admin can open a player's own words")
	}
}

func TestAdminChanges_AreStored(t *testing.T) {
	db := newTestDB(t)
	repo := NewWordRepository(db)
	id, err := repo.CreateList(t.Context(), "Cousins")
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.UpdateList(t.Context(), id, "Our cousins", false); err != nil {
		t.Fatal(err)
	}
	ids, err := repo.AddWords(t.Context(), id, []string{"Ali", "Zeynep"})
	if err != nil || len(ids) != 2 {
		t.Fatalf("%v, %v", ids, err)
	}
	if err := repo.UpdateWord(t.Context(), ids[0], "Ali Baba", true); err != nil {
		t.Fatal(err)
	}

	list, err := repo.FindList(t.Context(), id)
	if err != nil || list.Title != "Our cousins" || list.Hidden || list.Words != 1 {
		t.Errorf("list = %+v, %v", list, err)
	}
	words, err := repo.ListWords(t.Context(), id)
	if err != nil || len(words) != 2 || words[0].Word != "Zeynep" || words[1].Word != "Ali Baba" || !words[1].Hidden || words[1].ListID != id {
		t.Errorf("words = %+v, %v", words, err)
	}
	if w, err := repo.FindByID(t.Context(), ids[0]); err != nil || !w.Hidden {
		t.Errorf("word = %+v, %v", w, err)
	}
}

func TestNewList_StartsHidden(t *testing.T) {
	repo := NewWordRepository(newTestDB(t))
	id, err := repo.CreateList(t.Context(), "Cousins")
	if err != nil {
		t.Fatal(err)
	}
	if list, err := repo.FindList(t.Context(), id); err != nil || !list.Hidden {
		t.Errorf("list = %+v, %v", list, err)
	}
}
