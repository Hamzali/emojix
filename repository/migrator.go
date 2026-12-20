package repository

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Migrator struct {
	fsys fs.FS
	db   *sql.DB
}

func NewSQLiteMigrator(db *sql.DB, fsys fs.FS) (*Migrator, error) {
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS migrations (
			name TEXT PRIMARY KEY,
			applied_at TEXT NOT NULL
		)`)
	return &Migrator{fsys: fsys, db: db}, err
}

func CreateMigration(dir, name string) error {
	if name == "" {
		return errors.New("invalid migration name")
	}
	filename := fmt.Sprintf("%d_%s.sql", time.Now().Unix(), name)
	return os.WriteFile(filepath.Join(dir, filename), []byte("-- write your migration here"), 0644)
}

func (m *Migrator) UpCmd() error {
	files, err := fs.ReadDir(m.fsys, "migrations")
	if err != nil {
		return err
	}
	for _, file := range files {
		name := file.Name()
		var applied bool
		if err := m.db.QueryRow("SELECT EXISTS (SELECT 1 FROM migrations WHERE name = ?)", name).Scan(&applied); err != nil {
			return err
		}
		if applied {
			continue
		}
		log.Printf("applying migration %s", name)
		if err := m.applyMigration(name); err != nil {
			return fmt.Errorf("migration %s: %w", name, err)
		}
	}
	return nil
}

func (m *Migrator) applyMigration(name string) error {
	content, err := fs.ReadFile(m.fsys, "migrations/"+name)
	if err != nil {
		return err
	}
	if !hasSQL(string(content)) {
		return errors.New("no SQL yet")
	}
	return m.inTransaction(func(tx *sql.Tx) error {
		if _, err := tx.Exec(string(content)); err != nil {
			return err
		}
		_, err := tx.Exec("INSERT INTO migrations (name, applied_at) VALUES (?, ?)", name, time.Now().Format(time.RFC1123))
		return err
	})
}

func hasSQL(content string) bool {
	for line := range strings.Lines(content) {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "--") {
			return true
		}
	}
	return false
}

func (m *Migrator) SeedCmd() error {
	seed, err := fs.ReadFile(m.fsys, "seed.sql")
	if err != nil {
		return err
	}
	return m.inTransaction(func(tx *sql.Tx) error {
		_, err := tx.Exec(string(seed))
		return err
	})
}

func (m *Migrator) inTransaction(do func(*sql.Tx) error) error {
	tx, err := m.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := do(tx); err != nil {
		return err
	}
	return tx.Commit()
}
