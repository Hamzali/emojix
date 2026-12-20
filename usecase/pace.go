package usecase

import (
	"errors"
	"time"
)

type Pace struct {
	ID   string
	Name string

	percent time.Duration
}

const (
	PaceRelaxed = "relaxed"
	PaceNormal  = "normal"
	PaceFast    = "fast"
)

var Paces = []Pace{
	{PaceRelaxed, "Relaxed", 150},
	{PaceNormal, "Normal", 100},
	{PaceFast, "Fast", 60},
}

var ErrInvalidPace = errors.New("unknown pace")

func PaceLabel(id string) string {
	for _, p := range Paces {
		if p.ID == id {
			return p.Name + " pace"
		}
	}
	return ""
}

func (e *emojixUsecase) TurnLength(pace string) time.Duration { return e.paced(pace).Turn }

func (e *emojixUsecase) paced(id string) Timings {
	t := e.timings
	for _, p := range Paces {
		if p.ID == id {
			t.Turn, t.Pick = t.Turn*p.percent/100, t.Pick*p.percent/100
		}
	}
	return t
}
