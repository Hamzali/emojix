package usecase

import "testing"

func TestAnswerMatches(t *testing.T) {
	for _, tc := range []struct {
		guess, word string
		want        bool
	}{
		{"Die Hard ", "Die Hard", true},
		{"  die   hard", "Die Hard", true},
		{"diehard", "Die Hard", true},
		{"spider man", "Spider-Man", true},
		{"schindlers list!", "Schindler's List", true},
		{"amelie", "Amélie", true},
		{"ame\u0301lie", "Amélie", true},
		{"İSTANBUL", "istanbul", true},
		{"matrix", "The Matrix", true},
		{"the gladiator", "Gladiator", true},
		{"ateam", "The A-Team", true},
		{"a team", "The A-Team", true},
		{"tom and jerry", "Tom & Jerry", true},
		{"the", "The Matrix", false},
		{"terminator", "Terminator 2", false},
		{"heat 2", "Heat", false},
		{"theheat", "Heat", false},
		// plural and singular, articles inside
		{"cats", "Cat", true},
		{"pancake", "Pancakes", true},
		{"cherries", "Cherry", true},
		{"köpekler", "Köpek", true},
		{"washing dishes", "Washing the dishes", true},
		{"losing my keys", "Losing your keys", true},
		{"wi fi password", "Wi-Fi password", true},
		{"hen", "Hens and chicks", false},
		{"as", "Ass", false},
		// other languages
		{"ışık", "Işık", true},
		{"IŞIK", "Işık", true},
		{"isik", "Işık", true},
		{"çay bardagı", "Çay bardağı", true},
		{"strasse", "Straße", true},
		{"pho bo", "Phở bò", true},
		{"елка", "Ёлка", true},
		{"йога", "и\u0306ога", true},
		{"ΣΟΦΟΣ", "σοφός", true},
		{"كتاب", "كِتَاب", true},
		{"احمد", "أحمد", true},
		{"שלום", "שָׁלוֹם", true},
		{"ねこ", "ネコ", true},
		{"ｃａｔ", "cat", true},
		{"नमस्ते", "नमस्ते", true},
		{"नमक", "नमस्ते", false},
		{"猫", "犬", false},
		{"", "", false},
		{" ", "Heat", false},
		{"?!", "...", false},
		{"❤️", "Heat", false},
	} {
		if got := AnswerMatches(tc.guess, tc.word); got != tc.want {
			t.Errorf("AnswerMatches(%q, %q) = %v, want %v", tc.guess, tc.word, got, tc.want)
		}
	}
}

func TestContainsAnswer(t *testing.T) {
	for _, tc := range []struct {
		text, word string
		want       bool
	}{
		{"is it die hard?", "Die Hard", true},
		{"DIE-HARD!!", "Die Hard", true},
		{"d i e h a r d", "Die Hard", true},
		{"die\u200bhard", "Die Hard", true},
		{"it's matrix", "The Matrix", true},
		{"ocean's eleven", "Oceans Eleven", true},
		{"oceans eleven", "Ocean's Eleven", true},
		{"heat's on", "Heat", true},
		{"he at home", "Heat", false},
		{"i love cats", "Cat", true},
		{"i was washing dishes", "Washing the dishes", true},
		{"H E A T", "Heat", true},
		{"これは猫ですか", "猫", true},
		{"고양이는 어때", "고양이", true},
		{"แมวไหม", "แมว", true},
		{"kedi mi?", "Kedi", true},
		{"he said die, hard luck", "Die Hard", true},
		{"die hardest", "Die Hard", false},
		{"cheating", "Heat", false},
		{"that was hard", "Die Hard", false},
		{"🔥🔥", "Heat", false},
		{"anything", "...", false},
	} {
		if got := containsAnswer(tc.text, tc.word); got != tc.want {
			t.Errorf("containsAnswer(%q, %q) = %v, want %v", tc.text, tc.word, got, tc.want)
		}
	}
}

func TestMaskWord(t *testing.T) {
	for word, want := range map[string]string{
		"Amélie":       "******",
		"Ame\u0301lie": "******",
		"Terminator 2": "********** *",
		"Spider-Man":   "******-***",
		"Çığ":          "***",
		"Hi 👋":         "** 👋",
	} {
		if got := maskWord(word); got != want {
			t.Errorf("maskWord(%q) = %q, want %q", word, got, want)
		}
	}
}
