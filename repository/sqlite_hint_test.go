package repository

import (
	"context"
	"errors"
	"sync"
	"testing"
)

func TestTurnHint(t *testing.T) {
	ctx := context.Background()
	const family, flag = "👨‍👩‍👧", "🏴󠁧󠁢󠁳󠁣󠁴󠁿"

	setup := func(t *testing.T) (GameRepository, string) {
		t.Helper()
		db := newTestDB(t)
		seedGame(t, db)
		return NewGameRepository(db), "t1"
	}
	board := func(t *testing.T, repo GameRepository) string {
		t.Helper()
		return latestTurn(t, repo, "g1").EmojiHint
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
		if err := repo.SetTurnWord(ctx, turnID, "w1"); err != nil {
			t.Fatal(err)
		}
		sameEmojiTwice := []string{family, flag, family}
		for _, e := range sameEmojiTwice {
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
		if err := repo.SetTurnWord(ctx, turnID, "w1"); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		for range 10 {
			wg.Go(func() {
				if _, err := repo.AppendTurnHint(ctx, turnID, "🍎", 3); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		if got := board(t, repo); got != "🍎 🍎 🍎 " {
			t.Errorf("board = %q, want three", got)
		}
	})

	t.Run("one country flag at a time, also when sent together", func(t *testing.T) {
		repo, turnID := setup(t)
		if err := repo.SetTurnWord(ctx, turnID, "w1"); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		for range 5 {
			wg.Go(func() {
				if _, err := repo.AppendTurnHint(ctx, turnID, "🇹🇴", 20); err != nil {
					t.Error(err)
				}
			})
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

	t.Run("an ended turn cannot be edited", func(t *testing.T) {
		repo, turnID := setup(t)
		if err := errors.Join(repo.SetTurnWord(ctx, turnID, "w1"), repo.EndTurn(ctx, turnID)); err != nil {
			t.Fatal(err)
		}
		if add(t, repo, turnID, "🍎") {
			t.Error("append to an ended turn must fail")
		}
	})

	t.Run("an older turn cannot be edited", func(t *testing.T) {
		repo, oldTurn := setup(t)
		if err := repo.SetTurnWord(ctx, oldTurn, "w1"); err != nil {
			t.Fatal(err)
		}
		addTurn(t, repo, "g1", "u1")
		if add(t, repo, oldTurn, "🍎") {
			t.Error("append to an older turn must fail")
		}
	})
}
