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

// maxStackedMarks leaves room for real scripts but not for "zalgo" text that
// spills over neighbouring lines.
const maxStackedMarks = 4

// joiners are invisible, but Persian, Hindi and emoji are spelled with them
// (ZWNJ, ZWJ and the emoji selector). nameKey ignores them, so they cannot
// disguise a name.
const joiners = "\u200c\u200d\ufe0f"

// blankSymbols are symbols to Unicode, but draw nothing of their own: blank
// braille, null notehead, object replacement.
const blankSymbols = "\u2800\U0001d159\ufffc"

// reservedNickname matches names that would read like a GotItMessage line. Like
// numberedNickname it is matched against the nameKey.
var reservedNickname = regexp.MustCompile(`\bgot[^\pL\pN]*it\b`)

// numberedNickname matches the suffix withDisplayNames gives repeated names.
var numberedNickname = regexp.MustCompile(`[(（]\s*\pN+\s*[)）]$`)

// CleanNickname trims name, collapses its whitespace and checks it can be shown
// safely next to other players. Letters of every language are kept untouched.
func CleanNickname(name string) (string, error) {
	if !utf8.ValidString(name) {
		return "", ErrNicknameInvalid
	}
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return "", ErrNicknameEmpty
	}

	length, marks := 0, maxStackedMarks // nothing to stack on yet
	for _, r := range name {
		joiner := strings.ContainsRune(joiners, r)
		switch {
		case !joiner && (!unicode.IsPrint(r) || strings.ContainsRune(blankSymbols, r) ||
			unicode.In(r, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector)):
			return "", ErrNicknameInvalid
		case joiner, unicode.IsMark(r):
			marks++
			if marks > maxStackedMarks {
				return "", ErrNicknameInvalid
			}
		case r == ' ':
			marks = maxStackedMarks
			length++
		default:
			marks = 0
			length++
		}
	}
	if length > MaxNicknameLength {
		return "", ErrNicknameTooLong
	}
	if reservedNickname.MatchString(nameKey(name)) {
		return "", ErrNicknameReserved
	}
	if numberedNickname.MatchString(nameKey(name)) {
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
