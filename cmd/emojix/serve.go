package main

import (
	"context"
	"emojix"
	"emojix/repository"
	"emojix/service"
	"emojix/usecase"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"time"
)

// serve runs the game until ctx is done. It needs nothing but the binary: the
// database is created, migrated and filled with words on the way up.
func serve(ctx context.Context, args []string) error {
	cfg, err := parseServeFlags(args)
	if err != nil {
		return err
	}
	host, port, err := net.SplitHostPort(cfg.addr)
	if err != nil {
		return fmt.Errorf("invalid -addr: %w", err)
	}

	// Claim the port first: a second copy must fail before it touches the db.
	ln, err := net.Listen("tcp", cfg.addr)
	if err != nil {
		return err
	}
	defer ln.Close()

	if err := withMigrator(cfg.db, upAndSeed); err != nil {
		return fmt.Errorf("prepare database %s: %w", cfg.db, err)
	}
	db, err := repository.InitSqliteDB(cfg.db)
	if err != nil {
		return err
	}
	defer db.Close()
	loop := service.NewGameLoop(service.NewRealClock())
	defer loop.Stop()

	fmt.Printf("starting server on http://localhost:%s...\n", port)
	ip := net.ParseIP(host)
	if os.Getenv("ENV") != "prod" && (host == "" || (ip != nil && ip.IsUnspecified())) {
		if localIP := getLocalIP(); localIP != "" {
			fmt.Printf("on your network: http://%s\n", net.JoinHostPort(localIP, port))
		}
	}

	return emojix.NewWebServer(
		usecase.NewEmojixUsecase(
			repository.NewUserRepository(db),
			repository.NewGameRepository(db),
			repository.NewWordRepository(db),
			repository.NewUnitOfWorkFactory(db),
			service.NewGameNotifier(),
			loop,
			service.NewRealClock(),
			usecase.WithTimings(cfg.timings),
		),
		emojix.NewHTMLView(),
		emojix.WithHealthCheck(func(ctx context.Context) error {
			var n int
			return db.QueryRowContext(ctx, "SELECT COUNT(*) FROM word_lists").Scan(&n)
		}),
	).Serve(ctx, ln)
}

type serveConfig struct {
	db, addr string
	timings  usecase.Timings
}

// minPhase keeps a typo like "-turn 0" from spinning the game loop.
const minPhase = 100 * time.Millisecond

func parseServeFlags(args []string) (serveConfig, error) {
	cfg := serveConfig{timings: usecase.DefaultTimings}
	t := &cfg.timings
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.StringVar(&cfg.db, "db", "emojix.db", "sqlite file")
	fs.StringVar(&cfg.addr, "addr", "0.0.0.0:9000", "listen address")
	fs.DurationVar(&t.Turn, "turn", t.Turn, "guessing time per turn")
	fs.DurationVar(&t.Pick, "pick", t.Pick, "time for the teller to pick a word")
	fs.DurationVar(&t.Gap, "gap", t.Gap, "pause between turns")
	fs.DurationVar(&t.Rejoin, "rejoin", t.Rejoin, "how long a player may be disconnected before losing the seat")
	if err := fs.Parse(args); err != nil {
		return cfg, err
	}
	// flag stops at the first stray argument and would ignore the rest.
	if fs.NArg() > 0 {
		return cfg, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if t.Turn < minPhase || t.Pick < minPhase || t.Rejoin < minPhase || t.Gap < 0 {
		return cfg, fmt.Errorf("-turn, -pick and -rejoin must be at least %v and -gap not negative", minPhase)
	}
	return cfg, nil
}

func getLocalIP() string {
	conn, err := net.Dial("udp", "8.8.8.8:80")
	if err != nil {
		log.Println(err)
		return ""
	}
	defer conn.Close()
	return conn.LocalAddr().(*net.UDPAddr).IP.String()
}
