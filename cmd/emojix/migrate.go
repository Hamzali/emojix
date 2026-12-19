package main

import (
	"database/sql"
	"emojix"
	"emojix/repository"
	"flag"
	"fmt"
	"os"

	_ "modernc.org/sqlite"
)

// migrationsDir is where `migrate create` writes. Reading uses the embedded copy.
const migrationsDir = "./database/migrations"

func migrate(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("migrate needs an action: up | reset | seed | fresh | create <name>")
	}
	action := args[0]
	rest := args[1:]

	fs := flag.NewFlagSet("migrate", flag.ContinueOnError)
	dbName := fs.String("db", "emojix.db", "sqlite file")

	// create takes a name before flags: migrate create add_foo -db x.db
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
		return repository.CreateMigration(migrationsDir, createName)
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

// removeDB deletes the database with its side files: SQLite could otherwise
// replay a leftover WAL or journal into the next database of the same name.
func removeDB(dbName string) error {
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		if err := os.Remove(dbName + suffix); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// withMigrator uses its own plain connection, not InitSqliteDB: a migration
// that rebuilds a table drops the old one, which foreign keys would block.
func withMigrator(dbName string, fn func(*repository.Migrator) error) error {
	db, err := sql.Open("sqlite", dbName)
	if err != nil {
		return err
	}
	defer db.Close()
	// One connection, so the setting holds for everything below.
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA busy_timeout = 5000"); err != nil {
		return err
	}

	m, err := repository.NewSQLiteMigrator(db, emojix.DatabaseFS())
	if err != nil {
		return err
	}
	return fn(m)
}
