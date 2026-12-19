package repository

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

func TestGameEnding(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	seedList(t, db, "list-1", "Test List")
	if _, err := db.Exec("INSERT INTO words (id, list_id, word, hint) VALUES ('w', 'list-1', 'word', 'hint')"); err != nil {
		t.Fatal(err)
	}
	repo := NewGameRepository(db)
	newGame := func(rounds int) string {
		t.Helper()
		game, err := repo.Create(ctx, "list-1", rounds)
		if err != nil {
			t.Fatal(err)
		}
		return game.ID
	}
	id, next, other := newGame(3), newGame(3), newGame(3)

	for _, teller := range []string{"a", "b", "a"} {
		if _, err := repo.AddTurn(ctx, AddTurnParams{GameID: id, TellerID: teller, OptionA: "w", OptionB: "w", OptionC: "w"}); err != nil {
			t.Fatal(err)
		}
	}
	told, err := repo.CountTurnsByTeller(ctx, id)
	if err != nil || len(told) != 2 || told["a"] != 2 || told["b"] != 1 {
		t.Errorf("told = %v, %v", told, err)
	}

	turn, _ := repo.GetLatestTurn(ctx, id)
	if !turn.EndedAt.IsZero() {
		t.Error("a new turn has not ended")
	}
	if err := repo.EndTurn(ctx, turn.ID); err != nil {
		t.Fatal(err)
	}
	ended, _ := repo.GetLatestTurn(ctx, id)
	if ended.EndedAt.IsZero() {
		t.Error("EndTurn was not stored")
	}
	if err := repo.SetTurnWord(ctx, turn.ID, "w", ""); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("picking in an ended turn: %v, want sql.ErrNoRows", err)
	}

	if game, _ := repo.FindByID(ctx, id); game.Rounds != 3 || !game.FinishedAt.IsZero() || game.NextGameID != "" {
		t.Errorf("running game = %+v", game)
	}
	if err := repo.FinishGame(ctx, id); err != nil {
		t.Fatal(err)
	}
	if first, err := repo.SetNextGame(ctx, id, next); err != nil || !first {
		t.Errorf("first rematch: %v, %v", first, err)
	}
	if first, err := repo.SetNextGame(ctx, id, other); err != nil || first {
		t.Errorf("second rematch: %v, %v; want it refused", first, err)
	}
	if game, _ := repo.FindByID(ctx, id); game.FinishedAt.IsZero() || game.NextGameID != next {
		t.Errorf("finished game = %+v, want rematch %s", game, next)
	}
}
