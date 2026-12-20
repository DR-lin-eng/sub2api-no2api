//go:build integration

package pgsql

import (
	"database/sql"
	"os"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/rasp"
	"github.com/stretchr/testify/require"
)

func TestRASPPostgres(t *testing.T) {
	dsn := os.Getenv("RASP_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("requires an isolated PostgreSQL fixture")
	}
	for _, mode := range []rasp.Mode{rasp.Off, rasp.Audit, rasp.Block} {
		t.Run(string(mode), func(t *testing.T) {
			ctx := t.Context()
			connector, err := NewConnector(dsn)
			require.NoError(t, err)
			guard := rasp.New(mode, false)
			wrapped, activate := ProtectRuntime(connector, guard)
			db := sql.OpenDB(wrapped)
			defer func() { require.NoError(t, db.Close()) }()
			db.SetMaxOpenConns(1)
			require.True(t, IsDriver(db))

			// The same physical session must transition from migrations to
			// protected application traffic without losing its temp table.
			_, err = db.ExecContext(ctx, "CREATE TEMP TABLE rasp_data(value text); SELECT 1")
			require.NoError(t, err)
			activate()
			tx, err := db.BeginTx(ctx, nil)
			require.NoError(t, err)
			defer func() { _ = tx.Rollback() }()
			stmt, err := tx.PrepareContext(ctx, "INSERT INTO rasp_data VALUES ($1)")
			require.NoError(t, err)
			const value = "a user's ordinary text; SELECT pg_sleep(0)"
			_, err = stmt.ExecContext(ctx, value)
			require.NoError(t, err)
			require.NoError(t, stmt.Close())
			var got string
			require.NoError(t, tx.QueryRowContext(ctx, "SELECT value FROM rasp_data").Scan(&got))
			require.Equal(t, value, got)
			require.NoError(t, tx.Commit())
			n, err := CopyFrom(ctx, db, "rasp_data", []string{"value"}, [][]any{{"one"}, {"two"}})
			require.NoError(t, err)
			require.EqualValues(t, 2, n)
			for _, stat := range guard.Snapshot().Rules {
				require.Zero(t, stat.Hits)
			}
			_, err = db.ExecContext(ctx, "INSERT INTO rasp_data VALUES ('three'); SELECT 2")
			if mode == rasp.Block {
				require.ErrorIs(t, err, rasp.ErrBlocked)
				_, err = db.PrepareContext(ctx, "SELECT pg_sleep(0)")
				require.ErrorIs(t, err, rasp.ErrBlocked)
				_, err = db.QueryContext(ctx, "SELECT pg_sleep(0)")
				require.ErrorIs(t, err, rasp.ErrBlocked)
			} else {
				require.NoError(t, err)
			}
			var rows int
			require.NoError(t, db.QueryRowContext(ctx, "SELECT count(*) FROM rasp_data").Scan(&rows))
			if mode == rasp.Block {
				require.Equal(t, 3, rows)
			} else {
				require.Equal(t, 4, rows)
			}
			var total uint64
			for _, stat := range guard.Snapshot().Rules {
				total += stat.Hits
			}
			require.Equal(t, map[rasp.Mode]uint64{rasp.Block: 3, rasp.Audit: 1, rasp.Off: 0}[mode], total)
		})
	}
}
