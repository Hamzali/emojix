package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"emojix/usecase"
)

func main() {
	if len(os.Args) < 2 {
		usage(os.Stderr)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "serve":
		ctx, stopCatchingSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		context.AfterFunc(ctx, stopCatchingSignals)
		err = serve(ctx, os.Args[2:])
	case "migrate":
		err = migrate(os.Args[2:])
	case "dev":
		err = dev(os.Args[2:])
	case "stats":
		err = stats(context.Background(), os.Stdout, os.Args[2:])
	case "help", "-h", "--help":
		usage(os.Stderr)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", os.Args[1])
		usage(os.Stderr)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func usage(w io.Writer) {
	fmt.Fprintf(w, `usage: emojix <command>

commands:
  serve              start the game server (sets up or updates the db first)
  migrate <action>   db: up | reset | seed | fresh | create <name>
  dev                serve with auto-reload on source changes
  stats              show what happened in the games of a db, without changing it

flags (migrate, stats):
  -db string   sqlite file (default emojix.db)

flags (stats):
  -turns       also list every turn
  -names       show nicknames

flags (serve, dev):
`)
	fs := serveFlags(&serveConfig{timings: usecase.DefaultTimings})
	fs.SetOutput(w)
	fs.PrintDefaults()
}
