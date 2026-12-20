package emojix

import (
	"strings"
	"unicode"
)

// joinedScripts change the shape of a letter by its neighbours, or run from
// right to left: a box per letter would make them unreadable.
var joinedScripts = []*unicode.RangeTable{
	unicode.Arabic, unicode.Hebrew, unicode.Syriac, unicode.Thaana, unicode.Nko,
	unicode.Devanagari, unicode.Bengali, unicode.Gurmukhi, unicode.Gujarati, unicode.Oriya,
	unicode.Tamil, unicode.Telugu, unicode.Kannada, unicode.Malayalam, unicode.Sinhala,
	unicode.Thai, unicode.Lao, unicode.Tibetan, unicode.Myanmar, unicode.Khmer,
}

// wordLetters splits word into what the page shows in a box each.
func wordLetters(word string) []string {
	if strings.ContainsFunc(word, func(r rune) bool { return unicode.In(r, joinedScripts...) }) {
		return []string{word}
	}
	letters := []string{}
	joined := false // the previous character was a zero-width joiner
	for _, r := range word {
		attached := joined || unicode.IsMark(r) || r == '\u200d'
		if attached && len(letters) > 0 && letters[len(letters)-1] != " " {
			letters[len(letters)-1] += string(r)
		} else {
			letters = append(letters, string(r))
		}
		joined = r == '\u200d'
	}
	return letters
}
