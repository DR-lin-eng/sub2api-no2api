package rasp

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPostgresCommandContract(t *testing.T) {
	g := New(Block, false)
	common := []string{"-h", "pg", "-p", "5432", "-U", "app", "-d", "app"}
	dump := &exec.Cmd{
		Path: "/usr/bin/pg_dump",
		Args: append(append([]string{"pg_dump"}, common...), "--no-owner", "--no-acl", "--clean", "--if-exists"),
	}
	restore := &exec.Cmd{
		Path: "/usr/bin/psql",
		Args: append(append([]string{"psql"}, common...), "--single-transaction", "--no-psqlrc", "--no-password",
			"--set=ON_ERROR_STOP=1", "--command", "\\restrict "+strings.Repeat("a", 64), "--file=-"),
	}
	require.NoError(t, g.CheckPostgresCommand(t.Context(), dump, false))
	require.NoError(t, g.CheckPostgresCommand(t.Context(), restore, true))
	for _, change := range []func(*exec.Cmd){
		func(c *exec.Cmd) { c.Path = "/usr/bin/other" },
		func(c *exec.Cmd) { c.Path = "psql" },
		func(c *exec.Cmd) { c.Args[2] = "--help" },
		func(c *exec.Cmd) { c.Args[4] = "0" },
		func(c *exec.Cmd) { c.Args[6] = "test\nuser" },
		func(c *exec.Cmd) { c.Args[8] = "host=unused" },
		func(c *exec.Cmd) { c.Args[8] = "postgres://example.org" },
		func(c *exec.Cmd) { c.Args[14] = "SELECT 1" },
		func(c *exec.Cmd) { c.Args = append(c.Args, "--help") },
		func(c *exec.Cmd) { c.Args = nil },
	} {
		cmd := &exec.Cmd{Path: restore.Path, Args: append([]string(nil), restore.Args...)}
		change(cmd)
		require.ErrorIs(t, g.CheckPostgresCommand(t.Context(), cmd, true), ErrBlocked)
		require.NoError(t, New(Audit, false).CheckPostgresCommand(t.Context(), cmd, true))
		require.NoError(t, New(Off, false).CheckPostgresCommand(t.Context(), cmd, true))
	}
}

func TestNativeHelpersAllowOnlyBundledRuntimeAndStaticScript(t *testing.T) {
	dir := t.TempDir()
	node := filepath.Join(dir, "cua_node", "bin", "node")
	module := filepath.Join(dir, "native", "remote-control-device-key.node")
	const script = "fixed fixture"
	g := New(Block, false)
	cmd := &exec.Cmd{Path: node, Args: []string{node, "-e", script}}
	require.NoError(t, g.CheckNode(t.Context(), cmd, script, false))
	cmd.Args = append(cmd.Args, module)
	require.NoError(t, g.CheckNode(t.Context(), cmd, script, true))
	require.ErrorIs(t, g.CheckNode(t.Context(), cmd, "changed script", true), ErrBlocked)
	cmd.Args[3] = filepath.Join(t.TempDir(), "native", "remote-control-device-key.node")
	require.ErrorIs(t, g.CheckNode(t.Context(), cmd, script, true), ErrBlocked)
	cmd.Path = filepath.Join(dir, "node")
	require.ErrorIs(t, g.CheckNode(t.Context(), cmd, script, true), ErrBlocked)
}
