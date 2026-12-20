//go:generate go run ./gen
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
			Emoji [][]string
		}
	}
	if err := json.Unmarshal(JSON, &data); err != nil {
		panic("emoji.json: " + err.Error())
	}
	set := map[string]struct{}{}
	for _, group := range data.Groups {
		for _, e := range group.Emoji {
			text := e[0]
			set[text] = struct{}{}
			if len(e) < 4 {
				continue
			}
			toneTemplate := e[3]
			for _, tone := range skinTones {
				set[strings.ReplaceAll(toneTemplate, "~", tone)] = struct{}{}
			}
		}
	}
	return set
}

func IsCountryFlag(s string) bool {
	for _, r := range s {
		return r >= '🇦' && r <= '🇿'
	}
	return false
}

func Valid(s string) bool {
	_, ok := known[s]
	return ok
}
