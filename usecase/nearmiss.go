package usecase

import (
	"emojix/model"
	"slices"
	"strings"
	"unicode/utf8"
)

var commonWords = []string{"the", "a", "an", "of", "and", "in", "on", "to", "at", "for", "with", "is"}

func nearMiss(guess, word string) bool {
	g, w := withoutArticle(answerWords(guess)), withoutArticle(answerWords(word))
	if len(g) > len(w)+1 {
		return false
	}
	typed, answer := strings.Join(g, ""), strings.Join(w, "")
	return isTypo(typed, answer) || isShortTypo(typed, answer) || hasMostWords(g, w) || containsAnswer(guess, word)
}

const maxWordsAround = 3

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

const minLettersForTypoInLine = 7

func mentionsAnswer(text, word string) bool {
	if containsAnswer(text, word) {
		return true
	}
	words, w := answerWords(text), withoutArticle(answerWords(word))
	if utf8.RuneCountInString(strings.Join(w, "")) < minLettersForTypoInLine {
		return false
	}
	for i := range words {
		for n := max(1, len(w)-1); n <= len(w)+1 && i+n <= len(words); n++ {
			if isTypo(strings.Join(words[i:i+n], ""), strings.Join(w, "")) {
				return true
			}
		}
	}
	return false
}

func GivesAway(line, word string) bool {
	return mentionsAnswer(line, word) || (!tooManyWords(line, word) && nearMiss(line, word))
}

const (
	minLettersForOneTypo  = 5
	minLettersForTwoTypos = 9
)

func isTypo(guess, answer string) bool {
	n := utf8.RuneCountInString(answer)
	switch {
	case guess == "" || n < minLettersForOneTypo:
		return false
	case n < minLettersForTwoTypos:
		typed, _ := utf8.DecodeRuneInString(guess)
		first, _ := utf8.DecodeRuneInString(answer)
		return typed == first && typos(guess, answer) <= 1
	}
	return typos(guess, answer) <= 2
}

func isShortTypo(guess, answer string) bool {
	g, a := []rune(guess), []rune(answer)
	if len(a) != 3 && len(a) != 4 || typos(guess, answer) != 1 {
		return false
	}
	letterMissing := len(a) == 4 && len(g) == 3
	slices.Sort(g)
	slices.Sort(a)
	neighboursSwapped := slices.Equal(g, a)
	return letterMissing || neighboursSwapped
}

func typos(a, b string) int {
	x, y := []rune(a), []rune(b)
	var rowBeforeLast []int
	last := make([]int, len(y)+1)
	for j := range last {
		last[j] = j
	}
	for i := 1; i <= len(x); i++ {
		row := make([]int, len(y)+1)
		row[0] = i
		for j := 1; j <= len(y); j++ {
			added, dropped, changed := last[j]+1, row[j-1]+1, last[j-1]
			if x[i-1] != y[j-1] {
				changed++
			}
			row[j] = min(added, dropped, changed)
			if i > 1 && j > 1 && x[i-1] == y[j-2] && x[i-2] == y[j-1] {
				swapped := rowBeforeLast[j-2] + 1
				row[j] = min(row[j], swapped)
			}
		}
		rowBeforeLast, last = last, row
	}
	return last[len(y)]
}

func hasMostWords(guess, answer []string) bool {
	if len(answer) < 2 {
		return false
	}
	all, found := 0, 0
	for _, w := range answer {
		if slices.Contains(commonWords, w) {
			continue
		}
		all++
		if slices.ContainsFunc(guess, func(g string) bool { return g == w || isTypo(g, w) }) {
			found++
		}
	}
	return found > 0 && found*3 >= all*2
}
