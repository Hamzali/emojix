package repository

import (
	"database/sql"
	"fmt"
	"net/url"
)

// sqliteDSN carries the connection settings in the DSN because PRAGMAs apply to
// a single connection and database/sql opens them on demand.
//
// Transactions start as IMMEDIATE (take the write lock up front): a deferred one
// that reads and then writes fails with SQLITE_BUSY without ever waiting.
func sqliteDSN(fileName string) string {
	params := url.Values{
		"_pragma": {"busy_timeout(5000)", "foreign_keys(1)", "journal_mode(WAL)"},
		"_txlock": {"immediate"},
	}
	return "file:" + url.PathEscape(fileName) + "?" + params.Encode()
}

// HasColumn reports whether table has column, for tools that also read databases
// from before or after the latest migration.
func HasColumn(db *sql.DB, table, column string) (bool, error) {
	var n int
	err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?`, table, column).Scan(&n)
	return n > 0, err
}

// OpenReadOnly opens an existing database for looking only, also while a server
// is using it. It fails if there is no such file.
func OpenReadOnly(fileName string) (*sql.DB, error) {
	params := url.Values{
		"mode":    {"ro"},
		"_pragma": {"busy_timeout(5000)", "query_only(1)"},
	}
	db, err := sql.Open("sqlite", "file:"+url.PathEscape(fileName)+"?"+params.Encode())
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("open %s: %w", fileName, err)
	}
	return db, nil
}
