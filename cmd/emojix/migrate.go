package main

import (
	"emojix"
	"emojix/repository"
	"flag"
	"fmt"
	"os"
)

const migrationsSourceDir = "./database/migrations"

func migrate(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("migrate needs an action: up | reset | seed | fresh | create <name>")
	}
	action := args[0]
	rest := args[1:]

	fs := flag.NewFlagSet("migrate", flag.ContinueOnError)
	dbName := fs.String("db", "emojix.db", "sqlite file")
	var createName string
	if action == "create" {
		if len(rest) < 1 {
			return fmt.Errorf("migrate create needs a name")
		}
		createName = rest[0]
		rest = rest[1:]
	}
	if err := fs.Parse(rest); err != nil {
		return err
	}

	switch action {
	case "reset":
		return removeDB(*dbName)
	case "fresh":
		if err := removeDB(*dbName); err != nil {
			return err
		}
		return withMigrator(*dbName, upAndSeed)
	case "up":
		return withMigrator(*dbName, (*repository.Migrator).UpCmd)
	case "seed":
		return withMigrator(*dbName, (*repository.Migrator).SeedCmd)
	case "create":
		return repository.CreateMigration(migrationsSourceDir, createName)
	default:
		return fmt.Errorf("unknown migrate action %q", action)
	}
}

func upAndSeed(m *repository.Migrator) error {
	if err := m.UpCmd(); err != nil {
		return err
	}
	return m.SeedCmd()
}

func removeDB(dbName string) error {
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		if err := os.Remove(dbName + suffix); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func withMigrator(dbName string, fn func(*repository.Migrator) error) error {
	db, err := repository.OpenWithoutForeignKeys(dbName)
	if err != nil {
		return err
	}
	defer db.Close()
	m, err := repository.NewSQLiteMigrator(db, emojix.DatabaseFS())
	if err != nil {
		return err
	}
	return fn(m)
}
