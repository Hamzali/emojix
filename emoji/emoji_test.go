package emoji

import (
	"maps"
	"os"
	"regexp"
	"slices"
	"testing"
)

func TestValid(t *testing.T) {
	for name, s := range map[string]string{
		"simple":             "🔫",
		"variation selector": "❤️",
		"joined":             "🏴‍☠️",
	} {
		if !Valid(s) {
			t.Errorf("%s: %q should be valid", name, s)
		}
	}

	for name, s := range map[string]string{
		"empty":                  "",
		"text":                   "gun",
		"digit":                  "2",
		"keycap":                 "2️⃣",
		"country flag":           "🇹🇷",
		"letter button":          "🆒",
		"word arrow":             "🔝",
		"two emoji":              "🍎🍌",
		"emoji and text":         "🔥a",
		"surrounding space":      " 🔥",
		"skin tone":              "👋🏽",
		"lone joiner":            "\u200d",
		"symbol of the sprite":   "e1f981",
		"no variation selector":  "❤",
		"stray variation select": "🔥\uFE0F",
	} {
		if Valid(s) {
			t.Errorf("%s: %q should be rejected", name, s)
		}
	}
}

func TestListHasExactlyTheDrawnEmojis(t *testing.T) {
	sprite, err := os.ReadFile("../static/asset/emojis.svg")
	if err != nil {
		t.Fatal(err)
	}
	drawn := []string{}
	for _, m := range regexp.MustCompile(`<symbol id="([^"]+)"`).FindAllSubmatch(sprite, -1) {
		drawn = append(drawn, string(m[1]))
	}
	slices.Sort(drawn)
	if listed := slices.Sorted(maps.Values(symbols)); !slices.Equal(drawn, listed) {
		t.Errorf("run go generate ./emoji: the sprite has %d emojis, emoji.json has %d\nsprite: %v\nlist:   %v", len(drawn), len(listed), drawn, listed)
	}
}
