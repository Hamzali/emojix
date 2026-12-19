// Command gen builds emoji/emoji.json, the one list used by both the teller's
// picker and the server's hint validation, from official Unicode data.
//
//	dir=$(mktemp -d)
//	cldr=https://raw.githubusercontent.com/unicode-org/cldr/release-49/common
//	curl -fL -o $dir/emoji-test.txt https://www.unicode.org/Public/17.0.0/emoji/emoji-test.txt
//	curl -fL -o $dir/annotations.xml $cldr/annotations/en.xml
//	curl -fL -o $dir/derived.xml $cldr/annotationsDerived/en.xml
//	go run ./emoji/gen $dir > emoji/emoji.json
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// maxVersion skips emoji that many phones in use still draw as empty boxes.
const maxVersion = 15.0

const (
	variationSelector = "\uFE0F"
	lightTone         = '\U0001F3FB'
	darkTone          = '\U0001F3FF'
)

// Emoji drawn as letters or digits could spell the answer, so they are left out.
var letterSubgroups = []string{"keycap", "alphanum"}
var letterEmoji = []string{"©️", "®️", "™️", "🔙", "🔚", "🔛", "🔜", "🔝", "🏧", "🚾"}

// emoji is [text, name, extra keywords] plus, when it comes in skin tones, the
// text with "~" wherever the tone goes.
type emoji []string

type group struct {
	Name  string  `json:"name"`
	Emoji []emoji `json:"emoji"`
}

// Line format: "1F44B 1F3FB ; fully-qualified # 👋🏻 E1.0 waving hand: light skin tone"
var emojiLine = regexp.MustCompile(`^[0-9A-F ]+; fully-qualified +# (\S+) E([0-9.]+) (.+)$`)

func main() {
	log.SetFlags(0)
	if len(os.Args) != 2 {
		log.Fatal("usage: gen <folder with emoji-test.txt, annotations.xml, derived.xml>")
	}
	dir := os.Args[1]

	keywords := map[string]string{}
	for _, name := range []string{"derived.xml", "annotations.xml"} {
		if err := readKeywords(filepath.Join(dir, name), keywords); err != nil {
			log.Fatal(err)
		}
	}
	groups, err := readEmoji(filepath.Join(dir, "emoji-test.txt"), keywords)
	if err != nil {
		log.Fatal(err)
	}

	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	err = enc.Encode(map[string]any{
		"license": "Copyright © 1991-2026 Unicode, Inc. Unicode License V3: https://www.unicode.org/license.txt",
		"groups":  groups,
	})
	if err != nil {
		log.Fatal(err)
	}
	// One emoji per line keeps regenerated diffs readable.
	os.Stdout.Write(bytes.ReplaceAll(out.Bytes(), []byte("],["), []byte("],\n[")))
}

// readKeywords collects CLDR search keywords, keyed by emoji without U+FE0F.
func readKeywords(path string, into map[string]string) error {
	data, err := os.ReadFile(path)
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
		return fmt.Errorf("%s: %w", path, err)
	}
	for _, a := range doc.Annotations {
		if a.Type == "" {
			into[a.CP] = a.Text
		}
	}
	return nil
}

func readEmoji(path string, keywords map[string]string) ([]group, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	groups := []group{}
	subgroup := ""
	toned := map[string]string{} // emoji without U+FE0F -> "~" template
	for lines := bufio.NewScanner(f); ; {
		if !lines.Scan() {
			if err := lines.Err(); err != nil {
				return nil, err
			}
			break
		}
		line := lines.Text()
		if name, ok := strings.CutPrefix(line, "# group: "); ok {
			groups = append(groups, group{Name: name})
			continue
		}
		if name, ok := strings.CutPrefix(line, "# subgroup: "); ok {
			subgroup = name
			continue
		}
		m := emojiLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		text, name := m[1], m[3]
		version, err := strconv.ParseFloat(m[2], 64)
		if err != nil {
			return nil, err
		}
		if version > maxVersion || slices.Contains(letterSubgroups, subgroup) || slices.Contains(letterEmoji, text) {
			continue
		}
		if strings.ContainsFunc(text, isTone) {
			// The five tones differ only in the modifier, so the light one gives
			// the template. Mixed-tone couples are left out.
			template := strings.ReplaceAll(text, string(lightTone), "~")
			if !strings.ContainsFunc(template, isTone) {
				toned[stripVariation(strings.ReplaceAll(template, "~", ""))] = template
			}
			continue
		}
		last := &groups[len(groups)-1]
		last.Emoji = append(last.Emoji, emoji{text, name, extraWords(name, keywords[stripVariation(text)])})
	}

	groups = slices.DeleteFunc(groups, func(g group) bool { return len(g.Emoji) == 0 })
	for _, g := range groups {
		for i, e := range g.Emoji {
			if template, ok := toned[stripVariation(e[0])]; ok {
				g.Emoji[i] = append(e, template)
			}
		}
	}
	return groups, nil
}

func isTone(r rune) bool { return r >= lightTone && r <= darkTone }

func stripVariation(s string) string { return strings.ReplaceAll(s, variationSelector, "") }

// extraWords lists the keyword words that the name does not already contain.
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
