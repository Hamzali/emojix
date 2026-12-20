package usecase

import (
	"context"
	"emojix/model"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Limits for the words players type for their own game.
const (
	MinOwnWords      = 10
	MaxOwnWords      = 200
	MaxOwnWordLength = 40

	// maxUnbroken letters without a space fit a line of a small phone.
	maxUnbroken = 24
)

// OwnWordsError says in words for the player what to fix in their list.
type OwnWordsError string

func (e OwnWordsError) Error() string { return string(e) }

// errNotSeparated is for a list typed with just spaces in it.
const errNotSeparated = OwnWordsError("Put a comma or a new line between your words.")

// InitGameWithWords creates a game that is played with the words in text.
func (e *emojixUsecase) InitGameWithWords(ctx context.Context, userID, text string, rounds int, pace string) (model.Game, error) {
	ctx = context.WithoutCancel(ctx) // see "Disconnects" in access.go
	if !slices.Contains(RoundOptions, rounds) {
		return model.Game{}, ErrInvalidRounds
	}
	if !validPace(pace) {
		return model.Game{}, ErrInvalidPace
	}
	words, err := parseOwnWords(text)
	if err != nil {
		return model.Game{}, err
	}
	// After the check, so that fixing a list costs nothing.
	if err := e.gameLimiter.allow(userID, e.clock.Now()); err != nil {
		return model.Game{}, err
	}

	uow, err := e.unitOfWorkFactory.New(ctx)
	if err != nil {
		return model.Game{}, err
	}
	defer uow.Rollback()
	listID, err := uow.WordRepository().CreatePrivateList(ctx, words)
	if err != nil {
		return model.Game{}, err
	}
	return e.createGame(ctx, uow, userID, listID, rounds, pace)
}

// wordSeparators are line ends, tabs, and the commas and semicolons of the
// scripts that have their own.
const wordSeparators = "\r\n\t,;،؛、，；"

// parseOwnWords splits text into words that can be shown and guessed, without
// repeats.
func parseOwnWords(text string) ([]string, error) {
	var words []string
	seen := map[string]bool{}
	position := 0
	for _, entry := range strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune(wordSeparators, r) }) {
		word := cleanOwnWord(entry)
		if word == "" {
			continue
		}
		position++
		word = withoutListMark(word, position)

		tooLong := utf8.RuneCountInString(word) > MaxOwnWordLength
		if tooLong && strings.Count(word, " ") >= 4 {
			return nil, errNotSeparated
		}
		if tooLong {
			return nil, OwnWordsError(fmt.Sprintf("“%s…” is too long. Keep each one to %d characters.", string([]rune(word)[:MaxOwnWordLength/2]), MaxOwnWordLength))
		}
		if slices.ContainsFunc(strings.Fields(word), func(part string) bool { return utf8.RuneCountInString(part) > maxUnbroken }) {
			return nil, OwnWordsError(fmt.Sprintf("“%s” does not fit on a phone. Keep it to %d letters without a space.", word, maxUnbroken))
		}
		key := strings.Join(answerWords(word), "")
		// A single letter is in every other chat line. In Chinese it is a word.
		if key == "" || (utf8.RuneCountInString(key) == 1 && !unspaced(key)) {
			return nil, OwnWordsError(fmt.Sprintf("Nobody could guess “%s”. Use at least 2 letters.", word))
		}
		if slices.ContainsFunc(acceptedAnswers(word), func(a string) bool { return seen[a] }) {
			continue
		}
		seen[key] = true
		if words = append(words, word); len(words) > MaxOwnWords {
			return nil, OwnWordsError(fmt.Sprintf("That's more than %d words. Take some out.", MaxOwnWords))
		}
	}
	if n := len(words); n == 0 {
		return nil, OwnWordsError(fmt.Sprintf("Type at least %d words first.", MinOwnWords))
	} else if position == 1 && strings.Contains(words[0], " ") {
		return nil, errNotSeparated
	} else if n < MinOwnWords {
		return nil, OwnWordsError(fmt.Sprintf("That makes %d different word%s. Add at least %d more.", n, plural(n), MinOwnWords-n))
	}
	return words, nil
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// cleanOwnWord drops what can't be seen, so it is safe to show and to type.
func cleanOwnWord(s string) string {
	marks := 0
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r), r == '*', r == '_': // the page draws these two as blanks
			marks = 0
			return ' '
		case strings.ContainsRune(joiners, r):
			return r
		case r == utf8.RuneError, !unicode.IsPrint(r), strings.ContainsRune(blankSymbols, r),
			unicode.In(r, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector):
			return -1
		case unicode.IsMark(r):
			if marks++; marks > maxStackedMarks {
				return -1
			}
			return r
		}
		marks = 0
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

// withoutListMark drops the bullet or number of a list pasted from elsewhere.
// Only the right number goes, so "7. Cadde" stays what it is.
func withoutListMark(word string, position int) string {
	for _, mark := range []string{"-", "–", "—", "•", "·", fmt.Sprintf("%d.", position), fmt.Sprintf("%d)", position)} {
		if rest, ok := strings.CutPrefix(word, mark+" "); ok {
			return rest
		}
	}
	return word
}
