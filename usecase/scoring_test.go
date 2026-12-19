package usecase

import (
	"testing"
	"time"
)

func TestGuessPoints(t *testing.T) {
	const turn = 60 * time.Second
	cases := []struct {
		name string
		left time.Duration
		turn time.Duration
		want int
	}{
		{"instant", turn, turn, 15},
		{"a moment later still rounds up", turn - time.Nanosecond, turn, 15},
		{"exactly 9 tenths left", 54 * time.Second, turn, 14},
		{"half", 30 * time.Second, turn, 10},
		{"last moment", time.Nanosecond, turn, 6},
		// Never 0: rows above 0 are what marks a message as "got it!".
		{"no time left", 0, turn, 5},
		{"late", -time.Second, turn, 5},
		{"more than the whole turn is capped", 2 * turn, turn, 15},
		{"follows the configured duration", 4 * time.Second, 8 * time.Second, 10},
		{"zero duration", time.Second, 0, 5},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := guessPoints(c.left, c.turn); got != c.want {
				t.Errorf("guessPoints(%v, %v) = %d, want %d", c.left, c.turn, got, c.want)
			}
		})
	}
}
