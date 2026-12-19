// Package emoji holds the list of emoji a teller may send. The picker and the
// server read the same file, so what can be tapped is what is accepted.
//
// The data comes from Unicode (see LICENSE-UNICODE.txt); ./gen rebuilds it.
package emoji

import (
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed emoji.json
var JSON []byte

var skinTones = []string{"🏻", "🏼", "🏽", "🏾", "🏿"}

var known = load()

func load() map[string]struct{} {
	var data struct {
		Groups []struct {
			Emoji [][]string // see the emoji type in ./gen
		}
	}
	if err := json.Unmarshal(JSON, &data); err != nil {
		panic("emoji.json: " + err.Error())
	}
	set := map[string]struct{}{}
	for _, group := range data.Groups {
		for _, e := range group.Emoji {
			set[e[0]] = struct{}{}
			if len(e) < 4 {
				continue
			}
			for _, tone := range skinTones {
				set[strings.ReplaceAll(e[3], "~", tone)] = struct{}{}
			}
		}
	}
	return set
}

// IsCountryFlag reports whether a valid emoji is a country flag, which is a pair
// of regional letters. Other flags, such as 🏴‍☠️, are not.
func IsCountryFlag(s string) bool {
	for _, r := range s {
		return r >= '🇦' && r <= '🇿'
	}
	return false
}

// Valid reports whether s is exactly one emoji a teller may send.
func Valid(s string) bool {
	_, ok := known[s]
	return ok
}
