package repository

import (
	"database/sql"
	"fmt"
	"net/url"

	_ "modernc.org/sqlite"
)

const waitForOtherWriters = "busy_timeout(5000)"

func InitSqliteDB(fileName string) (*sql.DB, error) {
	return open(fileName, url.Values{
		"_pragma": {waitForOtherWriters, "foreign_keys(1)", "journal_mode(WAL)"},
		"_txlock": {"immediate"},
	})
}

func OpenWithoutForeignKeys(fileName string) (*sql.DB, error) {
	return open(fileName, url.Values{"_pragma": {waitForOtherWriters, "foreign_keys(0)"}})
}

func OpenReadOnly(fileName string) (*sql.DB, error) {
	return open(fileName, url.Values{"mode": {"ro"}, "_pragma": {waitForOtherWriters, "query_only(1)"}})
}

func open(fileName string, settings url.Values) (*sql.DB, error) {
	db, err := sql.Open("sqlite", "file:"+url.PathEscape(fileName)+"?"+settings.Encode())
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("open %s: %w", fileName, err)
	}
	return db, nil
}

func HasColumn(db *sql.DB, table, column string) (bool, error) {
	var n int
	err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?`, table, column).Scan(&n)
	return n > 0, err
}
