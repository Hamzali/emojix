package usecase

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// foldedLetters maps accented Latin letters to their plain spelling. The
// standard library has no Unicode decomposition, so the common ones are listed.
var foldedLetters = func() map[rune]string {
	m := map[rune]string{}
	for plain, accented := range map[string]string{
		"a": "àáâãäåāăą", "c": "çćĉċč", "d": "ďđð", "e": "èéêëēĕėęě",
		"g": "ĝğġģ", "h": "ĥħ", "i": "ìíîïĩīĭįı", "j": "ĵ", "k": "ķ",
		"l": "ĺļľŀł", "n": "ñńņňŉ", "o": "òóôõöøōŏő", "r": "ŕŗř",
		"s": "śŝşšș", "t": "ţťŧț", "u": "ùúûüũūŭůűų", "w": "ŵ", "y": "ýÿŷ",
		"z": "źżž", "ss": "ß", "ae": "æ", "oe": "œ", "th": "þ",
	} {
		for _, r := range accented {
			m[r] = plain
		}
	}
	return m
}()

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
		r = unicode.ToLower(r)
		switch {
		case r == '&':
			flush()
			words = append(words, "and")
		case foldedLetters[r] != "":
			word.WriteString(foldedLetters[r])
		case unicode.IsLetter(r) || unicode.IsNumber(r):
			word.WriteRune(r)
		case unicode.Is(unicode.Variation_Selector, r) || (r >= 0x300 && r <= 0x36F):
			// emoji styling, or a Latin accent typed as a separate character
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

// AnswerMatches reports whether guess is clearly the same answer as word:
// case, accents, spacing, punctuation and a leading article don't matter.
func AnswerMatches(guess, word string) bool {
	g, w := answerWords(guess), answerWords(word)
	if len(g) == 0 || len(w) == 0 {
		return false
	}
	full, bare := strings.Join(w, ""), strings.Join(withoutArticle(w), "")
	for _, try := range []string{strings.Join(g, ""), strings.Join(withoutArticle(g), "")} {
		if try == full || try == bare {
			return true
		}
	}
	return false
}

// containsAnswer reports whether whole words of text spell out the answer. Words
// of text only join up where the answer has a space too, or around a single
// letter ("d i e", "ocean's"), so "he at home" does not contain "Heat".
func containsAnswer(text, word string) bool {
	answer := ""
	boundary := map[int]bool{}
	for _, w := range withoutArticle(answerWords(word)) {
		answer += w
		boundary[len(answer)] = true
	}
	if answer == "" {
		return false
	}
	single := func(w string) bool { return utf8.RuneCountInString(w) == 1 }
	words := answerWords(text)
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
