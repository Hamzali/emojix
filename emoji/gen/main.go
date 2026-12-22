package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"

	drawing "emojix/emoji"
)

const (
	unicodeVersion = "17.0.0"
	cldrRelease    = "release-49"
	output         = "emoji.json"
	sprite         = "../static/asset/emojis.svg"

	emojiList       = "https://www.unicode.org/Public/" + unicodeVersion + "/emoji/emoji-test.txt"
	cldr            = "https://raw.githubusercontent.com/unicode-org/cldr/" + cldrRelease + "/common"
	keywords        = cldr + "/annotations/en.xml"
	derivedKeywords = cldr + "/annotationsDerived/en.xml"
)

const variationSelector = "\uFE0F"

type emoji []string

type group struct {
	Name  string  `json:"name"`
	Emoji []emoji `json:"emoji"`
}

var (
	emojiLine  = regexp.MustCompile(`^[0-9A-F ]+; fully-qualified +# (\S+) E[0-9.]+ (.+)$`)
	symbolLine = regexp.MustCompile(`<symbol id="([^"]+)"`)
)

func main() {
	log.SetFlags(0)
	if _, err := os.Stat("emoji.go"); len(os.Args) > 1 || err != nil {
		log.Fatalf("usage: go generate ./emoji\n\nwrites emoji/%s, the emojis drawn in static/asset/emojis.svg, from Unicode %s (%s) and CLDR %s (%s, %s)",
			output, unicodeVersion, emojiList, cldrRelease, keywords, derivedKeywords)
	}
	if err := generate(); err != nil {
		log.Fatal(err)
	}
}

func generate() error {
	words := map[string]string{}
	for _, url := range []string{derivedKeywords, keywords} {
		if err := readKeywords(url, words); err != nil {
			return err
		}
	}
	list, err := download(emojiList)
	if err != nil {
		return err
	}
	drawn, err := readSprite()
	if err != nil {
		return err
	}
	groups, err := readEmoji(list, words, drawn)
	if err != nil {
		return err
	}

	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	err = enc.Encode(map[string]any{
		"license": "Copyright © 1991-2026 Unicode, Inc. Unicode License V3: https://www.unicode.org/license.txt",
		"groups":  groups,
	})
	if err != nil {
		return err
	}
	return os.WriteFile(output, onePerLine(out.Bytes()), 0o644)
}

func onePerLine(list []byte) []byte {
	return bytes.ReplaceAll(list, []byte("],["), []byte("],\n["))
}

func download(url string) ([]byte, error) {
	resp, err := http.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	return io.ReadAll(resp.Body)
}

func readKeywords(url string, into map[string]string) error {
	data, err := download(url)
	if err != nil {
		return err
	}
	var doc struct {
		Annotations []struct {
			CP   string `xml:"cp,attr"`
			Type string `xml:"type,attr"`
			Text string `xml:",chardata"`
		} `xml:"annotations>annotation"`
	}
	if err := xml.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("%s: %w", url, err)
	}
	for _, a := range doc.Annotations {
		if a.Type == "" {
			into[a.CP] = a.Text
		}
	}
	return nil
}

func readSprite() (map[string]bool, error) {
	svg, err := os.ReadFile(sprite)
	if err != nil {
		return nil, err
	}
	drawn := map[string]bool{}
	for _, m := range symbolLine.FindAllSubmatch(svg, -1) {
		drawn[string(m[1])] = true
	}
	return drawn, nil
}

func readEmoji(list []byte, keywords map[string]string, drawn map[string]bool) ([]group, error) {
	groups := []group{}
	missing := maps.Clone(drawn)
	lines := bufio.NewScanner(bytes.NewReader(list))
	for lines.Scan() {
		line := lines.Text()
		if name, ok := strings.CutPrefix(line, "# group: "); ok {
			groups = append(groups, group{Name: name})
			continue
		}
		m := emojiLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		text, name := m[1], m[2]
		id := drawing.SymbolID(text)
		if !drawn[id] {
			continue
		}
		delete(missing, id)
		last := &groups[len(groups)-1]
		last.Emoji = append(last.Emoji, emoji{text, name, extraWords(name, keywords[withoutVariation(text)]+" "+everydayWords[text])})
	}
	if err := lines.Err(); err != nil {
		return nil, err
	}

	for text := range everydayWords {
		if !drawn[drawing.SymbolID(text)] {
			return nil, fmt.Errorf("everydayWords has %s, which is not drawn", text)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("%s has symbols that are no emoji of Unicode %s: %v", sprite, unicodeVersion, slices.Sorted(maps.Keys(missing)))
	}
	return slices.DeleteFunc(groups, func(g group) bool { return len(g.Emoji) == 0 }), nil
}

func withoutVariation(s string) string { return strings.ReplaceAll(s, variationSelector, "") }

func extraWords(name, keywords string) string {
	seen := strings.Fields(strings.ToLower(name))
	extra := []string{}
	for _, word := range strings.Fields(strings.ToLower(strings.ReplaceAll(keywords, "|", " "))) {
		if !slices.Contains(seen, word) {
			seen = append(seen, word)
			extra = append(extra, word)
		}
	}
	return strings.Join(extra, " ")
}
