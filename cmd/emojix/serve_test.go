package main

import (
	"emojix/usecase"
	"strings"
	"testing"
	"time"
)

func TestParseServeFlags(t *testing.T) {
	cfg, err := parseServeFlags(nil)
	if err != nil || cfg.addr != "0.0.0.0:9000" || cfg.db != "emojix.db" || cfg.timings != usecase.DefaultTimings {
		t.Errorf("defaults: %+v, %v", cfg, err)
	}
	cfg, err = parseServeFlags([]string{"-addr", "127.0.0.1:1", "-turn", "8s", "-gap", "0", "-rejoin", "2s", "-rounds", "3"})
	if err != nil || cfg.addr != "127.0.0.1:1" || cfg.timings.Turn != 8*time.Second || cfg.timings.Gap != 0 || cfg.timings.Rejoin != 2*time.Second || cfg.timings.Rounds != 3 {
		t.Errorf("custom: %+v, %v", cfg, err)
	}
	for _, args := range [][]string{
		{"oops", "-addr", "127.0.0.1:1"}, {"-turn", "0"}, {"-pick", "-1s"}, {"-gap", "-1s"}, {"-rejoin", "0"}, {"-rounds", "0"},
	} {
		if _, err := parseServeFlags(args); err == nil {
			t.Errorf("%v: want error", args)
		}
	}
}

func TestHelpShowsTheDefaultTimings(t *testing.T) {
	var help strings.Builder
	usage(&help)
	d := usecase.DefaultTimings
	for _, want := range []time.Duration{d.Turn, d.Pick, d.Gap, d.Rejoin} {
		if !strings.Contains(help.String(), want.String()) {
			t.Errorf("the help does not show the default %v:\n%s", want, help.String())
		}
	}
	if !strings.Contains(help.String(), "-rounds int") || !strings.Contains(help.String(), "(default 2)") {
		t.Errorf("the help does not show the default rounds:\n%s", help.String())
	}
}
