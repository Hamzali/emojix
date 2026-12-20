package emoji

import "testing"

func TestValid(t *testing.T) {
	valid := map[string]string{
		"simple":              "🔫",
		"variation selector":  "❤️",
		"ZWJ family":          "👨‍👩‍👧",
		"pirate flag":         "🏴‍☠️",
		"country flag":        "🇹🇷",
		"subdivision flag":    "🏴󠁧󠁢󠁳󠁣󠁴󠁿",
		"skin tone":           "👋🏽",
		"skin tone inside":    "🧙🏿‍♂️",
		"skin tone on couple": "🧑🏻‍🤝‍🧑🏻",
	}
	for name, s := range valid {
		if !Valid(s) {
			t.Errorf("%s: %q should be valid", name, s)
		}
	}

	invalid := map[string]string{
		"empty":                  "",
		"text":                   "gun",
		"digit":                  "2",
		"digit with VS16":        "2\uFE0F",
		"keycap":                 "2️⃣",
		"lone regional letter":   "🇩",
		"unassigned flag pair":   "🇩🇮",
		"blood type letter":      "🅰️",
		"letter button":          "🆒",
		"squared letter":         "🅃",
		"trade mark":             "™️",
		"word arrow":             "🔝",
		"ATM":                    "🏧",
		"two emoji":              "🍎🍌",
		"emoji and text":         "🔥a",
		"surrounding space":      " 🔥",
		"lone skin tone":         "🏽",
		"skin tone on an object": "🔥🏽",
		"lone joiner":            "\u200d",
		"tag letters":            "🏴\U000E0064\U000E0069\U000E0065\U000E007F",
		"template placeholder":   "👋~",
		"symbol":                 "$",
	}
	for name, s := range invalid {
		if Valid(s) {
			t.Errorf("%s: %q should be rejected", name, s)
		}
	}
}

func TestIsCountryFlag(t *testing.T) {
	for s, want := range map[string]bool{"🇹🇷": true, "🇺🇳": true, "🏴‍☠️": false, "🏁": false, "🏴󠁧󠁢󠁳󠁣󠁴󠁿": false, "🔫": false} {
		if IsCountryFlag(s) != want {
			t.Errorf("IsCountryFlag(%s) = %v", s, !want)
		}
	}
}
