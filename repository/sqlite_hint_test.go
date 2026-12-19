package repository

import (
	"context"
	"sync"
	"testing"
)

func TestTurnHint(t *testing.T) {
	ctx := context.Background()
	const family, flag = "👨‍👩‍👧", "🏴󠁧󠁢󠁳󠁣󠁴󠁿"

	setup := func(t *testing.T) (GameRepository, string) {
		t.Helper()
		db := newTestDB(t)
		_, err := db.Exec(`
			INSERT INTO games (id, created_at, updated_at) VALUES ('g', 0, 0);
			INSERT INTO words (id, word, hint) VALUES ('w', 'word', 'prewritten');`)
		if err != nil {
			t.Fatal(err)
		}
		repo := NewGameRepository(db)
		return repo, addTurn(t, repo)
	}
	board := func(t *testing.T, repo GameRepository) string {
		t.Helper()
		turn, err := repo.GetLatestTurn(ctx, "g")
		if err != nil {
			t.Fatal(err)
		}
		return turn.EmojiHint
	}
	add := func(t *testing.T, repo GameRepository, turnID, emoji string) bool {
		t.Helper()
		ok, err := repo.AppendTurnHint(ctx, turnID, emoji, 3)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}

	t.Run("append, undo and clear keep whole emoji", func(t *testing.T) {
		repo, turnID := setup(t)
		if add(t, repo, turnID, "🍎") {
			t.Error("append must fail before a word is picked")
		}
		if err := repo.SetTurnWord(ctx, turnID, "w"); err != nil {
			t.Fatal(err)
		}
		// The same emoji twice: undo must take only the last one.
		for _, e := range []string{family, flag, family} {
			if !add(t, repo, turnID, e) {
				t.Fatalf("append %s refused", e)
			}
		}
		if add(t, repo, turnID, "🍎") {
			t.Error("append over the cap must fail")
		}
		for _, want := range []string{family + " " + flag + " ", family + " ", "", ""} {
			before := board(t, repo)
			changed, err := repo.UndoTurnHint(ctx, turnID)
			if err != nil {
				t.Fatal(err)
			}
			if changed != (before != want) {
				t.Errorf("undo on %q: changed = %v", before, changed)
			}
			if got := board(t, repo); got != want {
				t.Errorf("after undo: %q, want %q", got, want)
			}
		}
		add(t, repo, turnID, "🍎")
		add(t, repo, turnID, "🍎")
		for _, want := range []bool{true, false} {
			changed, err := repo.ClearTurnHint(ctx, turnID)
			if err != nil {
				t.Fatal(err)
			}
			if changed != want {
				t.Errorf("clear: changed = %v, want %v", changed, want)
			}
		}
		if got := board(t, repo); got != "" {
			t.Errorf("after clear: %q", got)
		}
	})

	t.Run("concurrent appends are all kept up to the cap", func(t *testing.T) {
		repo, turnID := setup(t)
		if err := repo.SetTurnWord(ctx, turnID, "w"); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		for range 10 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, err := repo.AppendTurnHint(ctx, turnID, "🍎", 3); err != nil {
					t.Error(err)
				}
			}()
		}
		wg.Wait()
		if got := board(t, repo); got != "🍎 🍎 🍎 " {
			t.Errorf("board = %q, want three", got)
		}
	})

	t.Run("one country flag at a time, also when sent together", func(t *testing.T) {
		repo, turnID := setup(t)
		if err := repo.SetTurnWord(ctx, turnID, "w"); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		for range 5 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, err := repo.AppendTurnHint(ctx, turnID, "🇹🇴", 20); err != nil {
					t.Error(err)
				}
			}()
		}
		wg.Wait()
		if got := board(t, repo); got != "🇹🇴 " {
			t.Errorf("board = %q, want one flag", got)
		}
		for _, e := range []string{"🏴‍☠️", "🏁", flag, "🔫"} {
			if ok, err := repo.AppendTurnHint(ctx, turnID, e, 20); err != nil || !ok {
				t.Errorf("%s next to a country flag: %v, %v", e, ok, err)
			}
		}
	})

	t.Run("an older turn cannot be edited", func(t *testing.T) {
		repo, oldTurn := setup(t)
		if err := repo.SetTurnWord(ctx, oldTurn, "w"); err != nil {
			t.Fatal(err)
		}
		addTurn(t, repo)
		if add(t, repo, oldTurn, "🍎") {
			t.Error("append to an older turn must fail")
		}
	})
}

func addTurn(t *testing.T, repo GameRepository) string {
	t.Helper()
	turn, err := repo.AddTurn(context.Background(), AddTurnParams{
		GameID: "g", TellerID: "teller", OptionA: "w", OptionB: "w", OptionC: "w",
	})
	if err != nil {
		t.Fatal(err)
	}
	return turn.ID
}
