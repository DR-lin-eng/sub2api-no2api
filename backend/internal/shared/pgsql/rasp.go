package pgsql

import (
	"context"
	"database/sql/driver"
	"errors"
	"sync/atomic"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/rasp"
	"github.com/jackc/pgx/v5/stdlib"
)

// ProtectRuntime wraps the primary pgx connector below optional timing wrappers.
// Activate after embedded migrations, before the pool is exposed to application
// traffic. Even connections reused from startup see the same active policy.
func ProtectRuntime(base driver.Connector, guard *rasp.Guard) (driver.Connector, func()) {
	if guard == nil {
		return base, func() {}
	}
	c := &runtimeConnector{Connector: base}
	return c, func() { c.guard.Store(guard) }
}

type runtimeConnector struct {
	driver.Connector
	guard atomic.Pointer[rasp.Guard]
}

func (c *runtimeConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	pg, ok := conn.(*stdlib.Conn)
	if !ok {
		_ = conn.Close()
		return nil, errors.New("runtime SQL protection requires the pgx connector")
	}
	return &runtimeConn{Conn: pg, owner: c}, nil
}

// Embed the concrete pgx connection to retain BeginTx, ResetSession, Ping and
// CheckNamedValue. Unwrap preserves the driver's native CopyFrom path.
type runtimeConn struct {
	*stdlib.Conn
	owner *runtimeConnector
}

func (c *runtimeConn) Unwrap() driver.Conn { return c.Conn }

func (c *runtimeConn) Prepare(query string) (driver.Stmt, error) {
	return c.PrepareContext(context.Background(), query)
}

func (c *runtimeConn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	if err := c.owner.guard.Load().CheckSQL(ctx, query); err != nil {
		return nil, err
	}
	return c.Conn.PrepareContext(ctx, query)
}

func (c *runtimeConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if err := c.owner.guard.Load().CheckSQL(ctx, query); err != nil {
		return nil, err
	}
	return c.Conn.ExecContext(ctx, query, args)
}

func (c *runtimeConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if err := c.owner.guard.Load().CheckSQL(ctx, query); err != nil {
		return nil, err
	}
	return c.Conn.QueryContext(ctx, query, args)
}
