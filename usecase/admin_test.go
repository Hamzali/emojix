package usecase_test

import (
	"database/sql"
	"emojix/model"
	"emojix/repository"
	"emojix/service/servicetest"
	"emojix/usecase"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

type adminDesk struct {
	t     *testing.T
	admin usecase.AdminUsecase
	game  usecase.EmojixUsecase
	clock *shiftedClock
	db    *sql.DB
}

func newAdminDesk(t *testing.T) *adminDesk {
	t.Helper()
	db := newDB(t)
	if _, err := db.Exec(`INSERT INTO word_lists (id, title, private) VALUES ('own', 'Own words', 1);
		INSERT INTO words (id, list_id, word, hint) VALUES ('ow', 'own', 'Secret', '');
		INSERT INTO users (id, nickname, created_at, updated_at) VALUES ('ann', 'Ann', 1, 1), ('bob', 'Bob', 1, 1)`); err != nil {
		t.Fatal(err)
	}
	clock := &shiftedClock{}
	words := repository.NewWordRepository(db)
	return &adminDesk{
		t:     t,
		admin: usecase.NewAdminUsecase("open sesame", words, repository.NewUnitOfWorkFactory(db), clock),
		game: usecase.NewEmojixUsecase(repository.NewUserRepository(db), repository.NewGameRepository(db), words,
			repository.NewUnitOfWorkFactory(db), &servicetest.MockGameNotifier{}, &servicetest.MockGameLoop{}, clock),
		clock: clock,
		db:    db,
	}
}

func (d *adminDesk) newList(title string, words int) model.WordList {
	d.t.Helper()
	list, err := d.admin.CreateList(ctx, title)
	if err != nil {
		d.t.Fatal(err)
	}
	var text []string
	for i := range words {
		text = append(text, fmt.Sprint("Word ", i))
	}
	if _, err := d.admin.AddWords(ctx, list.ID, text); err != nil {
		d.t.Fatal(err)
	}
	return list
}

func (d *adminDesk) offered() []string {
	d.t.Helper()
	lists, err := d.game.ListWordLists(ctx)
	if err != nil {
		d.t.Fatal(err)
	}
	var titles []string
	for _, l := range lists {
		titles = append(titles, l.Title)
	}
	return titles
}

func show(b bool) usecase.ListChange { hidden := !b; return usecase.ListChange{Hidden: &hidden} }

func hide(b bool) usecase.WordChange { return usecase.WordChange{Hidden: &b} }

func TestAdminPassword(t *testing.T) {
	d := newAdminDesk(t)
	if err := d.admin.CheckPassword("open sesame", "home"); err != nil {
		t.Errorf("right password: %v", err)
	}
	if err := d.admin.CheckPassword("open sesam", "home"); !errors.Is(err, usecase.ErrWrongPassword) {
		t.Errorf("wrong password: %v", err)
	}
	var err error
	for range 20 {
		if err = d.admin.CheckPassword("guess", "mallory"); errors.Is(err, usecase.ErrTooFast) {
			break
		}
	}
	if err := d.admin.CheckPassword("open sesame", "mallory"); !errors.Is(err, usecase.ErrTooFast) {
		t.Errorf("after many wrong guesses the right one is tried: %v", err)
	}
	if err := d.admin.CheckPassword("open sesame", "home"); err != nil {
		t.Errorf("someone else's guessing locks the admin out: %v", err)
	}
	d.clock.offset.Add(int64(time.Hour))
	if err := d.admin.CheckPassword("open sesame", "mallory"); err != nil {
		t.Errorf("an hour later: %v", err)
	}
}

func TestAdminToken(t *testing.T) {
	d := newAdminDesk(t)
	token := d.admin.Token()
	if !d.admin.ValidToken(token) {
		t.Error("a fresh token is refused")
	}
	other := usecase.NewAdminUsecase("another", nil, nil, d.clock)
	for name, bad := range map[string]string{
		"empty": "", "longer life": "9" + token, "no signature": strings.Split(token, ".")[0], "other password": other.Token(),
	} {
		if d.admin.ValidToken(bad) {
			t.Errorf("%s token is taken", name)
		}
	}
	d.clock.offset.Add(int64(8 * 24 * time.Hour))
	if d.admin.ValidToken(token) {
		t.Error("an old token is taken")
	}
}

func TestAdminList_IsOfferedOnceShownWithEnoughWords(t *testing.T) {
	d := newAdminDesk(t)
	list, err := d.admin.CreateList(ctx, "  Our   cousins ")
	if err != nil || list.Title != "Our cousins" || !list.Hidden {
		t.Fatalf("created %+v, %v", list, err)
	}
	words, err := d.admin.AddWords(ctx, list.ID, []string{" Ali  Baba ", "Zeynep", "Cem", "Defne", "Ece", "Fatma", "Gül", "Hale", "Ilgın"})
	if err != nil || len(words) != 9 || words[0].Word != "Ali Baba" {
		t.Fatalf("added %+v, %v", words, err)
	}
	if _, err := d.admin.UpdateList(ctx, list.ID, show(true)); !errors.As(err, new(usecase.ContentError)) {
		t.Errorf("shown with 9 words: %v", err)
	}
	if _, err := d.admin.AddWords(ctx, list.ID, []string{"Jale"}); err != nil {
		t.Fatal(err)
	}
	if list, err = d.admin.UpdateList(ctx, list.ID, show(true)); err != nil || list.Hidden || list.Words != 10 {
		t.Fatalf("shown: %+v, %v", list, err)
	}
	if !slices.Contains(d.offered(), "Our cousins") {
		t.Errorf("offered %v", d.offered())
	}
	if _, err := d.admin.UpdateWord(ctx, words[0].ID, hide(true)); !errors.As(err, new(usecase.ContentError)) {
		t.Errorf("hid the 10th word of a shown list: %v", err)
	}
	if _, err := d.admin.AddWords(ctx, list.ID, []string{"Kaan"}); err != nil {
		t.Fatal(err)
	}
	if w, err := d.admin.UpdateWord(ctx, words[0].ID, hide(true)); err != nil || !w.Hidden {
		t.Errorf("hid a word: %+v, %v", w, err)
	}
	if _, err := d.game.InitGame(ctx, "ann", list.ID); err != nil {
		t.Errorf("new game: %v", err)
	}
	if _, err := d.admin.UpdateList(ctx, list.ID, show(false)); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(d.offered(), "Our cousins") {
		t.Error("a hidden list is offered")
	}
	if _, err := d.game.InitGame(ctx, "bob", list.ID); !errors.Is(err, usecase.ErrUnknownList) {
		t.Errorf("new game on a hidden list: %v", err)
	}
}

func TestAdminWords_AreCheckedBeforeAnyIsStored(t *testing.T) {
	d := newAdminDesk(t)
	list := d.newList("Cousins", 2)
	tooMany := make([]string, usecase.MaxOwnWords+1)
	for i := range tooMany {
		tooMany[i] = fmt.Sprint("Name ", i)
	}
	for name, words := range map[string][]string{
		"none":             {},
		"an empty one":     {"Ali", "  "},
		"too long":         {strings.Repeat("ab ", 20)},
		"one letter":       {"A"},
		"in the list":      {"Ali", "word 1"},
		"twice":            {"Ali", "ALI"},
		"too many at once": tooMany,
	} {
		if _, err := d.admin.AddWords(ctx, list.ID, words); !errors.As(err, new(usecase.ContentError)) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, words, err := d.admin.List(ctx, list.ID); err != nil || len(words) != 2 {
		t.Errorf("words = %+v, %v", words, err)
	}
}

func TestAdminEdits(t *testing.T) {
	d := newAdminDesk(t)
	list := d.newList("Cousins", 2)
	_, words, err := d.admin.List(ctx, list.ID)
	if err != nil {
		t.Fatal(err)
	}
	rename := func(s string) usecase.WordChange { return usecase.WordChange{Word: &s} }
	if _, err := d.admin.UpdateWord(ctx, words[0].ID, rename("word 1")); !errors.As(err, new(usecase.ContentError)) {
		t.Errorf("renamed to the other word: %v", err)
	}
	if w, err := d.admin.UpdateWord(ctx, words[0].ID, rename(" WORD  0 ")); err != nil || w.Word != "WORD 0" {
		t.Errorf("renamed in capitals: %+v, %v", w, err)
	}
	title := func(s string) usecase.ListChange { return usecase.ListChange{Title: &s} }
	for _, bad := range []string{" ", strings.Repeat("x", usecase.MaxTitleLength+1)} {
		if _, err := d.admin.UpdateList(ctx, list.ID, title(bad)); !errors.As(err, new(usecase.ContentError)) {
			t.Errorf("title %q: %v", bad, err)
		}
	}
	if l, err := d.admin.UpdateList(ctx, list.ID, title("Kuzenler")); err != nil || l.Title != "Kuzenler" || !l.Hidden {
		t.Errorf("renamed list: %+v, %v", l, err)
	}
}

func TestAdmin_CannotReachPlayersOwnWords(t *testing.T) {
	d := newAdminDesk(t)
	if _, _, err := d.admin.List(ctx, "own"); !errors.Is(err, usecase.ErrListNotFound) {
		t.Errorf("open: %v", err)
	}
	if _, err := d.admin.AddWords(ctx, "own", []string{"Ali"}); !errors.Is(err, usecase.ErrListNotFound) {
		t.Errorf("add: %v", err)
	}
	if _, err := d.admin.UpdateWord(ctx, "ow", hide(true)); !errors.Is(err, usecase.ErrWordNotFound) {
		t.Errorf("hide: %v", err)
	}
	if _, err := d.admin.UpdateList(ctx, "nope", show(true)); !errors.Is(err, usecase.ErrListNotFound) {
		t.Errorf("unknown list: %v", err)
	}
	lists, err := d.admin.Lists(ctx)
	if err != nil || slices.ContainsFunc(lists, func(l model.WordList) bool { return l.ID == "own" }) {
		t.Errorf("lists = %+v, %v", lists, err)
	}
}

func TestAdminRename_IsANewWordSoOldTurnsKeepTheirs(t *testing.T) {
	d := newAdminDesk(t)
	list := d.newList("Animals", 1)
	if _, err := d.db.Exec("INSERT INTO words (id, list_id, word, hint, alternatives) VALUES ('dino', ?, 'Dinosaur', '🦖', 'Dino|T-Rex')", list.ID); err != nil {
		t.Fatal(err)
	}
	cat := "Cat"
	renamed, err := d.admin.UpdateWord(ctx, "dino", usecase.WordChange{Word: &cat})
	if err != nil || renamed.ID == "dino" || renamed.Word != "Cat" || len(renamed.Alternatives) != 0 || renamed.Hidden {
		t.Fatalf("renamed %+v, %v", renamed, err)
	}
	_, words, err := d.admin.List(ctx, list.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range words {
		switch w.ID {
		case "dino":
			if w.Word != "Dinosaur" || !w.Hidden {
				t.Errorf("the old word is %+v", w)
			}
		case renamed.ID:
			if len(w.Alternatives) != 0 {
				t.Errorf("Cat is still guessed as %v", w.Alternatives)
			}
		}
	}
	if len(words) != 3 {
		t.Errorf("words = %+v", words)
	}
	if same, err := d.admin.UpdateWord(ctx, renamed.ID, usecase.WordChange{Word: &cat, Hidden: new(bool)}); err != nil || same.ID != renamed.ID {
		t.Errorf("saving the same text made a new word: %+v, %v", same, err)
	}
}

func TestAdminDuplicates_AreTheAnswersTheGameTakesAsOne(t *testing.T) {
	d := newAdminDesk(t)
	if _, err := d.db.Exec(`INSERT INTO word_lists (id, title, mix_id) VALUES ('mix', 'Mix', NULL), ('sea', 'Sea', 'mix'), ('farm', 'Farm', 'mix');
		INSERT INTO words (id, list_id, word, hint, alternatives) VALUES ('t', 'sea', 'Sea turtle', '', ''), ('h', 'farm', 'Horse', '', 'Pony')`); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ list, word string }{{"sea", "Sea-turtle"}, {"farm", "sea turtle"}, {"farm", "pony"}} {
		if _, err := d.admin.AddWords(ctx, tc.list, []string{tc.word}); !errors.As(err, new(usecase.ContentError)) {
			t.Errorf("%s in %s: %v", tc.word, tc.list, err)
		}
	}
	if _, err := d.admin.AddWords(ctx, "mix", []string{"Whale"}); !errors.As(err, new(usecase.ContentError)) {
		t.Errorf("added straight to a mix: %v", err)
	}
	if _, err := d.admin.AddWords(ctx, "farm", []string{"Turtle"}); err != nil {
		t.Errorf("a different word: %v", err)
	}
}

func TestAdminDuplicates_AreOnlyWhatPlayersSee(t *testing.T) {
	d := newAdminDesk(t)
	if _, err := d.db.Exec(`INSERT INTO word_lists (id, title, mix_id, hidden) VALUES ('mix', 'Mix', NULL, 0), ('zoo', 'Zoo', 'mix', 0), ('old', 'Old', 'mix', 1);
		INSERT INTO words (id, list_id, word, hint, retired) VALUES ('lion', 'zoo', 'lion', '', 0), ('owl', 'old', 'Owl', '', 0), ('gnu', 'zoo', 'Gnu', '', 1)`); err != nil {
		t.Fatal(err)
	}
	rename := func(id, to string) (model.Word, error) {
		return d.admin.UpdateWord(ctx, id, usecase.WordChange{Word: &to})
	}
	lion, err := rename("lion", "Lion")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.admin.UpdateWord(ctx, "lion", hide(false)); !errors.As(err, new(usecase.ContentError)) {
		t.Errorf("the old lion is shown next to the new one: %v", err)
	}
	tiger, err := rename(lion.ID, "Tiger")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rename(tiger.ID, "Lion"); err != nil {
		t.Errorf("renamed back: %v", err)
	}
	if _, err := d.admin.AddWords(ctx, "zoo", []string{"Owl", "gnu"}); err != nil {
		t.Errorf("words players cannot see block new ones: %v", err)
	}
	if _, err := rename("gnu", "Wildebeest"); !errors.As(err, new(usecase.ContentError)) {
		t.Errorf("renamed a hidden word: %v", err)
	}
}
