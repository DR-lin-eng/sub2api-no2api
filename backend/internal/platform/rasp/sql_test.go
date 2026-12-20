package rasp

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPostgresStatementBoundaries(t *testing.T) {
	for _, query := range []string{
		"", ";; -- comment", "SELECT $1::text, $2, $11, now()",
		"SELECT 1; /* after */ ; -- trailer\r\n",
		"SELECT 'a''; pg_sleep(0)' AS \"a;\"\"b\"",
		"SELECT E'escaped\\'; pg_sleep(0)', 'safe'",
		"SELECT $$text;pg_sleep(0)$$, $tag$not SQL; $x$ $tag$",
		"SELECT $标签$ pg_sleep(0); $标签$, foo$bar FROM t",
		"SELECT 1 /* outer /* ; */ pg_sleep(0) */",
		"SELECT pg_sleep AS name, not_pg_sleep(0), pg_sleeping(0)",
		"INSERT INTO log(body) VALUES ($1) ON CONFLICT DO UPDATE SET body = $1",
		"UPDATE t SET updated_at=now() WHERE k=ANY($1::bigint[])",
		"CREATE TEMP TABLE migration_rows(v jsonb) ON COMMIT DROP",
		"SET LOCAL lock_timeout = '10s'",
		"SET SESSION TIME ZONE 'UTC'",
		"DROP TABLE IF EXISTS \"usage_logs_2026_01\"",
		"SELECT 1 WHERE id IN (" + strings.Repeat("$1,", 10000) + "$2)",
	} {
		require.Equal(t, noMatch, sqlRule(query), "unexpected match in %q", query)
	}

	for query, want := range map[string]rule{
		"SELECT 1; SELECT 2":                                    sqlMultiple,
		"SELECT 'text;'; /* ; */ SELECT 2":                      sqlMultiple,
		"SELECT $1; -- comment\rSELECT 2":                       sqlMultiple,
		"SELECT $x$;$x$; SELECT 2":                              sqlMultiple,
		"SELECT \";\"; SELECT 2":                                sqlMultiple,
		"SELECT a$b$ FROM t; SELECT 2":                          sqlMultiple,
		"SELECT 1 /* outer /* ; */ */; SELECT 2":                sqlMultiple,
		"SELECT 1 " + strings.Repeat(" ", 65536) + "; SELECT 2": sqlMultiple,
		"SELECT pg_catalog.\"pg_sleep\" /* gap */ (0)":          sqlFunction,
		"WITH c AS (SELECT Pg_SlEeP(0)) SELECT 1":               sqlFunction,
		"SELECT pg_read_file($1)":                               sqlFunction,
		"SELECT pg_read_binary_file($1)":                        sqlFunction,
		"SELECT lo_export($1, $2)":                              sqlFunction,
		"SELECT dblink_connect($1)":                             sqlFunction,
		"/* admin */ ALTER SYSTEM RESET ALL":                    sqlPrivileged,
		"; CREATE OR REPLACE FUNCTION f()":                      sqlPrivileged,
		"COPY t FROM STDIN":                                     sqlPrivileged,
		"DO $$ BEGIN END $$":                                    sqlPrivileged,
		"SET ROLE fixture":                                      sqlPrivileged,
		"SET SESSION AUTHORIZATION fixture":                     sqlPrivileged,
	} {
		require.Equal(t, want, sqlRule(query), "%q", query)
	}
}

func FuzzSQLTokens(f *testing.F) {
	for _, seed := range []string{"", "/* nested /* */ */", "SELECT \"text\"", "E'\\", "$a$hello$a$", "');"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		_ = sqlRule(input)
	})
}

func BenchmarkRASPPostgres(b *testing.B) {
	queries := map[string]string{
		"lookup": "SELECT id, status, created_at FROM users WHERE id=$1 AND deleted_at IS NULL LIMIT $2",
		"write":  "INSERT INTO usage_logs (request_id, user_id, input_tokens, cost, created_at) VALUES ($1, $2, $3, $4, NOW()) ON CONFLICT DO NOTHING RETURNING id",
		"batch":  "INSERT INTO usage_logs (id, cost) VALUES " + strings.Repeat("($1,$2),", 256) + "($1,$2)",
	}
	for _, mode := range []Mode{Off, Audit, Block} {
		g := New(mode, false)
		for name, query := range queries {
			b.Run(string(mode)+"/"+name, func(b *testing.B) {
				ctx := b.Context()
				b.ReportAllocs()
				for b.Loop() {
					if err := g.CheckSQL(ctx, query); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
