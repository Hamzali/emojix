package repository

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

type DBTX interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func findOne[T any](ctx context.Context, db DBTX, columns func(*T) []any, query string, args ...any) (T, error) {
	var found T
	err := db.QueryRowContext(ctx, query, args...).Scan(columns(&found)...)
	return found, err
}

func findAll[T any](ctx context.Context, db DBTX, columns func(*T) []any, query string, args ...any) ([]T, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	all := []T{}
	for rows.Next() {
		var found T
		if err := rows.Scan(columns(&found)...); err != nil {
			return nil, err
		}
		all = append(all, found)
	}
	return all, rows.Err()
}

func countByID(ctx context.Context, db DBTX, query string, args ...any) (map[string]int, error) {
	type group struct {
		id    string
		count int
	}
	groups, err := findAll(ctx, db, func(g *group) []any { return []any{&g.id, &g.count} }, query, args...)
	counts := map[string]int{}
	for _, g := range groups {
		counts[g.id] = g.count
	}
	return counts, err
}

func changedRow(ctx context.Context, db DBTX, query string, args ...any) (bool, error) {
	res, err := db.ExecContext(ctx, query, args...)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

type timeColumn struct{ to *time.Time }

func TimeColumn(to *time.Time) sql.Scanner { return timeColumn{to} }

func (c timeColumn) Scan(value any) error {
	var micros sql.NullInt64
	if err := micros.Scan(value); err != nil {
		return err
	}
	*c.to = time.Time{}
	if micros.Valid {
		*c.to = time.UnixMicro(micros.Int64)
	}
	return nil
}

type alternativesColumn struct{ to *[]string }

func (c alternativesColumn) Scan(value any) error {
	var joined sql.NullString
	if err := joined.Scan(value); err != nil {
		return err
	}
	*c.to = strings.FieldsFunc(joined.String, func(r rune) bool { return r == '|' })
	return nil
}
