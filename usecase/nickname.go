package usecase

import (
	"errors"
	mathRand "math/rand"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const MaxNicknameLength = 20

var (
	ErrNicknameEmpty    = errors.New("nickname is empty")
	ErrNicknameTooLong  = errors.New("nickname is too long")
	ErrNicknameInvalid  = errors.New("nickname has an unsupported character")
	ErrNicknameNumbered = errors.New("nickname ends like a repeated one")
	ErrNicknameReserved = errors.New("nickname reads like a system line")
)

const maxStackedMarks = 4

const joiners = "\u200c\u200d\ufe0f"

const blankSymbols = "\u2800\U0001d159\ufffc"

func isInvisible(r rune) bool {
	return !strings.ContainsRune(joiners, r) && (!unicode.IsPrint(r) || strings.ContainsRune(blankSymbols, r) ||
		unicode.In(r, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector))
}

var reservedNickname = regexp.MustCompile(`\bgot[^\pL\pN]*it\b`)

var numberedNickname = regexp.MustCompile(`[(（]\s*\pN+\s*[)）]$`)

func CleanNickname(name string) (string, error) {
	if !utf8.ValidString(name) {
		return "", ErrNicknameInvalid
	}
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return "", ErrNicknameEmpty
	}

	length, marksLeft := 0, 0
	for _, r := range name {
		switch {
		case isInvisible(r):
			return "", ErrNicknameInvalid
		case strings.ContainsRune(joiners, r), unicode.IsMark(r):
			if marksLeft == 0 {
				return "", ErrNicknameInvalid
			}
			marksLeft--
		case r == ' ':
			marksLeft = 0
			length++
		default:
			marksLeft = maxStackedMarks
			length++
		}
	}
	if length > MaxNicknameLength {
		return "", ErrNicknameTooLong
	}
	key := nameKey(name)
	if reservedNickname.MatchString(key) {
		return "", ErrNicknameReserved
	}
	if numberedNickname.MatchString(key) {
		return "", ErrNicknameNumbered
	}
	return name, nil
}

var adjectives = []string{
	"Amber", "Bouncy", "Brave", "Breezy", "Bright", "Bubbly", "Cheery", "Clever",
	"Cosmic", "Cozy", "Curious", "Dancing", "Daring", "Dizzy", "Dreamy", "Fancy",
	"Fluffy", "Friendly", "Funky", "Gentle", "Giddy", "Golden", "Happy", "Jazzy",
	"Jolly", "Lucky", "Merry", "Mighty", "Nimble", "Peppy", "Plucky", "Quirky",
	"Silly", "Snappy", "Sparkly", "Speedy", "Sunny", "Swift", "Witty", "Zesty",
}

var animals = []string{
	"Alpaca", "Badger", "Bear", "Beaver", "Bunny", "Camel", "Cat", "Corgi",
	"Dolphin", "Duck", "Falcon", "Ferret", "Fox", "Frog", "Gecko", "Giraffe",
	"Hedgehog", "Heron", "Koala", "Lemur", "Lion", "Llama", "Lynx", "Meerkat",
	"Moose", "Narwhal", "Octopus", "Otter", "Owl", "Panda", "Penguin", "Puffin",
	"Quokka", "Raccoon", "Seal", "Sloth", "Squirrel", "Tiger", "Turtle", "Walrus",
}

func generateNickname() string {
	return adjectives[mathRand.Intn(len(adjectives))] + animals[mathRand.Intn(len(animals))]
}
