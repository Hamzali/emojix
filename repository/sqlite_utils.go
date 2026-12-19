package repository

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path"
	"strings"
	"time"
)

type Migration struct {
	Name      string
	AppliedAt string
}

type Migrator struct {
	fsys             fs.FS // migrations/*.sql and seed.sql
	db               *sql.DB
	migrationFiles   []string
	appliedMigration []Migration
}

func NewSQLiteMigrator(db *sql.DB, fsys fs.FS) (*Migrator, error) {
	migrator := Migrator{fsys: fsys, db: db}
	err := migrator.init()

	return &migrator, err
}

func (m *Migrator) init() error {
	err := m.setupMigrationTable()
	if err != nil {
		return err
	}

	m.appliedMigration, err = m.readAppliedMigrations()
	if err != nil {
		return err
	}

	m.migrationFiles, err = m.readLocalMigrationFiles()
	if err != nil {
		return err
	}

	return nil
}

func (m *Migrator) setupMigrationTable() error {
	_, err := m.db.Exec(`
		CREATE TABLE IF NOT EXISTS migrations (
			name TEXT PRIMARY KEY,
			applied_at TEXT NOT NULL
		);
	`)
	return err
}

func (m *Migrator) readAppliedMigrations() ([]Migration, error) {
	appliedMigrations := []Migration{}
	rows, err := m.db.Query("select * from migrations order by name;")
	if err != nil {
		return appliedMigrations, err
	}

	defer rows.Close()

	for rows.Next() {
		migration := Migration{}

		err := rows.Scan(&migration.Name, &migration.AppliedAt)

		if err != nil {
			return appliedMigrations, err
		}

		appliedMigrations = append(appliedMigrations, migration)
	}

	return appliedMigrations, rows.Err()
}

func (m *Migrator) readLocalMigrationFiles() ([]string, error) {
	result := []string{}

	migrationsDir, err := fs.ReadDir(m.fsys, "migrations")
	if err != nil {
		return result, err
	}

	for _, migrationFile := range migrationsDir {
		result = append(result, migrationFile.Name())
	}

	return result, nil
}

// CreateMigration writes a new migration file named "<unix>_<name>.sql" in dir.
func CreateMigration(dir, name string) error {
	if name == "" {
		return errors.New("invalid migration name")
	}
	filename := fmt.Sprintf("%d_%s.sql", time.Now().Unix(), name)

	err := os.WriteFile(path.Join(dir, filename), []byte("-- write your migration here"), 0644)

	if err != nil {
		return err
	}

	return nil
}

func (m *Migrator) isMigrationApplied(name string) bool {
	for _, mg := range m.appliedMigration {
		if mg.Name == name {
			return true
		}
	}

	return false
}
func (m *Migrator) UpCmd() error {

	for _, mf := range m.migrationFiles {
		if m.isMigrationApplied(mf) {
			continue
		}
		log.Printf("applying migration %s", mf)
		err := m.applyMigration(mf)
		if err != nil {
			log.Printf("failed to apply %s\n", mf)
			return err
		}
		// Keep the in-memory record in sync so a subsequent UpCmd in the same
		// process is a no-op rather than re-applying already-applied files.
		m.appliedMigration = append(m.appliedMigration, Migration{Name: mf})
	}

	return nil

}

// hasSQL reports whether anything but blank lines and -- comments is there.
func hasSQL(content string) bool {
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "--") {
			return true
		}
	}
	return false
}

func (m *Migrator) applyMigration(migrationName string) error {

	content, err := fs.ReadFile(m.fsys, path.Join("migrations", migrationName))
	if err != nil {
		return err
	}
	migrationSql := string(content)
	if !hasSQL(migrationSql) {
		return fmt.Errorf("migration %s has no SQL yet", migrationName)
	}

	tx, err := m.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, err = tx.Exec(migrationSql)

	if err != nil {
		return err
	}

	_, err = tx.Exec("INSERT INTO migrations (name, applied_at) VALUES (?, ?)", migrationName, time.Now().Format(time.RFC1123))

	if err != nil {
		return err
	}

	err = tx.Commit()
	if err != nil {
		return err
	}
	return nil
}

// SeedCmd loads the built-in words. seed.sql must only add missing rows, as it
// runs on every boot.
func (m *Migrator) SeedCmd() error {
	content, err := fs.ReadFile(m.fsys, "seed.sql")
	if err != nil {
		return err
	}
	seedSql := string(content)

	tx, err := m.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, err = tx.Exec(seedSql)
	if err != nil {
		return err
	}

	err = tx.Commit()
	if err != nil {
		return err
	}
	return nil
}
