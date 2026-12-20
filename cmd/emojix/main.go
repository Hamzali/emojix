package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "serve":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		context.AfterFunc(ctx, stop) // a second signal kills at once
		err = serve(ctx, os.Args[2:])
	case "migrate":
		err = migrate(os.Args[2:])
	case "dev":
		err = dev(os.Args[2:])
	case "stats":
		err = stats(context.Background(), os.Stdout, os.Args[2:])
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", os.Args[1])
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `usage: emojix <command>

commands:
  serve              start the game server (sets up or updates the db first)
  migrate <action>   db: up | reset | seed | fresh | create <name>
  dev                serve with auto-reload on source changes
  stats              show what happened in the games of a db, without changing it

flags (serve, migrate, dev, stats):
  -db string   sqlite file (default emojix.db)

flags (serve, dev):
  -addr string             listen address (default 0.0.0.0:9000)
  -turn, -pick, -gap dur   game pacing (default 80s, 20s, 8s)

flags (stats):
  -turns       also list every turn
  -names       show nicknames
`)
}
