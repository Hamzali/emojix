package usecase_test

import (
	"context"
	"emojix/repository"
	"testing"
	"time"
)

// Everyone at the table starts with the same avatar.
func TestJoinGame_GivesAFreeAvatarUnlessChosen(t *testing.T) {
	ctx, tb := context.Background(), newTable(t, "Heat")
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
	for _, id := range []string{"dan", "eve"} {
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
	if got := avatar("ann"); got != "🦊" {
		t.Errorf("ann was there first and got %s", got)
	}
}
