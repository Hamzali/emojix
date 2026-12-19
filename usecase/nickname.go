package usecase

import (
	"errors"
	"fmt"
	mathRand "math/rand"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const MaxNicknameLength = 20

// The texts are shown to the player as they are.
var (
	ErrNicknameEmpty    = errors.New("Type a nickname first.")
	ErrNicknameTooLong  = fmt.Errorf("Keep your nickname to %d characters or fewer.", MaxNicknameLength)
	ErrNicknameInvalid  = errors.New("Your nickname has a hidden or unsupported character. Try retyping it.")
	ErrNicknameNumbered = errors.New("A number in brackets at the end is for repeated names. Leave it out.")
	ErrNicknameReserved = errors.New("“Got it” is reserved for correct guesses. Pick another nickname.")
)

// maxStackedMarks leaves room for real scripts but not for "zalgo" text that
// spills over neighbouring lines.
const maxStackedMarks = 4

const (
	zwnj          = '\u200c'
	zwj           = '\u200d'
	emojiSelector = '\ufe0f'
)

// blankSymbols are symbols to Unicode, but draw nothing of their own: blank
// braille, null notehead, object replacement.
const blankSymbols = "\u2800\U0001d159\ufffc"

// reservedNickname matches names that would read like a GotItMessage line.
var reservedNickname = regexp.MustCompile(`(?i)\bgot[^\pL\pN]*it\b`)

// numberedNickname matches the suffix withDisplayNames gives repeated names.
var numberedNickname = regexp.MustCompile(`[(（]\s*\pN+\s*[)）]$`)

// joiningScripts need ZWJ/ZWNJ for correct spelling.
var joiningScripts = []*unicode.RangeTable{
	unicode.Arabic, unicode.Syriac, unicode.Mongolian, unicode.Devanagari, unicode.Bengali,
	unicode.Gurmukhi, unicode.Gujarati, unicode.Oriya, unicode.Tamil, unicode.Telugu,
	unicode.Kannada, unicode.Malayalam, unicode.Sinhala, unicode.Khmer, unicode.Myanmar,
}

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

	runes := []rune(name)
	length, marks := 0, 0
	for i, r := range runes {
		var prev, next rune
		if i > 0 {
			prev = runes[i-1]
		}
		if i < len(runes)-1 {
			next = runes[i+1]
		}

		switch {
		case r == zwj || r == zwnj:
			spelling := unicode.In(prev, joiningScripts...) && unicode.In(next, joiningScripts...)
			emoji := r == zwj && isEmojiPart(prev) && unicode.Is(unicode.So, next)
			if !spelling && !emoji {
				return "", ErrNicknameInvalid
			}
		case r == emojiSelector:
			if !unicode.In(prev, unicode.S, unicode.P, unicode.Nd) {
				return "", ErrNicknameInvalid
			}
		case !unicode.IsPrint(r), strings.ContainsRune(blankSymbols, r),
			unicode.In(r, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector):
			return "", ErrNicknameInvalid
		case unicode.IsMark(r):
			marks++
			if i == 0 || prev == ' ' || marks > maxStackedMarks {
				return "", ErrNicknameInvalid
			}
		default:
			marks = 0
			length++
		}
	}
	if length > MaxNicknameLength {
		return "", ErrNicknameTooLong
	}
	if reservedNickname.MatchString(name) {
		return "", ErrNicknameReserved
	}
	if numberedNickname.MatchString(name) {
		return "", ErrNicknameNumbered
	}
	return name, nil
}

// isEmojiPart reports whether r can come right before a ZWJ in an emoji.
func isEmojiPart(r rune) bool {
	return r == emojiSelector || unicode.In(r, unicode.So, unicode.Sk)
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
