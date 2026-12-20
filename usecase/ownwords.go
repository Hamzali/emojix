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

const (
	MinOwnWords      = 10
	MaxOwnWords      = 200
	MaxOwnWordLength = 40

	maxLettersWithoutSpace = 24
)

type OwnWordsError string

func (e OwnWordsError) Error() string { return string(e) }

const errNotSeparated = OwnWordsError("Put a comma or a new line between your words.")

func (e *emojixUsecase) InitGameWithWords(ctx context.Context, userID, text string, rounds int, pace string) (model.Game, error) {
	ctx = context.WithoutCancel(ctx)
	if err := checkLength(rounds, pace); err != nil {
		return model.Game{}, err
	}
	words, err := parseOwnWords(text)
	if err != nil {
		return model.Game{}, err
	}
	if err := e.newGameLimiter.allow(userID, e.clock.Now()); err != nil {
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

const wordSeparators = "\r\n\t,;،؛、，；"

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

		if utf8.RuneCountInString(word) > MaxOwnWordLength && strings.Count(word, " ") >= 4 {
			return nil, errNotSeparated
		}
		if err := checkWord(word); err != nil {
			return nil, OwnWordsError(err.Error())
		}
		key := strings.Join(answerWords(word), "")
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

func checkWord(word string) error {
	if utf8.RuneCountInString(word) > MaxOwnWordLength {
		return fmt.Errorf("“%s…” is too long. Keep each one to %d characters.", string([]rune(word)[:MaxOwnWordLength/2]), MaxOwnWordLength)
	}
	if slices.ContainsFunc(strings.Fields(word), func(part string) bool { return utf8.RuneCountInString(part) > maxLettersWithoutSpace }) {
		return fmt.Errorf("“%s” does not fit on a phone. Keep it to %d letters without a space.", word, maxLettersWithoutSpace)
	}
	key := strings.Join(answerWords(word), "")
	wholeWordInOneSign := unspaced(key)
	if key == "" || (utf8.RuneCountInString(key) == 1 && !wholeWordInOneSign) {
		return fmt.Errorf("Nobody could guess “%s”. Use at least 2 letters.", word)
	}
	return nil
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

const maskSigns = "*_"

func cleanOwnWord(s string) string {
	marks := 0
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r), strings.ContainsRune(maskSigns, r):
			marks = 0
			return ' '
		case strings.ContainsRune(joiners, r):
			return r
		case r == utf8.RuneError, isInvisible(r):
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

func withoutListMark(word string, position int) string {
	for _, mark := range []string{"-", "–", "—", "•", "·", fmt.Sprintf("%d.", position), fmt.Sprintf("%d)", position)} {
		if rest, ok := strings.CutPrefix(word, mark+" "); ok {
			return rest
		}
	}
	return word
}
