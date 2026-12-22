//go:generate go run ./gen
package emoji

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

//go:embed emoji.json
var JSON []byte

var symbols = load()

func load() map[string]string {
	var data struct {
		Groups []struct {
			Emoji [][]string
		}
	}
	if err := json.Unmarshal(JSON, &data); err != nil {
		panic("emoji.json: " + err.Error())
	}
	ids := map[string]string{}
	for _, group := range data.Groups {
		for _, e := range group.Emoji {
			ids[e[0]] = SymbolID(e[0])
		}
	}
	return ids
}

func SymbolID(text string) string {
	const variationSelector = '\uFE0F'
	codepoints := []string{}
	for _, r := range text {
		if r != variationSelector {
			codepoints = append(codepoints, fmt.Sprintf("%x", r))
		}
	}
	return "e" + strings.Join(codepoints, "-")
}

func Symbol(text string) (id string, drawn bool) {
	id, drawn = symbols[text]
	return id, drawn
}

func Valid(text string) bool {
	_, drawn := symbols[text]
	return drawn
}
