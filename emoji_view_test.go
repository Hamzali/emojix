package emojix

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"emojix/emoji"
	"emojix/model"
	"emojix/usecase"
)

func TestEmojiHTML(t *testing.T) {
	for text, want := range map[string]string{
		"🦁":     `<span class="emoji"><svg width="24" height="24" aria-hidden="true"><use href="` + spriteURL + `#e1f981"/></svg><span class="sr-only">🦁</span></span>`,
		"❤️":    `<span class="emoji"><svg width="24" height="24" aria-hidden="true"><use href="` + spriteURL + `#e2764"/></svg><span class="sr-only">❤️</span></span>`,
		"👋🏽":    "👋🏽",
		"<b>":   "&lt;b&gt;",
		"plain": "plain",
	} {
		if got := string(emojiHTML(text)); got != want {
			t.Errorf("%q: %s, want %s", text, got, want)
		}
	}
}

func TestEmojisOfTheGameAreDrawn(t *testing.T) {
	used := []string{}
	for _, r := range usecase.Reactions {
		used = append(used, r.Emoji)
	}
	files, _ := filepath.Glob("template/*.gohtml")
	for _, file := range files {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range regexp.MustCompile(`\{\{ ?emoji "([^"]+)"`).FindAllSubmatch(text, -1) {
			used = append(used, string(m[1]))
		}
	}
	if len(used) == len(usecase.Reactions) {
		t.Fatal("no emojis found in the templates")
	}
	for _, e := range used {
		if !emoji.Valid(e) {
			t.Errorf("%s is not in the sprite", e)
		}
	}
}

func TestRecapOfAnOldGameKeepsEmojisThatWereNeverDrawn(t *testing.T) {
	gs := model.GameState{TurnID: "t1", TurnEnded: true, Leaderboard: stillGuessing,
		Recap: model.TurnRecap{Word: "Spain", Hints: []string{"🇪🇸", "🦁"}}}
	wantOnPage(t, "recap", pageFor(t, gs), "<li>🇪🇸</li><li>"+string(emojiHTML("🦁"))+"</li>")
}
