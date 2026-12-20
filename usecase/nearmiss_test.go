package usecase

import "testing"

func TestNearMiss(t *testing.T) {
	for _, tc := range []struct {
		guess, word string
		want        bool
	}{
		// a small typo
		{"skyfal", "Skyfall", true},
		{"Skyfalls", "Skyfall", true},
		{"syfkall", "Skyfall", false},
		{"cinderela", "Cinderella", true},
		{"sinderela", "Cinderella", true},
		{"the lion kign", "The Lion King", true},
		{"terminator", "Terminator 2", true},
		{"washing mashine", "Washing Machine", true},
		// a short answer with a letter missing or two swapped
		{"the aid", "The Raid", true},
		{"rad", "The Raid", true},
		{"haet", "Heat", true},
		{"hte", "The", true},
		{"ca", "Car", false},
		// a different short word is not close
		{"said", "The Raid", false},
		{"cheat", "Heat", false},
		{"meat", "Heat", false},
		{"cat", "Car", false},
		{"house", "Mouse", false},
		{"it", "Up", false},
		// most of the words
		{"dark knight", "The Dark Knight Rises", true},
		{"gone seconds", "Gone in 60 Seconds", true},
		{"lord rings", "The Lord of the Rings", true},
		{"matrix reloaded", "The Matrix", true},
		{"lord of the flies", "The Lord of the Rings", false},
		{"of the", "The Lord of the Rings", false},
		{"hard", "Die Hard", false},
		{"die", "Die Hard", false},
		// a list of guesses in one is no guess
		{"alien-heat-skyfall-taken", "Skyfall", false},
		{"nonsense", "Skyfall", false},
		{"🔥", "Skyfall", false},
	} {
		if got := nearMiss(tc.guess, tc.word); got != tc.want {
			t.Errorf("nearMiss(%q, %q) = %v, want %v", tc.guess, tc.word, got, tc.want)
		}
	}
}

func TestMentionsAnswer(t *testing.T) {
	for _, tc := range []struct {
		text, word string
		want       bool
	}{
		{"is it skyfall?", "Skyfall", true},
		{"is it skyfal?", "Skyfall", true},
		{"maybe sky fal or so", "Skyfall", true},
		{"i think the lion kign", "The Lion King", true},
		{"is it a place", "Palace", false},
		{"is it a palace", "Palace", true},
		{"i would eat meat", "Heat", false},
		{"we need aid", "The Raid", false},
		{"that was hard to see", "Die Hard", false},
		{"i have no idea", "Skyfall", false},
	} {
		if got := mentionsAnswer(tc.text, tc.word); got != tc.want {
			t.Errorf("mentionsAnswer(%q, %q) = %v, want %v", tc.text, tc.word, got, tc.want)
		}
	}
}
