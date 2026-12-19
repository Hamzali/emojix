package main

import (
	"emojix"
	"emojix/repository"
	"emojix/service"
	"emojix/usecase"
	"flag"
	"fmt"
	"log"
	"net"
)

func serve(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	dbName := fs.String("db", "emojix.db", "sqlite file")
	addr := fs.String("addr", "0.0.0.0:9000", "listen address")
	t := usecase.DefaultTimings
	fs.DurationVar(&t.Turn, "turn", t.Turn, "guessing time per turn")
	fs.DurationVar(&t.Pick, "pick", t.Pick, "time for the teller to pick a word")
	fs.DurationVar(&t.Gap, "gap", t.Gap, "pause between turns")
	if err := fs.Parse(args); err != nil {
		return err
	}

	_, port, err := net.SplitHostPort(*addr)
	if err != nil {
		return fmt.Errorf("invalid -addr: %w", err)
	}
	fmt.Printf("server running on http://localhost:%s...\n", port)
	if localIP := getLocalIP(); localIP != "" {
		fmt.Printf("server running on http://%s:%s...\n", localIP, port)
	}

	db, err := repository.InitSqliteDB(*dbName)
	if err != nil {
		return err
	}

	return emojix.NewWebServer(
		usecase.NewEmojixUsecase(
			repository.NewUserRepository(db),
			repository.NewGameRepository(db),
			repository.NewWordRepository(db),
			repository.NewUnitOfWorkFactory(db),
			service.NewGameNotifier(),
			service.NewGameLoop(service.NewRealClock()),
			service.NewRealClock(),
			usecase.WithTimings(t),
		),
		emojix.NewHTMLView(),
	).Start(*addr)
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
