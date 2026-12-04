package setup

import (
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestBuildPostgresDSNPasswordlessKeepsDatabase(t *testing.T) {
	t.Setenv("DATABASE_QUERY_EXEC_MODE", "")
	cfg := &DatabaseConfig{Host: "db", Port: 5432, User: "postgres", DBName: "sub2api", SSLMode: "disable"}

	parsed, err := pgx.ParseConfig(buildPostgresDSN(cfg, cfg.DBName))
	if err != nil {
		t.Fatalf("parse DSN: %v", err)
	}
	if parsed.Database != "sub2api" || parsed.Password != "" {
		t.Fatalf("database=%q password=%q, want sub2api and empty password", parsed.Database, parsed.Password)
	}
	if parsed.DefaultQueryExecMode != pgx.QueryExecModeCacheStatement {
		t.Fatalf("default exec mode = %v, want cache_statement", parsed.DefaultQueryExecMode)
	}
}

func TestBuildPostgresDSNHonorsQueryExecModeEnv(t *testing.T) {
	cfg := &DatabaseConfig{Host: "db", Port: 5432, User: "postgres", Password: "secret", DBName: "sub2api", SSLMode: "disable"}

	t.Setenv("DATABASE_QUERY_EXEC_MODE", "cache_describe")
	parsed, err := pgx.ParseConfig(buildPostgresDSN(cfg, cfg.DBName))
	if err != nil {
		t.Fatalf("parse DSN: %v", err)
	}
	if parsed.DefaultQueryExecMode != pgx.QueryExecModeCacheDescribe {
		t.Fatalf("exec mode = %v, want cache_describe", parsed.DefaultQueryExecMode)
	}

	t.Setenv("DATABASE_QUERY_EXEC_MODE", "simple_protocol")
	parsed, err = pgx.ParseConfig(buildPostgresDSN(cfg, cfg.DBName))
	if err != nil {
		t.Fatalf("parse DSN: %v", err)
	}
	if parsed.DefaultQueryExecMode != pgx.QueryExecModeCacheStatement {
		t.Fatalf("unsupported mode must be ignored, got %v", parsed.DefaultQueryExecMode)
	}
}

func TestBuildPostgresDSNPreservesKeywordValues(t *testing.T) {
	t.Setenv("DATABASE_QUERY_EXEC_MODE", "")
	cfg := &DatabaseConfig{
		Host: "db", Port: 5432, User: "site owner", Password: `long password='a\b'`, SSLMode: "disable",
	}
	parsed, err := pgx.ParseConfig(buildPostgresDSN(cfg, "site db"))
	if err != nil {
		t.Fatal(err)
	}
	if parsed.User != cfg.User || parsed.Password != cfg.Password || parsed.Database != "site db" {
		t.Fatal("database credentials did not survive keyword DSN parsing")
	}
}
