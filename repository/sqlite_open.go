package repository

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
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

// foreignKeysOff returns a connection with foreign keys unenforced, which SQLite
// needs to drop and recreate a table other rows point at. The setting can't be
// changed inside a transaction. restore puts it back and releases the connection.
func foreignKeysOff(db *sql.DB) (conn *sql.Conn, restore func(), err error) {
	ctx := context.Background()
	conn, err = db.Conn(ctx)
	if err != nil {
		return nil, nil, err
	}
	var before int
	if err = conn.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&before); err == nil {
		_, err = conn.ExecContext(ctx, "PRAGMA foreign_keys = OFF")
	}
	if err != nil {
		conn.Close()
		return nil, nil, err
	}
	return conn, func() {
		_, _ = conn.ExecContext(ctx, fmt.Sprintf("PRAGMA foreign_keys = %d", before))
		conn.Close()
	}, nil
}

// RemoveSqliteDB deletes a database and the journal files next to it. A leftover
// -wal would otherwise be picked up by the next database of the same name.
func RemoveSqliteDB(fileName string) error {
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		if err := os.Remove(fileName + suffix); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
