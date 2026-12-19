package repository

import "net/url"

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
