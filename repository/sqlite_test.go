package repository

import (
	"context"
	"database/sql"
	"emojix/model"
	"errors"
	"os"
	"slices"
	"testing"
	"time"
)

func newMemoryDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := InitSqliteDB(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	return db
}

func applyRealMigrations(t *testing.T, db *sql.DB) {
	t.Helper()
	migrator, err := NewSQLiteMigrator(db, os.DirFS("../database"))
	if err != nil {
		t.Fatal(err)
	}
	if err := migrator.UpCmd(); err != nil {
		t.Fatal(err)
	}
}

func newTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db := newMemoryDB(t)
	applyRealMigrations(t, db)
	return db
}

func exec(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatal(err)
	}
}

func seedGame(t *testing.T, db *sql.DB) {
	t.Helper()
	exec(t, db, `
		INSERT INTO users (id, nickname, created_at, updated_at) VALUES ('u1', 'Ada', 1, 1), ('u2', 'Bo', 1, 1);
		INSERT INTO word_lists (id, title) VALUES ('l1', 'List');
		INSERT INTO words (id, list_id, word, hint) VALUES ('w1', 'l1', 'one', ''), ('w2', 'l1', 'two', '');
		INSERT INTO games (id, list_id, created_at, updated_at) VALUES ('g1', 'l1', 1, 1);
		INSERT INTO game_turns (id, game_id, teller_id, option_a, option_b, option_c, created_at) VALUES ('t1', 'g1', 'u1', '', '', '', 1)`)
}

func addTurn(t *testing.T, repo GameRepository, gameID, tellerID string) model.GameTurn {
	t.Helper()
	turn, err := repo.AddTurn(t.Context(), AddTurnParams{GameID: gameID, TellerID: tellerID, OptionA: "w1", OptionB: "w2", OptionC: "w1"})
	if err != nil {
		t.Fatal(err)
	}
	return turn
}

func latestTurn(t *testing.T, repo GameRepository, gameID string) model.GameTurn {
	t.Helper()
	turn, err := repo.GetLatestTurn(t.Context(), gameID)
	if err != nil {
		t.Fatal(err)
	}
	return turn
}

func TestOrphanRowsAreRefused(t *testing.T) {
	db := newTestDB(t)
	for table, insert := range map[string]string{
		"players":     "INSERT INTO players (game_id, player_id, state, joined_at) VALUES ('none', 'none', 'active', 0)",
		"game_turns":  "INSERT INTO game_turns (id, game_id, word_id, teller_id, option_a, option_b, option_c, created_at) VALUES ('t', 'none', 'none', 't', 'a', 'b', 'c', 0)",
		"messages":    "INSERT INTO messages (id, game_id, player_id, turn_id, content, created_at) VALUES ('m', 'none', 'none', 'none', 'c', 0)",
		"game_scores": "INSERT INTO game_scores (game_id, player_id, message_id, turn_id, score, created_at) VALUES ('none', 'none', 'none', 'none', 0, 0)",
	} {
		if _, err := db.Exec(insert); err == nil {
			t.Errorf("%s accepted a row that points at nothing", table)
		}
	}
}

func TestUserProfile(t *testing.T) {
	db := newTestDB(t)
	repo, ctx := NewUserRepository(db), t.Context()
	save := func(nickname, avatar string) model.User {
		t.Helper()
		if err := repo.CreateOrUpdate(ctx, "u1", UserCreateOrUpdateParams{Nickname: nickname, Avatar: avatar}); err != nil {
			t.Fatal(err)
		}
		u, err := repo.FindByID(ctx, "u1")
		if err != nil || u.ID != "u1" || u.Nickname != nickname || u.Avatar != avatar {
			t.Fatalf("user = %+v, %v", u, err)
		}
		return u
	}
	created := save("Çağrı", "🦊")
	time.Sleep(time.Millisecond)
	updated := save("Işık", "🐸")
	if !updated.CreatedAt.Equal(created.CreatedAt) || !updated.UpdatedAt.After(created.UpdatedAt) {
		t.Errorf("created %v, updated %v; before the change %v, %v", updated.CreatedAt, updated.UpdatedAt, created.CreatedAt, created.UpdatedAt)
	}

	exec(t, db, "INSERT INTO users (id, nickname, created_at, updated_at) VALUES ('old', 'SillyCat', 1, 1)")
	if u, err := repo.FindByID(ctx, "old"); err != nil || u.Avatar != "🙂" {
		t.Errorf("user from before avatars has %q, %v; want 🙂", u.Avatar, err)
	}
	if _, err := repo.FindByID(ctx, "nobody"); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("unknown user: %v", err)
	}
}

func TestFreeAvatarIsOnlyForThoseWhoNeverSavedAProfile(t *testing.T) {
	db := newTestDB(t)
	users, games, ctx := NewUserRepository(db), NewGameRepository(db), t.Context()
	avatarAfter := func(avatar string) string {
		t.Helper()
		if err := games.SetFreeAvatar(ctx, "u1", avatar); err != nil {
			t.Fatal(err)
		}
		u, err := users.FindByID(ctx, "u1")
		if err != nil {
			t.Fatal(err)
		}
		return u.Avatar
	}
	if err := users.CreateOrUpdate(ctx, "u1", UserCreateOrUpdateParams{Nickname: "RandomName", Avatar: "🦊"}); err != nil {
		t.Fatal(err)
	}
	for _, free := range []string{"🐸", "🐼"} {
		if got := avatarAfter(free); got != free {
			t.Errorf("avatar = %s, want %s", got, free)
		}
	}
	time.Sleep(time.Millisecond)
	if err := users.CreateOrUpdate(ctx, "u1", UserCreateOrUpdateParams{Nickname: "Ada", Avatar: "🦁"}); err != nil {
		t.Fatal(err)
	}
	if got := avatarAfter("🐸"); got != "🦁" {
		t.Errorf("the chosen avatar was replaced with %s", got)
	}
}

func TestPlayers(t *testing.T) {
	db := newTestDB(t)
	seedGame(t, db)
	exec(t, db, "INSERT INTO games (id, created_at, updated_at) VALUES ('g2', 1, 1)")
	repo, ctx, start := NewGameRepository(db), t.Context(), time.Now().Truncate(time.Microsecond)
	for _, seat := range [][2]string{{"g1", "u2"}, {"g1", "u1"}, {"g2", "u1"}} {
		if err := repo.AddPlayer(ctx, seat[0], seat[1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(repo.SetPlayerState(ctx, "g1", "u1", model.InactivePlayerState), repo.SetRoundsMissed(ctx, "g1", "u1", 2)); err != nil {
		t.Fatal(err)
	}
	players, err := repo.GetPlayers(ctx, "g1")
	if err != nil || len(players) != 2 {
		t.Fatalf("players = %+v, %v", players, err)
	}
	for i, want := range []model.Player{
		{ID: "u2", Nickname: "Bo", Avatar: "🙂", State: model.ActivePlayerState},
		{ID: "u1", Nickname: "Ada", Avatar: "🙂", State: model.InactivePlayerState, RoundsMissed: 2},
	} {
		if players[i].JoinedAt.Before(start) {
			t.Errorf("%s joined at %v", want.ID, players[i].JoinedAt)
		}
		want.JoinedAt = players[i].JoinedAt
		if players[i] != want {
			t.Errorf("player %d = %+v, want %+v", i, players[i], want)
		}
	}
	ids, err := NewUserRepository(db).GameIDs(ctx, "u1")
	if err != nil || !slices.Equal(slices.Sorted(slices.Values(ids)), []string{"g1", "g2"}) {
		t.Errorf("games of u1 = %v, %v", ids, err)
	}
}

func TestSentLinesAreStoredOnce(t *testing.T) {
	db := newTestDB(t)
	seedGame(t, db)
	repo, ctx := NewGameRepository(db), model.WithLineID(t.Context(), "line")
	first, err := repo.SendMessage(ctx, "g1", "t1", "u1", "hi")
	if err != nil || first.ID != "line" {
		t.Fatalf("line = %+v, %v", first, err)
	}
	if _, err := repo.SendMessage(ctx, "g1", "t1", "u1", "hi"); !errors.Is(err, ErrLineStored) {
		t.Errorf("the same line again: %v, want ErrLineStored", err)
	}
	second, err := repo.SendMessage(ctx, "g1", "t1", "u2", "hi")
	if err != nil || second.ID == "line" || second.ID == "" {
		t.Errorf("an id somebody else used already: %+v, %v", second, err)
	}
	stored, err := repo.GetMessages(ctx, "g1")
	if err != nil || !slices.Equal(stored, []model.Message{first, second}) {
		t.Errorf("stored %+v, %v; want %+v and %+v", stored, err, first, second)
	}
}

func TestGetMessages_OldestFirst(t *testing.T) {
	db := newTestDB(t)
	seedGame(t, db)
	exec(t, db, `INSERT INTO messages (id, game_id, turn_id, player_id, content, created_at) VALUES
		('3', 'g1', 't1', 'u1', 'last', 30),
		('2', 'g1', 't1', 'u1', 'first', 10),
		('1', 'g1', 't1', 'u1', 'same time but later', 10)`)
	msgs, err := NewGameRepository(db).GetMessages(t.Context(), "g1")
	if err != nil {
		t.Fatal(err)
	}
	ids := ""
	for _, m := range msgs {
		ids += m.ID
	}
	if ids != "213" {
		t.Errorf("order = %s, want 213", ids)
	}
}

func TestTurns(t *testing.T) {
	db := newTestDB(t)
	seedGame(t, db)
	repo, ctx := NewGameRepository(db), t.Context()
	game, err := repo.Create(ctx, "l1", 2, "fast")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.GetLatestTurn(ctx, game.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("latest turn of a game without turns: %v", err)
	}

	told := addTurn(t, repo, game.ID, "u1")
	if err := errors.Join(repo.SetTurnWord(ctx, told.ID, "w2"), repo.AutoPickWord(ctx, told.ID, "w1")); err != nil {
		t.Fatal(err)
	}
	got := latestTurn(t, repo, game.ID)
	if got.WordID != "w2" || got.AutoPicked || got.StartedAt.IsZero() || !got.EndedAt.IsZero() {
		t.Errorf("picked turn = %+v, want the first pick", got)
	}
	if err := repo.EndTurn(ctx, told.ID); err != nil {
		t.Fatal(err)
	}
	told = latestTurn(t, repo, game.ID)
	if told.EndedAt.IsZero() {
		t.Error("EndTurn was not stored")
	}

	skipped := addTurn(t, repo, game.ID, "u2")
	got = latestTurn(t, repo, game.ID)
	want := model.GameTurn{ID: skipped.ID, GameID: game.ID, Pace: "fast", TellerID: "u2", OptionA: "w1", OptionB: "w2", OptionC: "w1", CreatedAt: got.CreatedAt}
	if got != want || got.CreatedAt.Before(told.CreatedAt) {
		t.Errorf("new turn = %+v, want %+v", got, want)
	}

	before, err := repo.GetTurnBefore(ctx, got)
	if err != nil || before.ID != told.ID || before.GameID != game.ID || before.Word != "two" || before.WordID != "w2" ||
		!before.StartedAt.Equal(told.StartedAt) || !before.EndedAt.Equal(told.EndedAt) {
		t.Errorf("turn before = %+v, %v; want %+v", before, err, told)
	}
	if _, err := repo.GetTurnBefore(ctx, told); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("turn before the first: %v", err)
	}
	last := addTurn(t, repo, game.ID, "u1")
	if before, err := repo.GetTurnBefore(ctx, last); err != nil || before.ID != skipped.ID || before.Word != "" {
		t.Errorf("turn without a word = %+v, %v", before, err)
	}
	if err := repo.AutoPickWord(ctx, last.ID, "w1"); err != nil {
		t.Fatal(err)
	}
	if got := latestTurn(t, repo, game.ID); got.WordID != "w1" || !got.AutoPicked {
		t.Errorf("auto-picked turn = %+v", got)
	}

	played, err := repo.GetPlayedTurns(ctx, game.ID)
	if err != nil || len(played) != 2 || played[0].Word != "two" || played[1].Word != "one" {
		t.Errorf("played turns = %+v, %v; want those with a word, oldest first", played, err)
	}
	byTeller, err := repo.CountTurnsByTeller(ctx, game.ID)
	if err != nil || len(byTeller) != 2 || byTeller["u1"] != 2 || byTeller["u2"] != 1 {
		t.Errorf("turns by teller = %v, %v", byTeller, err)
	}
}

func TestScores(t *testing.T) {
	db := newTestDB(t)
	seedGame(t, db)
	repo, ctx := NewGameRepository(db), t.Context()
	line, err := repo.SendMessage(ctx, "g1", "t1", "u1", "one")
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.AddScore(ctx, "g1", "u1", line.ID, "t1", 10); err != nil {
		t.Fatal(err)
	}
	scores, err := repo.GetScores(ctx, "g1")
	if err != nil || len(scores) != 1 || scores[0].CreatedAt.Before(line.CreatedAt) {
		t.Fatalf("scores = %+v, %v", scores, err)
	}
	want := model.Score{GameID: "g1", PlayerID: "u1", MessageID: line.ID, TurnID: "t1", Score: 10, CreatedAt: scores[0].CreatedAt}
	if scores[0] != want {
		t.Errorf("score = %+v, want %+v", scores[0], want)
	}
}

func TestGameFromStartToRematch(t *testing.T) {
	db := newTestDB(t)
	seedGame(t, db)
	repo, ctx := NewGameRepository(db), t.Context()
	newGame := func() model.Game {
		t.Helper()
		game, err := repo.Create(ctx, "l1", 3, "fast")
		if err != nil {
			t.Fatal(err)
		}
		return game
	}
	stored := func(id string) model.Game {
		t.Helper()
		game, err := repo.FindByID(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return game
	}
	created, next, tooLate := newGame(), newGame(), newGame()
	game := stored(created.ID)
	now := created.CreatedAt.Truncate(time.Microsecond)
	if want := (model.Game{ID: created.ID, ListID: "l1", Rounds: 3, Pace: "fast", CreatedAt: now, UpdatedAt: now}); game != want {
		t.Errorf("new game = %+v, want %+v", game, want)
	}
	if err := errors.Join(repo.StartGame(ctx, game.ID), repo.FinishGame(ctx, game.ID)); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		id    string
		first bool
	}{{next.ID, true}, {tooLate.ID, false}} {
		if first, err := repo.SetNextGame(ctx, game.ID, tc.id); err != nil || first != tc.first {
			t.Errorf("rematch linked: %v, %v; want %v", first, err, tc.first)
		}
	}
	finished := stored(game.ID)
	if finished.StartedAt.IsZero() || finished.FinishedAt.IsZero() || finished.NextGameID != next.ID {
		t.Errorf("finished game = %+v, want rematch %s", finished, next.ID)
	}
	if err := errors.Join(repo.StartGame(ctx, game.ID), repo.FinishGame(ctx, game.ID)); err != nil {
		t.Fatal(err)
	}
	if again := stored(game.ID); again != finished {
		t.Errorf("starting and finishing again changed %+v to %+v", finished, again)
	}
}

func TestRollbackDiscardsChanges(t *testing.T) {
	db := newTestDB(t)
	seedGame(t, db)
	uow, err := NewUnitOfWorkFactory(db).New(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	game, err := uow.GameRepository().Create(t.Context(), "l1", 2, "normal")
	if err != nil {
		t.Fatal(err)
	}
	listID, err := uow.WordRepository().CreatePrivateList(t.Context(), []string{"Our cat"})
	if err != nil {
		t.Fatal(err)
	}
	if err := uow.Rollback(); err != nil {
		t.Fatal(err)
	}
	if _, err := NewGameRepository(db).FindByID(t.Context(), game.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("game after rollback: %v", err)
	}
	if _, err := NewWordRepository(db).FindByID(t.Context(), listID+"-0"); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("word after rollback: %v", err)
	}
}
