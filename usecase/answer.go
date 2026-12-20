package usecase

import (
	"emojix/model"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

var foldedLetters = func() map[rune]string {
	m := map[rune]string{}
	for plain, variants := range map[string]string{
		"d": "đð", "h": "ħ", "l": "ŀł", "n": "ŉ", "o": "ø", "t": "ŧ",
		"ss": "ß", "ae": "æ", "oe": "œ", "th": "þ",
		"σ": "ς",
		"ا": "أإآٱ", "و": "ؤ", "ي": "ىئی", "ك": "ک", "ه": "ة",
	} {
		for _, r := range variants {
			m[r] = plain
		}
	}
	return m
}()

var (
	combiningAccents = &unicode.RangeTable{R16: []unicode.Range16{{Lo: 0x0300, Hi: 0x036f, Stride: 1}}}
	hebrewVowels     = &unicode.RangeTable{R16: []unicode.Range16{
		{Lo: 0x0591, Hi: 0x05bd, Stride: 1},
		{Lo: 0x05bf, Hi: 0x05bf, Stride: 1},
		{Lo: 0x05c1, Hi: 0x05c2, Stride: 1},
		{Lo: 0x05c4, Hi: 0x05c5, Stride: 1},
		{Lo: 0x05c7, Hi: 0x05c7, Stride: 1},
	}}
	arabicVowels = &unicode.RangeTable{R16: []unicode.Range16{
		{Lo: 0x064b, Hi: 0x065f, Stride: 1},
		{Lo: 0x0670, Hi: 0x0670, Stride: 1},
	}}
)

const arabicStretch = '\u0640'

func leftOutWhenTyping(r rune) bool {
	return r == arabicStretch || unicode.In(r, combiningAccents, hebrewVowels, arabicVowels, unicode.Variation_Selector)
}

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
		case leftOutWhenTyping(r):
		case unicode.IsLetter(r) || unicode.IsNumber(r):
			word.WriteRune(r)
		case unicode.IsMark(r) && word.Len() > 0:
			word.WriteRune(r)
		default:
			flush()
		}
	}
	flush()
	return words
}

func withoutArticle(words []string) []string {
	if len(words) > 1 && (words[0] == "the" || words[0] == "a" || words[0] == "an") {
		return words[1:]
	}
	return words
}

func withoutFillers(words []string) []string {
	kept := []string{}
	for i, w := range words {
		last := i == len(words)-1
		if last || !slices.Contains([]string{"the", "a", "an", "my", "your"}, w) {
			kept = append(kept, w)
		}
	}
	return kept
}

const minStemLetters = 3

func pluralsAndSingulars(word string) []string {
	forms := []string{word, word + "s", word + "es", word + "ler", word + "lar"}
	if stem, ok := strings.CutSuffix(word, "y"); ok {
		forms = append(forms, stem+"ies")
	}
	for suffix, singular := range map[string]string{"s": "", "es": "", "ies": "y", "ler": "", "lar": ""} {
		stem, ok := strings.CutSuffix(word, suffix)
		if ok && utf8.RuneCountInString(stem) >= minStemLetters && !strings.HasSuffix(word, "ss") {
			forms = append(forms, stem+singular)
		}
	}
	return forms
}

func answerSpellings(word string) [][]string {
	full := answerWords(word)
	if len(full) == 0 {
		return nil
	}
	var spellings [][]string
	for _, words := range [][]string{full, withoutArticle(full), withoutFillers(full)} {
		last := len(words) - 1
		for _, form := range pluralsAndSingulars(words[last]) {
			spellings = append(spellings, append(slices.Clone(words[:last]), form))
		}
	}
	return spellings
}

func acceptedAnswers(word string) []string {
	var accepted []string
	for _, words := range answerSpellings(word) {
		accepted = append(accepted, strings.Join(words, ""))
	}
	return accepted
}

func AnswerMatches(guess, word string) bool {
	g, accepted := answerWords(guess), acceptedAnswers(word)
	for _, try := range [][]string{g, withoutArticle(g), withoutFillers(g)} {
		if slices.Contains(accepted, strings.Join(try, "")) {
			return true
		}
	}
	return false
}

func anyAnswer(word model.Word, text string, check func(text, answer string) bool) bool {
	return slices.ContainsFunc(word.Answers(), func(answer string) bool { return check(text, answer) })
}

func unspaced(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool {
		return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul,
			unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar)
	})
}

func containsAnswer(text, word string) bool {
	said := answerWords(text)
	for _, answer := range answerSpellings(word) {
		if unspaced(answer[len(answer)-1]) {
			if strings.Contains(strings.Join(said, ""), strings.Join(answer, "")) {
				return true
			}
			continue
		}
		if containsWords(said, answer) || containsWords(withoutFillers(said), answer) {
			return true
		}
	}
	return false
}

func containsWords(words, answerParts []string) bool {
	answer := ""
	boundary := map[int]bool{}
	for _, w := range answerParts {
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

func maskWord(word string) string { return maskExcept(word, nil) }

func maskExcept(word string, shown map[int]bool) string {
	var masked strings.Builder
	previousHidden := false
	letter := -1
	for _, r := range word {
		isLetter := unicode.IsLetter(r) || unicode.IsNumber(r)
		if isLetter {
			letter++
		}
		hide := isLetter && !shown[letter] || unicode.IsMark(r) && previousHidden
		switch {
		case !hide:
			masked.WriteRune(r)
		case isLetter:
			masked.WriteByte('*')
		}
		previousHidden = hide
	}
	return masked.String()
}
