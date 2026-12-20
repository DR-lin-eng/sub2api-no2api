package rasp

import (
	"context"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// CheckPostgresCommand checks the actual cmd immediately before execution.
// Passwords, command text, environment variables and stdin are never logged.
func (g *Guard) CheckPostgresCommand(ctx context.Context, cmd *exec.Cmd, restore bool) error {
	if g == nil || validPostgresCommand(cmd, restore) {
		return nil
	}
	return g.match(ctx, processCommand, "postgres_cli")
}

func validPostgresCommand(cmd *exec.Cmd, restore bool) bool {
	program := "pg_dump"
	if restore {
		program = "psql"
	}
	if cmd == nil || !filepath.IsAbs(cmd.Path) || strings.TrimSuffix(filepath.Base(cmd.Path), ".exe") != program ||
		len(cmd.Args) < 9 || cmd.Args[0] != program {
		return false
	}
	args := cmd.Args[1:]
	for i, flag := range []string{"-h", "-p", "-U", "-d"} {
		value := args[2*i+1]
		if args[2*i] != flag || value == "" || strings.HasPrefix(value, "-") || strings.ContainsAny(value, "\x00\r\n") {
			return false
		}
	}
	port, err := strconv.ParseUint(args[3], 10, 16)
	// libpq interprets a database name containing '=' or a URI as conninfo.
	if err != nil || port == 0 || strings.Contains(args[7], "=") || strings.Contains(args[7], "://") {
		return false
	}
	tail := args[8:]
	if !restore {
		return slices.Equal(tail, []string{"--no-owner", "--no-acl", "--clean", "--if-exists"})
	}
	if len(tail) != 7 || !slices.Equal(tail[:5], []string{
		"--single-transaction", "--no-psqlrc", "--no-password", "--set=ON_ERROR_STOP=1", "--command",
	}) || tail[6] != "--file=-" {
		return false
	}
	key, ok := strings.CutPrefix(tail[5], "\\restrict ")
	return ok && len(key) == 64 && strings.Trim(key, "0123456789abcdef") == ""
}

// Native helpers run only bundled Node and a caller-owned, static script.
// The optional device key module must be from the same resource directory.
func (g *Guard) CheckNode(ctx context.Context, cmd *exec.Cmd, script string, deviceKey bool) error {
	if g == nil {
		return nil
	}
	if cmd != nil && filepath.IsAbs(cmd.Path) && filepath.Clean(cmd.Path) == cmd.Path &&
		strings.HasSuffix(cmd.Path, string(filepath.Separator)+filepath.Join("cua_node", "bin", "node")) &&
		len(cmd.Args) >= 3 && cmd.Args[0] == cmd.Path && cmd.Args[1] == "-e" && cmd.Args[2] == script && script != "" {
		if !deviceKey && len(cmd.Args) == 3 {
			return nil
		}
		root := filepath.Dir(filepath.Dir(filepath.Dir(cmd.Path)))
		if deviceKey && len(cmd.Args) == 4 && cmd.Args[3] == filepath.Join(root, "native", "remote-control-device-key.node") {
			return nil
		}
	}
	return g.match(ctx, processCommand, "native_node")
}
