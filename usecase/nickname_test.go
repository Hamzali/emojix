package usecase_test

import (
	"context"
	"emojix/repository"
	"emojix/repository/repotest"
	"emojix/service"
	"emojix/service/servicetest"
	"emojix/usecase"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestCleanNickname_Accepts(t *testing.T) {
	cases := map[string]struct{ in, want string }{
		"plain":                 {"Ada", "Ada"},
		"one character":         {"A", "A"},
		"twenty characters":     {strings.Repeat("ğ", 20), strings.Repeat("ğ", 20)},
		"trim and collapse":     {"  Ada \t\n  Lovelace\u00a0\u3000 ", "Ada Lovelace"},
		"turkish":               {"Çağrı İĞÜŞÖ ışık", "Çağrı İĞÜŞÖ ışık"},
		"decomposed accents":    {strings.Repeat("e\u0301", 20), strings.Repeat("e\u0301", 20)},
		"arabic":                {"مريم", "مريم"},
		"persian with ZWNJ":     {"می\u200cخواهم", "می\u200cخواهم"},
		"hindi with ZWJ":        {"क्\u200dष", "क्\u200dष"},
		"japanese":              {"さくら", "さくら"},
		"korean":                {"지민", "지민"},
		"punctuation":           {"O'Neil, Jr. <3", "O'Neil, Jr. <3"},
		"emoji":                 {"Ada 🦊", "Ada 🦊"},
		"emoji with selector":   {"❤\ufe0f Ada", "❤\ufe0f Ada"},
		"joined emoji":          {"👩\u200d🚀 Ada", "👩\u200d🚀 Ada"},
		"joined skin tone":      {"👩🏽\u200d🚀", "👩🏽\u200d🚀"},
		"contains got, not the": {"Forgot it all", "Forgot it all"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := usecase.CleanNickname(tc.in)
			if err != nil {
				t.Fatalf("CleanNickname(%q): %v", tc.in, err)
			}
			if got != tc.want {
				t.Errorf("CleanNickname(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestCleanNickname_Rejects(t *testing.T) {
	cases := map[string]struct {
		in   string
		want error
	}{
		"empty":                  {"", usecase.ErrNicknameEmpty},
		"only spaces":            {" \t\u2003 ", usecase.ErrNicknameEmpty},
		"21 characters":          {strings.Repeat("ğ", 21), usecase.ErrNicknameTooLong},
		"control":                {"Ada\x00", usecase.ErrNicknameInvalid},
		"escape":                 {"Ada\x1b[31m", usecase.ErrNicknameInvalid},
		"bidi override":          {"Ada\u202eevil", usecase.ErrNicknameInvalid},
		"bidi isolate":           {"Ada\u2066evil", usecase.ErrNicknameInvalid},
		"rtl mark":               {"Ada\u200f", usecase.ErrNicknameInvalid},
		"zero width space":       {"A\u200bda", usecase.ErrNicknameInvalid},
		"leading joiner":         {"\u200dAda", usecase.ErrNicknameInvalid},
		"joiner after a space":   {"Ada \u200d", usecase.ErrNicknameInvalid},
		"stacked joiners":        {"A" + strings.Repeat("\u200d", 5), usecase.ErrNicknameInvalid},
		"system line, joiner":    {"Bob g\u200dot it!", usecase.ErrNicknameReserved},
		"system line, accent":    {"Bob gót it!", usecase.ErrNicknameReserved},
		"our number, joiner":     {"Ada (2\u200d)\u200d", usecase.ErrNicknameNumbered},
		"soft hyphen":            {"A\u00adda", usecase.ErrNicknameInvalid},
		"BOM":                    {"\ufeffAda", usecase.ErrNicknameInvalid},
		"hangul filler":          {"\u3164", usecase.ErrNicknameInvalid},
		"blank braille":          {"\u2800", usecase.ErrNicknameInvalid},
		"null notehead":          {"\U0001d159", usecase.ErrNicknameInvalid},
		"object replacement":     {"\ufffc", usecase.ErrNicknameInvalid},
		"our number":             {"Ada (2)", usecase.ErrNicknameNumbered},
		"our number, squeezed":   {"Ada( 12 )", usecase.ErrNicknameNumbered},
		"our number, full width": {"Ada （２）", usecase.ErrNicknameNumbered},
		"other selector":         {"A\ufe0e", usecase.ErrNicknameInvalid},
		"tag characters":         {"Ada\U000e0041", usecase.ErrNicknameInvalid},
		"private use":            {"Ada\ue000", usecase.ErrNicknameInvalid},
		"invalid utf-8":          {"Ada\xff", usecase.ErrNicknameInvalid},
		"starts with a mark":     {"\u0301Ada", usecase.ErrNicknameInvalid},
		"stacked marks":          {"A" + strings.Repeat("\u0301", 5), usecase.ErrNicknameInvalid},
		"system line":            {"Bob got it!", usecase.ErrNicknameReserved},
		"system line, squeezed":  {"Bob GOT-IT", usecase.ErrNicknameReserved},
		"system line, no spaces": {"bob gotit", usecase.ErrNicknameReserved},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := usecase.CleanNickname(tc.in)
			if !errors.Is(err, tc.want) {
				t.Errorf("CleanNickname(%q) = %q, %v; want %v", tc.in, got, err, tc.want)
			}
		})
	}
}

func TestInitUser_VariedValidDefaults(t *testing.T) {
	var saved repository.UserCreateOrUpdateParams
	mur := &repotest.MockUserRepository{
		CreateOrUpdateMock: func(_ context.Context, _ string, p repository.UserCreateOrUpdateParams) error {
			saved = p
			return nil
		},
	}
	uc := usecase.NewEmojixUsecase(mur, nil, nil, nil, nil, &servicetest.MockGameLoop{}, service.NewRealClock())

	names, avatars := map[string]bool{}, map[string]bool{}
	for range 300 {
		u, err := uc.InitUser(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if clean, err := usecase.CleanNickname(u.Nickname); err != nil || clean != u.Nickname {
			t.Fatalf("default nickname %q breaks our own rules: %v", u.Nickname, err)
		}
		if !slices.ContainsFunc(usecase.Avatars, func(a usecase.Avatar) bool { return a.Emoji == u.Avatar }) {
			t.Fatalf("default avatar %q is not in the curated set", u.Avatar)
		}
		if saved.Nickname != u.Nickname || saved.Avatar != u.Avatar {
			t.Fatalf("saved %+v, returned %+v", saved, u)
		}
		names[u.Nickname], avatars[u.Avatar] = true, true
	}
	// 300 draws from 1000+ names give ~260 distinct; the old 9 names never could.
	if len(names) < 200 {
		t.Errorf("only %d distinct names in 300 draws", len(names))
	}
	if len(avatars) < 10 {
		t.Errorf("only %d distinct avatars in 300 draws", len(avatars))
	}
}
