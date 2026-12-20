package usecase

import (
	"emojix/model"
	"testing"
	"time"
)

func TestNextTeller(t *testing.T) {
	joined := func(id string, at int64) model.Player { return model.Player{ID: id, JoinedAt: time.Unix(at, 0)} }
	a, b, c := joined("a", 1), joined("b", 2), joined("c", 3)
	cases := []struct {
		name   string
		active []model.Player
		told   map[string]int
		last   string
		want   string
	}{
		{"first to join starts", []model.Player{c, a, b}, nil, "", "a"},
		{"fewest turns told goes next", []model.Player{a, b, c}, map[string]int{"a": 1, "b": 1}, "b", "c"},
		{"leaver does not shift the order", []model.Player{a, c}, map[string]int{"a": 1, "b": 1}, "b", "c"},
		{"late joiner catches up", []model.Player{a, b, c}, map[string]int{"a": 2, "b": 2, "c": 1}, "b", "c"},
		{"no two in a row on a tie", []model.Player{a, b}, map[string]int{"a": 1, "b": 1}, "a", "b"},
		{"no two in a row when behind", []model.Player{a, b, c}, map[string]int{"a": 0, "b": 1, "c": 1}, "a", "b"},
		{"again when the others are done", []model.Player{a, b}, map[string]int{"a": 1, "b": 2}, "a", "a"},
		{"all rounds told", []model.Player{a, b}, map[string]int{"a": 2, "b": 2}, "b", ""},
		{"nobody here", nil, nil, "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := nextTeller(tc.active, tc.told, 2, tc.last)
			if ok != (tc.want != "") || (ok && got.ID != tc.want) {
				t.Errorf("nextTeller = %q, %v; want %q", got.ID, ok, tc.want)
			}
		})
	}
}

func TestRank(t *testing.T) {
	type line struct {
		rank   int
		winner bool
	}
	cases := []struct {
		name   string
		scores []int
		want   []line
	}{
		{"clear winner", []int{9, 5, 5, 1}, []line{{1, true}, {2, false}, {2, false}, {4, false}}},
		{"shared win", []int{9, 9, 1}, []line{{1, true}, {1, true}, {3, false}}},
		{"nobody wins with nothing", []int{0, 0}, []line{{1, false}, {1, false}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			entries := []model.LeaderboardEntry{}
			for _, s := range tc.scores {
				entries = append(entries, model.LeaderboardEntry{Score: s})
			}
			for i, got := range rank(entries) {
				if (line{got.Rank, got.Winner}) != tc.want[i] {
					t.Errorf("line %d = %+v, want %+v", i, got, tc.want[i])
				}
			}
		})
	}
}

func TestRoundsMissed_ARejoinerKeepsTheCreditFromBefore(t *testing.T) {
	ann, cem := model.Player{ID: "ann"}, model.Player{ID: "cem", RoundsMissed: 2}
	if got := roundsMissed("cem", []model.Player{ann, cem}, []model.Player{ann}, map[string]int{}); got != 2 {
		t.Errorf("cem would have to tell %d more rounds", 2-got)
	}
}
