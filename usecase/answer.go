package usecase

import (
	"emojix/model"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// foldedLetters maps letters to how players type them without a special key.
// Letters that are just a base plus an accent are in unaccented.
var foldedLetters = func() map[rune]string {
	m := map[rune]string{}
	for plain, variants := range map[string]string{
		"d": "đð", "h": "ħ", "l": "ŀł", "n": "ŉ", "o": "ø", "t": "ŧ",
		"ss": "ß", "ae": "æ", "oe": "œ", "th": "þ",
		"σ": "ς", // ends a word, but not in capitals
		"ا": "أإآٱ", "و": "ؤ", "ي": "ىئی", "ك": "ک", "ه": "ة",
	} {
		for _, r := range variants {
			m[r] = plain
		}
	}
	return m
}()

// optionalMarks are written in school books and left out when typing: accents as
// separate characters, Hebrew and Arabic vowels, the Arabic stretch.
var optionalMarks = &unicode.RangeTable{R16: []unicode.Range16{
	{Lo: 0x0300, Hi: 0x036f, Stride: 1},
	{Lo: 0x0591, Hi: 0x05bd, Stride: 1},
	{Lo: 0x05bf, Hi: 0x05bf, Stride: 1},
	{Lo: 0x05c1, Hi: 0x05c2, Stride: 1},
	{Lo: 0x05c4, Hi: 0x05c5, Stride: 1},
	{Lo: 0x05c7, Hi: 0x05c7, Stride: 1},
	{Lo: 0x0640, Hi: 0x0640, Stride: 1},
	{Lo: 0x064b, Hi: 0x065f, Stride: 1},
	{Lo: 0x0670, Hi: 0x0670, Stride: 1},
}}

// foldRune lowers r and removes differences that depend on the keyboard only:
// full-width Latin, katakana for hiragana, accents that are part of the letter.
func foldRune(r rune) rune {
	switch {
	case r >= '！' && r <= '～':
		r -= '！' - '!'
	case r >= 'ァ' && r <= 'ヶ':
		r -= 'ァ' - 'ぁ'
	}
	r = unicode.ToLower(r)
	if base, ok := unaccented[r]; ok {
		return base
	}
	return r
}

// answerWords splits s into lower-case words without accents or punctuation.
func answerWords(s string) []string {
	var words []string
	var word strings.Builder
	flush := func() {
		if word.Len() > 0 {
			words = append(words, word.String())
			word.Reset()
		}
	}
	for _, r := range s {
		r = foldRune(r)
		switch {
		case r == '&':
			flush()
			words = append(words, "and")
		case foldedLetters[r] != "":
			word.WriteString(foldedLetters[r])
		case unicode.Is(unicode.Variation_Selector, r) || unicode.Is(optionalMarks, r):
			// says nothing about the word
		case unicode.IsLetter(r) || unicode.IsNumber(r):
			word.WriteRune(r)
		case unicode.IsMark(r) && word.Len() > 0:
			word.WriteRune(r) // vowel signs etc. are part of the word
		default:
			flush()
		}
	}
	flush()
	return words
}

// withoutArticle drops a leading the/a/an unless it is the whole answer.
func withoutArticle(words []string) []string {
	if len(words) > 1 && (words[0] == "the" || words[0] == "a" || words[0] == "an") {
		return words[1:]
	}
	return words
}

// withoutSmallWords drops articles and "my"/"your" everywhere, so "washing dishes"
// is "Washing the dishes". The last word stays: it is never one of those.
func withoutSmallWords(words []string) []string {
	kept := []string{}
	for i, w := range words {
		switch w {
		case "the", "a", "an", "my", "your":
			if i < len(words)-1 {
				continue
			}
		}
		kept = append(kept, w)
	}
	return kept
}

// numberForms returns word with its likely plurals and singulars: English, and
// Turkish -ler/-lar.
func numberForms(word string) []string {
	forms := []string{word, word + "s", word + "es", word + "ler", word + "lar"}
	if stem, ok := strings.CutSuffix(word, "y"); ok {
		forms = append(forms, stem+"ies")
	}
	for suffix, singular := range map[string]string{"s": "", "es": "", "ies": "y", "ler": "", "lar": ""} {
		stem, ok := strings.CutSuffix(word, suffix)
		if ok && utf8.RuneCountInString(stem) >= 3 && !strings.HasSuffix(word, "ss") {
			forms = append(forms, stem+singular)
		}
	}
	return forms
}

// answerSpellings returns the ways to say word, split into words.
func answerSpellings(word string) [][]string {
	full := answerWords(word)
	if len(full) == 0 {
		return nil
	}
	var spellings [][]string
	for _, words := range [][]string{full, withoutArticle(full), withoutSmallWords(full)} {
		last := len(words) - 1
		for _, form := range numberForms(words[last]) {
			spellings = append(spellings, append(slices.Clone(words[:last]), form))
		}
	}
	return spellings
}

// acceptedAnswers returns answerSpellings without spaces.
func acceptedAnswers(word string) []string {
	var accepted []string
	for _, words := range answerSpellings(word) {
		accepted = append(accepted, strings.Join(words, ""))
	}
	return accepted
}

// AnswerMatches reports whether guess is clearly the same answer as word: case,
// accents, spacing, punctuation, articles and plural or singular don't matter.
func AnswerMatches(guess, word string) bool {
	g, accepted := answerWords(guess), acceptedAnswers(word)
	for _, try := range [][]string{g, withoutArticle(g), withoutSmallWords(g)} {
		if slices.Contains(accepted, strings.Join(try, "")) {
			return true
		}
	}
	return false
}

// anyAnswer reports whether check, such as AnswerMatches or containsAnswer, holds
// for text and any name of word.
func anyAnswer(word model.Word, text string, check func(text, answer string) bool) bool {
	return slices.ContainsFunc(word.Answers(), func(answer string) bool { return check(text, answer) })
}

// unspaced reports whether s is in a script that is written without spaces, or
// (Korean) with endings attached to the word.
func unspaced(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool {
		return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul,
			unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar)
	})
}

// containsAnswer reports whether whole words of text spell out the answer.
func containsAnswer(text, word string) bool {
	said := answerWords(text)
	for _, answer := range answerSpellings(word) {
		if unspaced(answer[len(answer)-1]) {
			if strings.Contains(strings.Join(said, ""), strings.Join(answer, "")) {
				return true
			}
			continue
		}
		if containsWords(said, answer) || containsWords(withoutSmallWords(said), answer) {
			return true
		}
	}
	return false
}

// containsWords looks for answerWords in words. These only join up where the
// answer has a space too, or around a single letter ("d i e", "ocean's"), so
// "he at home" does not contain "Heat".
func containsWords(words, answerWords []string) bool {
	answer := ""
	boundary := map[int]bool{}
	for _, w := range answerWords {
		answer += w
		boundary[len(answer)] = true
	}
	single := func(w string) bool { return utf8.RuneCountInString(w) == 1 }
	for i := range words {
		run := ""
		for j := i; j < len(words); j++ {
			if j > i && !boundary[len(run)] && !single(words[j-1]) && !single(words[j]) {
				break
			}
			run += words[j]
			if run == answer {
				return true
			}
			if !strings.HasPrefix(answer, run) {
				break
			}
		}
	}
	return false
}

// maskWord hides every letter and digit of word behind a "*".
func maskWord(word string) string { return maskExcept(word, nil) }

// maskExcept is maskWord with some letters shown, given by their position among
// the letters and digits.
func maskExcept(word string, shown map[int]bool) string {
	var masked strings.Builder
	hidden := false // the previous character was masked
	letter := -1
	for _, r := range word {
		switch {
		case unicode.IsLetter(r) || unicode.IsNumber(r):
			letter++
			if hidden = !shown[letter]; hidden {
				masked.WriteByte('*')
			} else {
				masked.WriteRune(r)
			}
		case unicode.IsMark(r) && hidden:
			// part of the letter before it
		default:
			masked.WriteRune(r)
			hidden = false
		}
	}
	return masked.String()
}
