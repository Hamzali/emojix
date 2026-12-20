package usecase

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"emojix/model"
	"emojix/repository"
	"emojix/service"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MaxTitleLength = 40
	AdminTokenLife = 7 * 24 * time.Hour

	wrongPasswordBurst    = 10
	wrongPasswordInterval = 5 * time.Second
)

var (
	ErrWrongPassword = errors.New("wrong admin password")
	ErrListNotFound  = errors.New("no such word list")
	ErrWordNotFound  = errors.New("no such word")
)

type ContentError string

func (e ContentError) Error() string { return string(e) }

type ListChange struct {
	Title  *string
	Hidden *bool
}

type WordChange struct {
	Word   *string
	Hidden *bool
}

type AdminUsecase interface {
	CheckPassword(password, client string) error
	Token() string
	ValidToken(token string) bool

	Lists(ctx context.Context) ([]model.WordList, error)
	List(ctx context.Context, id string) (model.WordList, []model.Word, error)
	CreateList(ctx context.Context, title string) (model.WordList, error)
	UpdateList(ctx context.Context, id string, change ListChange) (model.WordList, error)
	AddWords(ctx context.Context, listID string, words []string) ([]model.Word, error)
	UpdateWord(ctx context.Context, id string, change WordChange) (model.Word, error)
}

type adminUsecase struct {
	password [sha256.Size]byte
	words    repository.WordRepository
	uows     repository.UnitOfWorkFactory
	clock    service.Clock
	guesses  rateLimiter
}

func NewAdminUsecase(password string, words repository.WordRepository, uows repository.UnitOfWorkFactory, clock service.Clock) AdminUsecase {
	return &adminUsecase{
		password: sha256.Sum256([]byte(password)),
		words:    words,
		uows:     uows,
		clock:    clock,
		guesses:  rateLimiter{burst: wrongPasswordBurst, interval: wrongPasswordInterval},
	}
}

func (a *adminUsecase) CheckPassword(password, client string) error {
	now := a.clock.Now()
	if a.guesses.full(client, now) {
		return ErrTooFast
	}
	given := sha256.Sum256([]byte(password))
	if subtle.ConstantTimeCompare(given[:], a.password[:]) == 1 {
		return nil
	}
	if err := a.guesses.allow(client, now); err != nil {
		return err
	}
	return ErrWrongPassword
}

func (a *adminUsecase) sign(expiry string) string {
	mac := hmac.New(sha256.New, a.password[:])
	mac.Write([]byte("admin:" + expiry))
	return hex.EncodeToString(mac.Sum(nil))
}

func (a *adminUsecase) Token() string {
	expiry := strconv.FormatInt(a.clock.Now().Add(AdminTokenLife).Unix(), 10)
	return expiry + "." + a.sign(expiry)
}

func (a *adminUsecase) ValidToken(token string) bool {
	expiry, signature, ok := strings.Cut(token, ".")
	if !ok || !hmac.Equal([]byte(signature), []byte(a.sign(expiry))) {
		return false
	}
	until, err := strconv.ParseInt(expiry, 10, 64)
	return err == nil && a.clock.Now().Before(time.Unix(until, 0))
}

func (a *adminUsecase) Lists(ctx context.Context) ([]model.WordList, error) {
	return a.words.AllLists(ctx)
}

func findList(ctx context.Context, words repository.WordRepository, id string) (model.WordList, error) {
	list, err := words.FindList(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return list, ErrListNotFound
	}
	return list, err
}

func (a *adminUsecase) List(ctx context.Context, id string) (model.WordList, []model.Word, error) {
	list, err := findList(ctx, a.words, id)
	if err != nil {
		return list, nil, err
	}
	words, err := a.words.ListWords(ctx, id)
	return list, words, err
}

func cleanTitle(title string) (string, error) {
	title = cleanOwnWord(title)
	if title == "" {
		return "", ContentError("Give the list a name.")
	}
	if utf8.RuneCountInString(title) > MaxTitleLength {
		return "", ContentError(fmt.Sprintf("Keep the name to %d characters.", MaxTitleLength))
	}
	return title, nil
}

func (a *adminUsecase) CreateList(ctx context.Context, title string) (model.WordList, error) {
	title, err := cleanTitle(title)
	if err != nil {
		return model.WordList{}, err
	}
	id, err := a.words.CreateList(context.WithoutCancel(ctx), title)
	if err != nil {
		return model.WordList{}, err
	}
	return findList(ctx, a.words, id)
}

func (a *adminUsecase) change(ctx context.Context, fn func(repository.WordRepository) error) error {
	uow, err := a.uows.New(context.WithoutCancel(ctx))
	if err != nil {
		return err
	}
	defer uow.Rollback()
	if err := fn(uow.WordRepository()); err != nil {
		return err
	}
	return uow.Commit()
}

func stillPlayable(ctx context.Context, words repository.WordRepository, list model.WordList) error {
	for _, id := range []string{list.ID, list.MixID} {
		if id == "" {
			continue
		}
		l, err := words.FindList(ctx, id)
		if err != nil {
			return err
		}
		if !l.Hidden && l.Words < MinOwnWords {
			return ContentError(fmt.Sprintf("“%s” needs at least %d words to be shown, it would have %d. Add words or hide the list.", l.Title, MinOwnWords, l.Words))
		}
	}
	return nil
}

func (a *adminUsecase) UpdateList(ctx context.Context, id string, change ListChange) (list model.WordList, err error) {
	err = a.change(ctx, func(words repository.WordRepository) error {
		if list, err = findList(ctx, words, id); err != nil {
			return err
		}
		if change.Title != nil {
			if list.Title, err = cleanTitle(*change.Title); err != nil {
				return err
			}
		}
		if change.Hidden != nil {
			list.Hidden = *change.Hidden
		}
		if err := words.UpdateList(ctx, id, list.Title, list.Hidden); err != nil {
			return err
		}
		if err := stillPlayable(ctx, words, list); err != nil {
			return err
		}
		list, err = words.FindList(ctx, id)
		return err
	})
	return list, err
}

func cleanWord(word string) (string, error) {
	word = cleanOwnWord(word)
	if word == "" {
		return "", ContentError("One of the words is empty.")
	}
	if err := checkWord(word); err != nil {
		return "", ContentError(err.Error())
	}
	return word, nil
}

type answers map[string]string

func (taken answers) add(w model.Word, listTitle string) {
	for _, name := range w.Answers() {
		for _, a := range acceptedAnswers(name) {
			taken[a] = fmt.Sprintf("“%s” (%s)", w.Word, listTitle)
		}
	}
}

func (taken answers) check(word string) error {
	for _, a := range acceptedAnswers(word) {
		if other, ok := taken[a]; ok {
			return ContentError(fmt.Sprintf("“%s” is there already as %s.", word, other))
		}
	}
	return nil
}

func takenAnswers(ctx context.Context, words repository.WordRepository, list model.WordList, exceptID string) (answers, error) {
	lists, err := words.AllLists(ctx)
	if err != nil {
		return nil, err
	}
	mix := cmp.Or(list.MixID, list.ID)
	taken := answers{}
	for _, l := range lists {
		if l.ID != list.ID && (list.MixID == "" || l.MixID != mix || l.Hidden) {
			continue
		}
		listWords, err := words.ListWords(ctx, l.ID)
		if err != nil {
			return nil, err
		}
		for _, w := range listWords {
			if w.ID != exceptID && !w.Hidden {
				taken.add(w, l.Title)
			}
		}
	}
	return taken, nil
}

func hasMembers(ctx context.Context, words repository.WordRepository, listID string) (bool, error) {
	lists, err := words.AllLists(ctx)
	return slices.ContainsFunc(lists, func(l model.WordList) bool { return l.MixID == listID }), err
}

func (a *adminUsecase) AddWords(ctx context.Context, listID string, given []string) (added []model.Word, err error) {
	if len(given) == 0 {
		return nil, ContentError("Type at least one word.")
	}
	if len(given) > MaxOwnWords {
		return nil, ContentError(fmt.Sprintf("That's more than %d words. Add them in parts.", MaxOwnWords))
	}
	err = a.change(ctx, func(words repository.WordRepository) error {
		list, err := findList(ctx, words, listID)
		if err != nil {
			return err
		}
		mix, err := hasMembers(ctx, words, listID)
		if err != nil {
			return err
		}
		if mix {
			return ContentError(fmt.Sprintf("“%s” takes its words from its lists. Add them to one of those.", list.Title))
		}
		taken, err := takenAnswers(ctx, words, list, "")
		if err != nil {
			return err
		}
		texts := make([]string, 0, len(given))
		for _, g := range given {
			word, err := cleanWord(g)
			if err != nil {
				return err
			}
			if err := taken.check(word); err != nil {
				return err
			}
			taken.add(model.Word{Word: word}, list.Title)
			texts = append(texts, word)
		}
		ids, err := words.AddWords(ctx, listID, texts)
		for i, id := range ids {
			added = append(added, model.Word{ID: id, ListID: listID, Word: texts[i]})
		}
		return err
	})
	return added, err
}

func (a *adminUsecase) UpdateWord(ctx context.Context, id string, change WordChange) (word model.Word, err error) {
	err = a.change(ctx, func(words repository.WordRepository) error {
		word, err = words.FindByID(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrWordNotFound
		}
		if err != nil {
			return err
		}
		list, err := findList(ctx, words, word.ListID)
		if errors.Is(err, ErrListNotFound) {
			return ErrWordNotFound
		}
		if err != nil {
			return err
		}
		hiding := change.Hidden != nil && *change.Hidden && !word.Hidden
		showing := change.Hidden != nil && !*change.Hidden && word.Hidden
		if change.Hidden != nil {
			word.Hidden = *change.Hidden
		}
		text := word.Word
		if change.Word != nil {
			if text, err = cleanWord(*change.Word); err != nil {
				return err
			}
		}
		if text != word.Word && word.Hidden {
			return ContentError(fmt.Sprintf("“%s” is hidden. Show it first, then rename it.", word.Word))
		}
		if showing && text == word.Word {
			taken, err := takenAnswers(ctx, words, list, id)
			if err != nil {
				return err
			}
			if err := taken.check(text); err != nil {
				return err
			}
		}
		if text == word.Word {
			if err := words.UpdateWord(ctx, id, word.Word, word.Hidden); err != nil {
				return err
			}
		} else if word, err = renameWord(ctx, words, list, word, text); err != nil {
			return err
		}
		if !hiding {
			return nil
		}
		return stillPlayable(ctx, words, list)
	})
	return word, err
}

func renameWord(ctx context.Context, words repository.WordRepository, list model.WordList, old model.Word, text string) (model.Word, error) {
	taken, err := takenAnswers(ctx, words, list, old.ID)
	if err != nil {
		return old, err
	}
	if err := taken.check(text); err != nil {
		return old, err
	}
	if err := words.UpdateWord(ctx, old.ID, old.Word, true); err != nil {
		return old, err
	}
	ids, err := words.AddWords(ctx, list.ID, []string{text})
	if err != nil {
		return old, err
	}
	renamed := model.Word{ID: ids[0], ListID: list.ID, Word: text, Hidden: old.Hidden}
	return renamed, words.UpdateWord(ctx, renamed.ID, text, renamed.Hidden)
}
