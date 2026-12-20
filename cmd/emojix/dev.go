package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

var embeddedDirs = []string{"static", "template", "database", "emoji"}

func dev(args []string) error {
	if _, err := parseServeFlags(args); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	tmp, err := os.MkdirTemp("", "emojix-dev")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	bin := filepath.Join(tmp, "emojix")

	stamp := sourceStamp()
	stopServer, err := buildAndServe(bin, args)
	if err != nil {
		return err
	}
	fmt.Println("dev: watching .go files and", strings.Join(embeddedDirs, ", "))

	tick := time.NewTicker(300 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			stopServer()
			return nil
		case <-tick.C:
			if s := sourceStamp(); s != stamp {
				stamp = s
				fmt.Println("dev: reload")
				stopServer()
				if stopServer, err = buildAndServe(bin, args); err != nil {
					return err
				}
			}
		}
	}
}

func buildAndServe(bin string, args []string) (stop func(), err error) {
	build := exec.Command("go", "build", "-o", bin, "./cmd/emojix")
	build.Stdout, build.Stderr = os.Stdout, os.Stderr
	if err := build.Run(); err != nil {
		fmt.Println("dev: build failed, waiting for changes")
		return func() {}, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	server := exec.CommandContext(ctx, bin, append([]string{"serve"}, args...)...)
	server.Stdout, server.Stderr = os.Stdout, os.Stderr
	server.Cancel = func() error { return server.Process.Signal(os.Interrupt) }
	server.WaitDelay = 2 * time.Second
	if err := server.Start(); err != nil {
		cancel()
		return nil, err
	}
	return func() {
		cancel()
		_ = server.Wait()
	}, nil
}

func sourceStamp() string {
	var b strings.Builder
	_ = filepath.WalkDir(".", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		top, _, _ := strings.Cut(filepath.ToSlash(path), "/")
		if filepath.Ext(path) == ".go" || slices.Contains(embeddedDirs, top) {
			if info, err := d.Info(); err == nil {
				fmt.Fprintf(&b, "%s\x00%s\x00%d\x00", path, info.ModTime(), info.Size())
			}
		}
		return nil
	})
	return b.String()
}
