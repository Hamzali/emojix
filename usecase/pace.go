package usecase

import (
	"errors"
	"slices"
	"time"
)

// Pace is how much time a game gives to pick and to guess, next to Timings.
type Pace struct {
	ID   string // as stored
	Name string

	percent time.Duration
}

const (
	PaceRelaxed = "relaxed"
	PaceNormal  = "normal"
	PaceFast    = "fast"
)

// Paces are those a host can choose from: 120, 80 and 48 s to guess and 30, 20
// and 12 s to pick, unless the server was started with other Timings.
var Paces = []Pace{
	{PaceRelaxed, "Relaxed", 150},
	{PaceNormal, "Normal", 100},
	{PaceFast, "Fast", 60},
}

var ErrInvalidPace = errors.New("unknown pace")

func validPace(id string) bool {
	return slices.ContainsFunc(Paces, func(p Pace) bool { return p.ID == id })
}

// PaceLabel names a pace for the players.
func PaceLabel(id string) string {
	for _, p := range Paces {
		if p.ID == id {
			return p.Name + " pace"
		}
	}
	return ""
}

func (e *emojixUsecase) TurnLength(pace string) time.Duration { return e.paced(pace).Turn }

// paced returns the timings of a game at that pace. The gap between turns and
// the time to come back do not depend on how fast somebody plays.
func (e *emojixUsecase) paced(id string) Timings {
	t := e.timings
	for _, p := range Paces {
		if p.ID == id {
			t.Turn, t.Pick = t.Turn*p.percent/100, t.Pick*p.percent/100
		}
	}
	return t
}
