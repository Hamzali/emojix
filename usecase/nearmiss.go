package usecase

import (
	"emojix/model"
	"slices"
	"strings"
	"unicode/utf8"
)

// smallWords say nothing about the answer when they are all a guess got right.
var smallWords = []string{"the", "a", "an", "of", "and", "in", "on", "to", "at", "for", "with", "is"}

// nearMiss reports whether a wrong guess deserves a "So close!": it is a small
// typo away from the answer, or has most of its words.
func nearMiss(guess, word string) bool {
	g, w := withoutArticle(answerWords(guess)), withoutArticle(answerWords(word))
	if len(g) > len(w)+1 {
		return false // several guesses in one, like "alien-heat-taken"
	}
	typed, answer := strings.Join(g, ""), strings.Join(w, "")
	return isTypo(typed, answer) || isShortTypo(typed, answer) || hasMostWords(g, w) || containsAnswer(guess, word)
}

// maxWordsAround is how many words may surround the answer for its author to be
// told. Allowing more would reward listing many titles in one line.
const maxWordsAround = 3

// judgeWrongGuess decides what the author of a wrong guess gets to know: the
// best it is for any name of the word.
func judgeWrongGuess(guess string, word model.Word) GuessResult {
	var results []GuessResult
	for _, name := range word.Answers() {
		results = append(results, judgeWrongName(guess, name))
	}
	for _, best := range []GuessResult{GuessWordy, GuessClose, GuessWrong} {
		if slices.Contains(results, best) {
			return best
		}
	}
	return GuessAsChat
}

func judgeWrongName(guess, word string) GuessResult {
	around := -len(withoutArticle(answerWords(word)))
	// "it's the" is one word here: no apostrophes, no articles.
	for _, w := range answerWords(strings.NewReplacer("'", "", "’", "").Replace(guess)) {
		if w != "the" && w != "a" && w != "an" {
			around++
		}
	}
	few, long := around <= maxWordsAround, tooManyWords(guess, word)
	switch {
	case few && containsAnswer(guess, word):
		return GuessWordy
	case few && mentionsAnswer(guess, word), !long && nearMiss(guess, word):
		return GuessClose
	case long:
		return GuessAsChat
	}
	return GuessWrong
}

// minTypoInLine is how many letters an answer needs before a typo of it counts
// inside a line. Shorter ones are a letter away from everyday words: "is it a
// place" while the answer is Palace, "hazır mısın" while it is Mısır.
const minTypoInLine = 7

// mentionsAnswer reports whether text has the answer, or a small typo of it, in it.
func mentionsAnswer(text, word string) bool {
	if containsAnswer(text, word) {
		return true
	}
	words, w := answerWords(text), withoutArticle(answerWords(word))
	if utf8.RuneCountInString(strings.Join(w, "")) < minTypoInLine {
		return false
	}
	for i := range words {
		// One word more or less: "sky fal", "washingmashine".
		for n := max(1, len(w)-1); n <= len(w)+1 && i+n <= len(words); n++ {
			if isTypo(strings.Join(words[i:i+n], ""), strings.Join(w, "")) {
				return true
			}
		}
	}
	return false
}

// GivesAway reports whether a line must not reach the players still guessing.
func GivesAway(line, word string) bool {
	return mentionsAnswer(line, word) || (!tooManyWords(line, word) && nearMiss(line, word))
}

// isTypo allows one mistake from 5 letters on and two from 9 on. Shorter words
// are a letter away from too many others, and so are those of up to 8 letters
// that begin differently ("house" for "mouse").
func isTypo(guess, answer string) bool {
	n := utf8.RuneCountInString(answer)
	if n < 5 || guess == "" {
		return false
	}
	if n < 9 {
		a, _ := utf8.DecodeRuneInString(guess)
		b, _ := utf8.DecodeRuneInString(answer)
		return a == b && typos(guess, answer) <= 1
	}
	return typos(guess, answer) <= 2
}

// isShortTypo is for answers of 3 or 4 letters: two neighbours swapped ("haet"),
// or one of 4 letters missing ("aid" for "Raid"). Changed or added letters make
// other words too often ("meat", "cheat"). Only for whole guesses: inside a
// sentence such short words are mostly meant as they are.
func isShortTypo(guess, answer string) bool {
	g, n := []rune(guess), utf8.RuneCountInString(answer)
	if n != 3 && n != 4 || typos(guess, answer) != 1 {
		return false
	}
	if len(g) != n {
		return n == 4 && len(g) == 3
	}
	a := []rune(answer)
	slices.Sort(g)
	slices.Sort(a)
	return slices.Equal(g, a) // the same letters, so one swap
}

// typos counts the letters to add, drop, change or swap with their neighbour to
// turn a into b.
func typos(a, b string) int {
	x, y := []rune(a), []rune(b)
	var before []int // the row before last
	last := make([]int, len(y)+1)
	for j := range last {
		last[j] = j
	}
	for i := 1; i <= len(x); i++ {
		row := make([]int, len(y)+1)
		row[0] = i
		for j := 1; j <= len(y); j++ {
			change := 1
			if x[i-1] == y[j-1] {
				change = 0
			}
			row[j] = min(last[j]+1, row[j-1]+1, last[j-1]+change)
			if i > 1 && j > 1 && x[i-1] == y[j-2] && x[i-2] == y[j-1] {
				row[j] = min(row[j], before[j-2]+1)
			}
		}
		before, last = last, row
	}
	return last[len(y)]
}

// hasMostWords reports whether guess has at least two thirds of the words of a
// longer answer, small words aside.
func hasMostWords(guess, answer []string) bool {
	if len(answer) < 2 {
		return false
	}
	all, found := 0, 0
	for _, w := range answer {
		if slices.Contains(smallWords, w) {
			continue
		}
		all++
		if slices.ContainsFunc(guess, func(g string) bool { return g == w || isTypo(g, w) }) {
			found++
		}
	}
	return found > 0 && found*3 >= all*2
}
