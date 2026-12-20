package emojix

import (
	"strings"
	"unicode"
)

var scriptsUnreadableInBoxes = []*unicode.RangeTable{
	unicode.Arabic, unicode.Hebrew, unicode.Syriac, unicode.Thaana, unicode.Nko,
	unicode.Devanagari, unicode.Bengali, unicode.Gurmukhi, unicode.Gujarati, unicode.Oriya,
	unicode.Tamil, unicode.Telugu, unicode.Kannada, unicode.Malayalam, unicode.Sinhala,
	unicode.Thai, unicode.Lao, unicode.Tibetan, unicode.Myanmar, unicode.Khmer,
}

func wordLetters(word string) []string {
	if strings.ContainsFunc(word, func(r rune) bool { return unicode.In(r, scriptsUnreadableInBoxes...) }) {
		return []string{word}
	}
	const zeroWidthJoiner = '\u200d'
	letters := []string{}
	afterJoiner := false
	for _, r := range word {
		attached := afterJoiner || unicode.IsMark(r) || r == zeroWidthJoiner
		if attached && len(letters) > 0 && letters[len(letters)-1] != " " {
			letters[len(letters)-1] += string(r)
		} else {
			letters = append(letters, string(r))
		}
		afterJoiner = r == zeroWidthJoiner
	}
	return letters
}
