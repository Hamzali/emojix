package main

import (
	"emojix/usecase"
	"testing"
	"time"
)

func TestParseServeFlags(t *testing.T) {
	cfg, err := parseServeFlags(nil)
	if err != nil || cfg.addr != "0.0.0.0:9000" || cfg.db != "emojix.db" || cfg.timings != usecase.DefaultTimings {
		t.Errorf("defaults: %+v, %v", cfg, err)
	}
	cfg, err = parseServeFlags([]string{"-addr", "127.0.0.1:1", "-turn", "8s", "-gap", "0"})
	if err != nil || cfg.addr != "127.0.0.1:1" || cfg.timings.Turn != 8*time.Second || cfg.timings.Gap != 0 {
		t.Errorf("custom: %+v, %v", cfg, err)
	}
	for _, args := range [][]string{
		{"oops", "-addr", "127.0.0.1:1"}, {"-turn", "0"}, {"-pick", "-1s"}, {"-gap", "-1s"},
	} {
		if _, err := parseServeFlags(args); err == nil {
			t.Errorf("%v: want error", args)
		}
	}
}
