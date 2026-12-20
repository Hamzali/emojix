package main

import (
	"emojix/model"
	"emojix/repository"
	"emojix/service"
	"emojix/usecase"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode"
)

var familyLists = []string{"animals", "food", "house", "jobs", "doing", "places", "tales"}

func seededWords(t *testing.T) map[string][]model.Word {
	t.Helper()
	path := filepath.Join(t.TempDir(), "new.db")
	if err := withMigrator(path, upAndSeed); err != nil {
		t.Fatal(err)
	}
	db, err := repository.InitSqliteDB(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	repo := repository.NewWordRepository(db)
	lists, err := repo.GetLists(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	words := map[string][]model.Word{}
	ids := []string{}
	for _, list := range lists {
		ids = append(ids, list.ID)
		offered, err := repo.GetWordsToOffer(t.Context(), list.ID, "no-game")
		if err != nil {
			t.Fatal(err)
		}
		words[list.ID] = offered
	}
	want := append(append([]string{"family"}, familyLists...), "turkish", "action", "got", "hp", "scifi")
	if !slices.Equal(ids, want) {
		t.Errorf("lists = %v, want %v", ids, want)
	}
	return words
}

func TestFamilyLists(t *testing.T) {
	words := seededWords(t)
	var all []model.Word
	for _, id := range familyLists {
		if n := len(words[id]); n < 50 || n > 70 {
			t.Errorf("%s has %d words", id, n)
		}
		all = append(all, words[id]...)
	}
	for i, w := range all {
		for _, other := range all[:i] {
			for _, pair := range [][2]model.Word{{w, other}, {other, w}} {
				for _, name := range pair[0].Answers() {
					if usecase.AnswerMatches(pair[1].Word, name) {
						t.Errorf("%q is %q in another list", name, pair[1].Word)
					}
				}
			}
		}
		typed := strings.NewReplacer("'", "", "-", " ", "The ", "", "the ", "").Replace(w.Word)
		for _, guess := range []string{strings.ToLower(typed), strings.ToUpper(typed) + " ", strings.ReplaceAll(typed, " ", "")} {
			if !usecase.AnswerMatches(guess, w.Word) {
				t.Errorf("%q is not accepted for %q", guess, w.Word)
			}
		}
	}
	if mix := words["family"]; len(mix) != len(all) {
		t.Errorf("the mix has %d words, its lists %d", len(mix), len(all))
	}
}

func TestTurkishList(t *testing.T) {
	words := seededWords(t)["turkish"]
	if len(words) < 120 {
		t.Errorf("%d words", len(words))
	}
	noTurkishKeys := strings.NewReplacer("ç", "c", "ğ", "g", "ı", "i", "ö", "o", "ş", "s", "ü", "u")
	for i, w := range words {
		for _, name := range w.Answers() {
			for _, other := range words[:i] {
				for _, otherName := range other.Answers() {
					if usecase.AnswerMatches(name, otherName) || usecase.AnswerMatches(otherName, name) {
						t.Errorf("%q of %q is also %q", name, w.Word, other.Word)
					}
				}
			}
			lower := strings.ToLowerSpecial(unicode.TurkishCase, name)
			for _, guess := range []string{
				lower, strings.ToUpperSpecial(unicode.TurkishCase, name),
				noTurkishKeys.Replace(lower), strings.ToUpper(noTurkishKeys.Replace(lower)),
				strings.ReplaceAll(lower, " ", ""),
			} {
				if !usecase.AnswerMatches(guess, name) {
					t.Errorf("%q is not accepted for %q", guess, name)
				}
			}
		}
	}
}

func TestNoAnswerHoldsBackSmallTalk(t *testing.T) {
	words := seededWords(t)
	lines := []string{
		"hi everyone, are you ready? ok let's go", "nobody knows this one lol", "ask her, she is good at this",
		"who wants ice in their drink? coffee or water or tea", "can you drive me home after dinner",
		"haha that was so hard", "I have no idea, give me a hint please", "nice one mum, well done dad",
		"wait, my phone is slow", "come on, time is running out", "it's a kind of food? or an animal?",
		"is it a movie or a person or a place", "what is this game", "I love you all, good night", "bye, see you tomorrow at school or work",
		"selam herkese, hazır mısınız? hadi başlayalım", "çok zor bu ya, ipucu ver lütfen", "bilmiyorum, bu ne demek",
		"bir hayvan mı, yemek mi, yer mi, kişi mi, film mi", "iki kelime, ilki kolay", "aferin anne, bravo baba", "saat kaç oldu, süre bitiyor",
		"çay isteyen var mı? su da var", "bekle telefonum dondu", "yarın okul var, iyi geceler", "aynı şeyi yazdım, yine olmadı", "hemen geliyorum, kapı çaldı",
		"çok güzel oldu, eline sağlık", "ben de aynısını diyecektim haha", "sıra kimde, sen mi anlatıyorsun",
		"hazır mısın", "iyi misin dede", "hala bilemedim", "beraber oynayalım", "biraz düşün", "durun bi dakika", "yalan söyleme",
		"asla bulamam", "bunu daha önce yaptık", "sahip çık ona",
		"two words, first one is easy", "good morning my dear, how is the weather", "the baby is crying, be right back",
	}
	for list, ws := range words {
		for _, w := range ws {
			for _, line := range lines {
				for _, name := range w.Answers() {
					if usecase.GivesAway(line, name) {
						t.Errorf("%s: %q holds back %q", list, name, line)
					}
				}
			}
		}
	}
}

func TestRetiredWordsAreKeptForOldGamesButNotOffered(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	if err := withMigrator(path, func(m *repository.Migrator) error { return m.UpCmd() }); err != nil {
		t.Fatal(err)
	}
	db, err := repository.InitSqliteDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`
		INSERT INTO word_lists (id, title) VALUES ('got', 'Game of Thrones');
		INSERT INTO words (id, list_id, word, hint) VALUES ('g48', 'got', 'Ice', ''), ('g26', 'got', 'Iron Throne', '');
		DELETE FROM migrations WHERE name = '1768100000_family_words.sql';
		DROP INDEX idx_games_next_game;
		ALTER TABLE words DROP COLUMN retired;
		ALTER TABLE words DROP COLUMN alternatives;
		ALTER TABLE word_lists DROP COLUMN private;
		ALTER TABLE word_lists DROP COLUMN mix_id;
		ALTER TABLE word_lists DROP COLUMN position;`); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := withMigrator(path, upAndSeed); err != nil {
			t.Fatal(err)
		}
	}
	repo := repository.NewWordRepository(db)
	if w, err := repo.FindByID(t.Context(), "g48"); err != nil || w.Word != "Ice" {
		t.Errorf("old turns lost their word: %v, %v", w, err)
	}
	offered, err := repo.GetWordsToOffer(t.Context(), "got", "g")
	if err != nil || len(offered) != 51 {
		t.Errorf("%d words offered, %v", len(offered), err)
	}
	for _, w := range offered {
		if w.ID == "g48" {
			t.Error("a retired word is offered")
		}
	}
}

func TestAdminChangesToSeededContent_SurviveARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "family.db")
	if err := withMigrator(path, upAndSeed); err != nil {
		t.Fatal(err)
	}
	db, err := repository.InitSqliteDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	words := repository.NewWordRepository(db)
	admin := usecase.NewAdminUsecase("pw", words, repository.NewUnitOfWorkFactory(db), service.NewRealClock())
	title, yes, word := "Bang Bang", true, "Die Hard 2"
	if _, err := admin.UpdateList(t.Context(), "action", usecase.ListChange{Title: &title, Hidden: &yes}); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.UpdateWord(t.Context(), "a01", usecase.WordChange{Word: &word}); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.UpdateWord(t.Context(), "a02", usecase.WordChange{Hidden: &yes}); err != nil {
		t.Fatal(err)
	}

	if err := withMigrator(path, upAndSeed); err != nil {
		t.Fatal(err)
	}
	list, kept, err := admin.List(t.Context(), "action")
	if err != nil || list.Title != title || !list.Hidden {
		t.Errorf("list = %+v, %v", list, err)
	}
	renamed := false
	for _, w := range kept {
		renamed = renamed || w.Word == word && !w.Hidden
		if (w.ID == "a01" || w.ID == "a02") && !w.Hidden {
			t.Errorf("shown again after a restart: %+v", w)
		}
	}
	if !renamed {
		t.Errorf("the rename is lost after a restart: %+v", kept)
	}
}
