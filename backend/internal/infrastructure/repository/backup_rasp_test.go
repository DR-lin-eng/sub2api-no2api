package repository

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/rasp"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pgsql"
	"github.com/stretchr/testify/require"
)

func TestRASPDumperReleasesLockAndRejectsUnexpectedCommand(t *testing.T) {
	before := rasp.Current()
	rasp.Install(rasp.New(rasp.Block, false))
	t.Cleanup(func() { rasp.Install(before) })
	dumper, mock := newTestPgDumper(t, func(ctx context.Context, _ string, _ ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "/unused/fixture")
	})
	expectBackupMigrationLock(mock)
	expectBackupMigrationUnlock(mock)
	reader, err := dumper.Dump(t.Context())
	require.Nil(t, reader)
	require.ErrorIs(t, err, rasp.ErrBlocked)
	require.NoError(t, mock.ExpectationsWereMet())
	err = dumper.Restore(t.Context(), strings.NewReader("SELECT 1;\n"))
	require.ErrorIs(t, err, rasp.ErrBlocked)
}

// Opt-in local Docker fixture only. Use a freshly created database and never
// overwrite an existing one. Both subprocesses run with the block policy.
func TestRASPDumperPostgresRoundTrip(t *testing.T) {
	if os.Getenv("RASP_TEST_LOCAL_PG_TOOLS") != "1" {
		t.Skip("requires pg_dump and psql inside a disposable local PostgreSQL container")
	}
	cfg := &config.Config{Database: config.DatabaseConfig{
		Host: "/var/run/postgresql", Port: 5432, User: "rasp", DBName: "rasp_backup_test", SSLMode: "disable",
	}}
	ctx := t.Context()
	db, err := pgsql.Open(cfg.Database.DSN())
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	var empty bool
	require.NoError(t, db.QueryRowContext(ctx, "SELECT NOT EXISTS (SELECT FROM pg_class WHERE relnamespace='public'::regnamespace)").Scan(&empty))
	require.True(t, empty, "requires a fresh test database")
	old := rasp.Current()
	guard := rasp.New(rasp.Block, false)
	rasp.Install(guard)
	t.Cleanup(func() { rasp.Install(old) })
	_, err = db.ExecContext(ctx, "CREATE TABLE fixture(value text)")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, "INSERT INTO fixture VALUES ($1)", "round trip")
	require.NoError(t, err)
	dumper := NewPgDumper(cfg, db)
	r, err := dumper.Dump(ctx)
	require.NoError(t, err)
	backup, err := io.ReadAll(r)
	require.NoError(t, r.Close())
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, "DELETE FROM fixture")
	require.NoError(t, err)
	require.NoError(t, dumper.Restore(ctx, bytes.NewReader(backup)))
	var value string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT value FROM fixture").Scan(&value))
	require.Equal(t, "round trip", value)
	for _, stat := range guard.Snapshot().Rules {
		require.Zero(t, stat.Hits)
	}
}
