package repository

import (
	"context"
	"slices"
	"testing"
)

func TestUserProfile(t *testing.T) {
	db := newTestDB(t)
	repo := NewUserRepository(db)
	ctx := context.Background()

	if err := repo.CreateOrUpdate(ctx, "u1", UserCreateOrUpdateParams{Nickname: "Çağrı", Avatar: "🦊"}); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateOrUpdate(ctx, "u1", UserCreateOrUpdateParams{Nickname: "Işık", Avatar: "🐸"}); err != nil {
		t.Fatal(err)
	}
	u, err := repo.FindByID(ctx, "u1")
	if err != nil || u.Nickname != "Işık" || u.Avatar != "🐸" {
		t.Fatalf("user = %+v, %v", u, err)
	}

	// Rows written without an avatar, like those from before the migration.
	mustExec := func(q string) {
		t.Helper()
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	mustExec("INSERT INTO users (id, nickname, created_at, updated_at) VALUES ('old', 'SillyCat', 1, 1)")
	if u, err := repo.FindByID(ctx, "old"); err != nil || u.Avatar != "🙂" {
		t.Errorf("old user avatar = %q, %v; want 🙂", u.Avatar, err)
	}

	mustExec("INSERT INTO games (id, created_at, updated_at) VALUES ('g1', 1, 1), ('g2', 1, 1), ('g3', 1, 1)")
	mustExec(`INSERT INTO players (game_id, player_id, state, joined_at) VALUES
		('g1', 'u1', 'active', 1), ('g2', 'u1', 'inactive', 1), ('g3', 'old', 'active', 1)`)
	ids, err := repo.ActiveGameIDs(ctx, "u1")
	if err != nil || !slices.Equal(ids, []string{"g1"}) {
		t.Errorf("ActiveGameIDs = %v, %v; want [g1]", ids, err)
	}
	players, err := NewGameRepository(db).GetPlayers(ctx, "g1")
	if err != nil || len(players) != 1 || players[0].Avatar != "🐸" {
		t.Errorf("players = %+v, %v", players, err)
	}
}
