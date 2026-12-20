package usecase_test

import (
	"emojix/repository"
	"emojix/usecase"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

const tenWords = "one, two, three, four, five, six, seven, eight, nine, ten"

func (g *endingGame) ownGame(text string) (listID string, words []string, err error) {
	g.t.Helper()
	game, err := g.uc.InitGameWithWords(ctx, "ann", text, 1, usecase.PaceNormal)
	if err != nil {
		return "", nil, err
	}
	g.id = game.ID
	offered, err := repository.NewWordRepository(g.db).GetWordsToOffer(ctx, game.ListID, game.ID)
	if err != nil {
		g.t.Fatal(err)
	}
	for _, w := range offered {
		words = append(words, w.Word)
	}
	slices.Sort(words)
	return game.ListID, words, nil
}

func TestOwnWords_AreCleaned(t *testing.T) {
	g := newEndingGame(t, 3, 1, "ann", "bob")
	for name, tc := range map[string]struct{ text, want string }{
		"lines, blanks and repeats": {"cat\r\n\r\n The  Cat \nCATS;" + tenWords, "cat"},
		"other commas":              {"猫、犬，قطة،" + tenWords, "قطة|犬|猫"},
		"a numbered list":           {"1. cat\n2. dog\n7. Cadde\n" + tenWords, "7. Cadde|cat|dog"},
		"bullets":                   {"- cat\n• dog\n" + tenWords, "cat|dog"},
		"hidden characters":         {"c\u202eat\x00\u200b, dog\xff, نمی\u200cدانم," + tenWords, "cat|dog|نمی\u200cدانم"},
		"blanks of the board":       {"M*A*S*H, snake_case," + tenWords, "M A S H|snake case"},
		"stacked marks":             {"c" + strings.Repeat("\u0301", 30) + "at," + tenWords, "c" + strings.Repeat("\u0301", 4) + "at"},
		"markup stays text":         {"<b>x</b>'," + tenWords, "<b>x</b>'"},
	} {
		_, words, err := g.ownGame(tc.text)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		words = slices.DeleteFunc(words, func(w string) bool { return slices.Contains(strings.Split(tenWords, ", "), w) })
		if got := strings.Join(words, "|"); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}

func TestOwnWords_SayWhatIsWrong(t *testing.T) {
	g := newEndingGame(t, 3, 1, "ann", "bob")
	many := make([]string, usecase.MaxOwnWords+1)
	for i := range many {
		many[i] = fmt.Sprint("word", i)
	}
	lists := g.count("SELECT COUNT(*) FROM word_lists")
	for text, want := range map[string]string{
		" \n, ":                   "Type at least 10 words first.",
		"cat":                     "That makes 1 different word. Add at least 9 more.",
		"cat, cats, the cat, dog": "That makes 2 different words. Add at least 8 more.",
		tenWords + ", 🐱":          "Nobody could guess “🐱”. Use at least 2 letters.",
		tenWords + ", A":          "Nobody could guess “A”. Use at least 2 letters.",
		strings.Repeat("ş", 41):   "“" + strings.Repeat("ş", 20) + "…” is too long. Keep each one to 40 characters.",
		strings.Repeat("ab", 13):  "“" + strings.Repeat("ab", 13) + "” does not fit on a phone. Keep it to 24 letters without a space.",
		"kedi köpek araba":        "Put a comma or a new line between your words.",
		"lion, " + strings.Repeat("cat dog ", 10): "Put a comma or a new line between your words.",
		strings.Join(many, "\n"):                  "That's more than 200 words. Take some out.",
	} {
		_, err := g.uc.InitGameWithWords(ctx, "ann", text, 1, usecase.PaceNormal)
		if fmt.Sprint(err) != want {
			t.Errorf("%.30q: %v, want %s", text, err, want)
		}
	}
	if _, err := g.uc.InitGameWithWords(ctx, "ann", tenWords, 4, usecase.PaceNormal); !errors.Is(err, usecase.ErrInvalidRounds) {
		t.Errorf("rounds: %v", err)
	}
	if n := g.count("SELECT COUNT(*) FROM word_lists"); n != lists {
		t.Errorf("%d lists were stored", n-lists)
	}
}

func TestOwnWords_BelongToTheGameAndItsRematch(t *testing.T) {
	g := newEndingGame(t, 3, 1, "ann", "bob")
	g.rejoin = time.Hour
	g.boot()
	listID, words, err := g.ownGame(tenWords)
	if err != nil || len(words) != 10 {
		t.Fatalf("words = %v, %v", words, err)
	}
	lists, err := g.uc.ListWordLists(ctx)
	if err != nil || len(lists) != 1 {
		t.Errorf("lobby offers %v, %v", lists, err)
	}
	if _, err := g.uc.InitGame(ctx, "bob", listID, 1, usecase.PaceNormal); !errors.Is(err, usecase.ErrUnknownList) {
		t.Errorf("someone else's words: %v, want ErrUnknownList", err)
	}

	g.join("bob")
	if err := g.uc.StartGame(ctx, g.id, "ann"); err != nil {
		t.Fatal(err)
	}
	played := []string{g.pick("ann")}
	g.endTurn()
	played = append(played, g.pick("bob"))
	g.endTurn()
	g.id, err = g.uc.PlayAgain(ctx, g.id, "ann")
	if err != nil {
		t.Fatal(err)
	}
	g.join("bob")
	for _, o := range g.state("ann").WordOptions {
		if !slices.Contains(words, o.Word) || slices.Contains(played, o.Word) {
			t.Errorf("rematch offers %q; list %v, played before %v", o.Word, words, played)
		}
	}
}
