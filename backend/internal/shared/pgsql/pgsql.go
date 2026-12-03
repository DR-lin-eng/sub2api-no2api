// Package pgsql centralizes the PostgreSQL driver (jackc/pgx/v5 via
// database/sql) and the small helpers repositories need on top of it.
package pgsql

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
)

// DriverName is the database/sql driver name registered by pgx stdlib.
const DriverName = "pgx"

// Error is the PostgreSQL server error type returned by the driver.
type Error = pgconn.PgError

// Open opens a database/sql pool backed by pgx. Always open PostgreSQL through
// this function (or NewConnector) so every connection gets the compatibility
// type registrations in compat.go.
func Open(dsn string) (*sql.DB, error) {
	connector, err := NewConnector(dsn)
	if err != nil {
		return nil, err
	}
	return sql.OpenDB(connector), nil
}

// NewConnector parses dsn and returns a pgx-backed driver.Connector.
func NewConnector(dsn string) (driver.Connector, error) {
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	return stdlib.GetConnector(*cfg, stdlib.OptionAfterConnect(registerCompatTypes)), nil
}

// IsDriver reports whether db is backed by the pgx PostgreSQL driver.
func IsDriver(db *sql.DB) bool {
	if db == nil {
		return false
	}
	_, ok := db.Driver().(*stdlib.Driver)
	return ok
}

// AsError returns the PostgreSQL server error wrapped in err, if any.
func AsError(err error) (*Error, bool) {
	var pgErr *Error
	if !errors.As(err, &pgErr) || pgErr == nil {
		return nil, false
	}
	return pgErr, true
}

// ErrorCode returns the SQLSTATE wrapped in err, or "" when err is not a
// PostgreSQL server error.
func ErrorCode(err error) string {
	if pgErr, ok := AsError(err); ok {
		return pgErr.Code
	}
	return ""
}

// QuoteIdentifier quotes name for use as an SQL identifier.
func QuoteIdentifier(name string) string {
	return pgx.Identifier{name}.Sanitize()
}

// QuoteLiteral quotes literal for use as an SQL string literal. Prefer query
// parameters; this exists for statements that cannot take them (DDL).
func QuoteLiteral(literal string) string {
	literal = strings.ReplaceAll(literal, "\x00", "")
	literal = strings.ReplaceAll(literal, `'`, `''`)
	if strings.Contains(literal, `\`) {
		return ` E'` + strings.ReplaceAll(literal, `\`, `\\`) + `'`
	}
	return `'` + literal + `'`
}

// connUnwrapper is implemented by driver.Conn wrappers (e.g. server timing).
type connUnwrapper interface {
	Unwrap() driver.Conn
}

// CopyFrom bulk-inserts rows with the PostgreSQL COPY protocol. The COPY is a
// single statement, so it is atomic without an explicit transaction.
func CopyFrom(ctx context.Context, db *sql.DB, table string, columns []string, rows [][]any) (int64, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = conn.Close() }()

	var copied int64
	err = conn.Raw(func(driverConn any) error {
		for {
			wrapper, ok := driverConn.(connUnwrapper)
			if !ok {
				break
			}
			driverConn = wrapper.Unwrap()
		}
		pgxConn, ok := driverConn.(*stdlib.Conn)
		if !ok {
			return fmt.Errorf("pgsql: COPY requires the pgx driver, got %T", driverConn)
		}
		n, copyErr := pgxConn.Conn().CopyFrom(ctx, pgx.Identifier{table}, columns, pgx.CopyFromRows(rows))
		copied = n
		return copyErr
	})
	return copied, err
}
