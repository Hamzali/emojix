package usecase_test

import (
	"emojix/repository"
	"testing"
	"time"
)

func TestJoinGame_GivesAFreeAvatarUnlessChosen(t *testing.T) {
	tb := newTable(t, "Heat")
	avatar := func(id string) string {
		t.Helper()
		u, err := repository.NewUserRepository(tb.db).FindByID(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return u.Avatar
	}
	set := func(id, emoji string, after time.Duration) {
		t.Helper()
		if _, err := tb.db.Exec("UPDATE users SET avatar = ?, updated_at = created_at + ? WHERE id = ?", emoji, after.Microseconds(), id); err != nil {
			t.Fatal(err)
		}
	}
	set("ann", "🦊", 0)
	set("bob", "🐸", time.Second)
	set("cem", "🐼", 0)
	set("dan", "🦊", 0)
	set("eve", "🐸", time.Second)
	set("cem", "🐼", 0)
	if err := repository.NewUserRepository(tb.db).CreateOrUpdate(ctx, "fay", repository.UserCreateOrUpdateParams{Nickname: "fay", Avatar: "🐙"}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"fay", "dan", "eve"} {
		if err := tb.uc.JoinGame(ctx, tb.gameID, id); err != nil {
			t.Fatal(err)
		}
	}
	if got := avatar("dan"); got == "🦊" || got == "🐸" || got == "🐼" {
		t.Errorf("dan joined with %s, which is taken", got)
	}
	if got := avatar("eve"); got != "🐸" {
		t.Errorf("eve chose 🐸 and got %s", got)
	}
	if got := avatar("fay"); got != "🐙" {
		t.Errorf("fay's 🐙 was free and she got %s", got)
	}
	if got := avatar("ann"); got != "🦊" {
		t.Errorf("ann was there first and got %s", got)
	}
}
