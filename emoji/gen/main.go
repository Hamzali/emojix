package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	unicodeVersion = "17.0.0"
	cldrRelease    = "release-49"
	output         = "emoji.json"

	emojiList        = "https://www.unicode.org/Public/" + unicodeVersion + "/emoji/emoji-test.txt"
	cldr             = "https://raw.githubusercontent.com/unicode-org/cldr/" + cldrRelease + "/common"
	keywords         = cldr + "/annotations/en.xml"
	derivedKeywords  = cldr + "/annotationsDerived/en.xml"
	newestOnOldPhone = 15.0
)

const (
	variationSelector = "\uFE0F"
	lightTone         = '\U0001F3FB'
	darkTone          = '\U0001F3FF'
	tonePlaceholder   = "~"
)

var (
	subgroupsThatSpellLetters = []string{"keycap", "alphanum"}
	emojiThatSpellLetters     = []string{"©️", "®️", "™️", "🔙", "🔚", "🔛", "🔜", "🔝", "🏧", "🚾"}
)

type emoji []string

type group struct {
	Name  string  `json:"name"`
	Emoji []emoji `json:"emoji"`
}

var emojiLine = regexp.MustCompile(`^[0-9A-F ]+; fully-qualified +# (\S+) E([0-9.]+) (.+)$`)

func main() {
	log.SetFlags(0)
	if _, err := os.Stat("emoji.go"); len(os.Args) > 1 || err != nil {
		log.Fatalf("usage: go generate ./emoji\n\nwrites emoji/%s from Unicode %s (%s) and CLDR %s (%s, %s)",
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
	groups, err := readEmoji(list, words)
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

func readEmoji(list []byte, keywords map[string]string) ([]group, error) {
	groups := []group{}
	subgroup := ""
	toneTemplates := map[string]string{}
	lines := bufio.NewScanner(bytes.NewReader(list))
	for lines.Scan() {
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
		if version > newestOnOldPhone || slices.Contains(subgroupsThatSpellLetters, subgroup) || slices.Contains(emojiThatSpellLetters, text) {
			continue
		}
		if strings.ContainsFunc(text, isTone) {
			if template, ok := oneToneTemplate(text); ok {
				toneTemplates[withoutVariation(strings.ReplaceAll(template, tonePlaceholder, ""))] = template
			}
			continue
		}
		last := &groups[len(groups)-1]
		last.Emoji = append(last.Emoji, emoji{text, name, extraWords(name, keywords[withoutVariation(text)])})
	}
	if err := lines.Err(); err != nil {
		return nil, err
	}

	groups = slices.DeleteFunc(groups, func(g group) bool { return len(g.Emoji) == 0 })
	for _, g := range groups {
		for i, e := range g.Emoji {
			if template, ok := toneTemplates[withoutVariation(e[0])]; ok {
				g.Emoji[i] = append(e, template)
			}
		}
	}
	return groups, nil
}

func oneToneTemplate(toned string) (template string, ok bool) {
	template = strings.ReplaceAll(toned, string(lightTone), tonePlaceholder)
	return template, !strings.ContainsFunc(template, isTone)
}

func isTone(r rune) bool { return r >= lightTone && r <= darkTone }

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
