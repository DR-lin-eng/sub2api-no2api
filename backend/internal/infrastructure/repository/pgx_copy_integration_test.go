//go:build integration

package repository

import (
	"context"
	"database/sql"
	"math"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pgsql"
	"github.com/stretchr/testify/require"
)

func TestAuditLogBatchInsertUsesCopy(t *testing.T) {
	ctx := context.Background()
	requestID := uniqueSoftDeleteValue(t, "audit-copy")
	t.Cleanup(func() {
		_, _ = integrationDB.ExecContext(ctx, "DELETE FROM audit_logs WHERE request_id = $1", requestID)
	})

	createdAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	inserted, err := NewAuditLogRepository(integrationDB).BatchInsert(ctx, []*service.AuditLog{
		{
			CreatedAt: createdAt, ActorEmail: "a@example.test", ActorRole: "admin", AuthMethod: "jwt",
			Action: "copy.test", Method: "POST", Path: "/x", RequestID: requestID, ClientIP: "127.0.0.1",
			RequestBody: `{"k":"it's \\ \t tab"}`, StatusCode: 201, LatencyMs: 42,
			Extra: map[string]any{"n": float64(1)},
		},
		nil,
		{Action: "copy.test", RequestID: requestID},
	})
	require.NoError(t, err)
	require.EqualValues(t, 2, inserted)

	var (
		actorUserID sql.NullInt64
		body, extra string
		status      int
		latency     int64
		gotAt       time.Time
	)
	require.NoError(t, integrationDB.QueryRowContext(ctx,
		`SELECT actor_user_id, request_body, extra::text, status_code, latency_ms, created_at
		   FROM audit_logs WHERE request_id = $1 AND status_code = 201`, requestID,
	).Scan(&actorUserID, &body, &extra, &status, &latency, &gotAt))
	require.False(t, actorUserID.Valid)
	require.Equal(t, `{"k":"it's \\ \t tab"}`, body)
	require.JSONEq(t, `{"n":1}`, extra)
	require.Equal(t, 201, status)
	require.EqualValues(t, 42, latency)
	require.True(t, createdAt.Equal(gotAt))
}

func TestOpsBatchInsertSystemLogsUsesCopy(t *testing.T) {
	ctx := context.Background()
	requestID := uniqueSoftDeleteValue(t, "ops-copy")
	t.Cleanup(func() {
		_, _ = integrationDB.ExecContext(ctx, "DELETE FROM ops_system_logs WHERE request_id = $1", requestID)
	})

	repo := NewOpsRepository(integrationDB)
	inserted, err := repo.BatchInsertSystemLogs(ctx, []*service.OpsInsertSystemLogInput{
		{Level: "INFO", Message: "first", RequestID: requestID, ExtraJSON: `{"a":[1,2]}`},
		{Level: "warn", Message: " second ", RequestID: requestID, Component: "billing", Platform: "openai"},
		{Level: "", Message: "skipped", RequestID: requestID},
		nil,
	})
	require.NoError(t, err)
	require.EqualValues(t, 2, inserted)

	rows, err := integrationDB.QueryContext(ctx,
		`SELECT level, component, message, user_id, platform, extra::text
		   FROM ops_system_logs WHERE request_id = $1 ORDER BY id`, requestID)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	type row struct {
		level, component, message, extra string
		userID                           sql.NullInt64
		platform                         sql.NullString
	}
	var got []row
	for rows.Next() {
		var r row
		require.NoError(t, rows.Scan(&r.level, &r.component, &r.message, &r.userID, &r.platform, &r.extra))
		got = append(got, r)
	}
	require.NoError(t, rows.Err())
	require.Len(t, got, 2)
	require.Equal(t, "info", got[0].level)
	require.Equal(t, "app", got[0].component)
	require.JSONEq(t, `{"a":[1,2]}`, got[0].extra)
	require.False(t, got[0].userID.Valid)
	require.False(t, got[0].platform.Valid)
	require.Equal(t, "second", got[1].message)
	require.Equal(t, "openai", got[1].platform.String)

	// A failing row aborts the whole COPY; nothing is partially written.
	_, err = repo.BatchInsertSystemLogs(ctx, []*service.OpsInsertSystemLogInput{
		{Level: "info", Message: "ok", RequestID: requestID},
		{Level: "info", Message: "bad", RequestID: requestID, ExtraJSON: "{not json"},
	})
	require.Error(t, err)
	var count int
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM ops_system_logs WHERE request_id = $1", requestID).Scan(&count))
	require.Equal(t, 2, count)
}

func TestPgsqlArrayRoundTrip(t *testing.T) {
	ctx := context.Background()
	var (
		ids   []int64
		names []string
		rates []float64
		none  []int64
		empty []int64
	)
	require.NoError(t, integrationDB.QueryRowContext(ctx,
		`SELECT $1::bigint[], $2::text[], $3::double precision[], $4::bigint[], $5::bigint[]`,
		pgsql.Array([]int64{math.MinInt64, -1, 0, math.MaxInt64}), pgsql.Array([]string{"a b", `q"\`, ""}), pgsql.Array([]float64{1.5}), pgsql.Array([]int64(nil)), pgsql.Array([]int64{}),
	).Scan(pgsql.Array(&ids), pgsql.Array(&names), pgsql.Array(&rates), pgsql.Array(&none), pgsql.Array(&empty)))
	require.Equal(t, []int64{math.MinInt64, -1, 0, math.MaxInt64}, ids)
	require.Equal(t, []string{"a b", `q"\`, ""}, names)
	require.Equal(t, []float64{1.5}, rates)
	require.Nil(t, none)
	require.Equal(t, []int64{}, empty)

	var matched int
	require.NoError(t, integrationDB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM unnest($1::bigint[]) v WHERE v = ANY($2)`,
		pgsql.Array([]int{1, 2, 3}), pgsql.Array([]int64{2, 3, 4}),
	).Scan(&matched))
	require.Equal(t, 2, matched)

	_, err := integrationDB.ExecContext(ctx, "SELECT 1/0")
	require.Equal(t, "22012", pgsql.ErrorCode(err))
}

func TestPgsqlDriverCompatibility(t *testing.T) {
	ctx := context.Background()

	// Scalars bound to text parameters keep their lib/pq text form.
	var i, f, b, named string
	type status int
	require.NoError(t, integrationDB.QueryRowContext(ctx,
		`SELECT $1::text, $2::text, $3::text, $4::varchar`, int64(34), 1.5, true, status(7),
	).Scan(&i, &f, &b, &named))
	require.Equal(t, []string{"34", "1.5", "true", "7"}, []string{i, f, b, named})

	// timestamptz is returned in the session TimeZone location.
	var zone string
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SHOW TimeZone").Scan(&zone))
	loc, err := time.LoadLocation(zone)
	require.NoError(t, err)
	want := time.Date(2026, 7, 4, 10, 0, 0, 0, time.UTC)
	var got time.Time
	require.NoError(t, integrationDB.QueryRowContext(ctx, `SELECT $1::timestamptz`, want).Scan(&got))
	require.True(t, want.Equal(got))
	require.Equal(t, loc, got.Location())

	// Statements are prepared and cached transparently; repeated execution
	// and multi-statement Exec without arguments both keep working.
	for range 3 {
		var n int
		require.NoError(t, integrationDB.QueryRowContext(ctx, `SELECT $1::int + 1`, 41).Scan(&n))
		require.Equal(t, 42, n)
	}
	_, err = integrationDB.ExecContext(ctx, `SELECT 1; SELECT 2;`)
	require.NoError(t, err)
}

func TestPgsqlTimeArrayArgument(t *testing.T) {
	want := []time.Time{
		time.Date(2026, 7, 4, 10, 0, 0, 123456000, time.UTC),
		time.Date(2026, 7, 5, 0, 0, 0, 0, time.FixedZone("", 8*3600)),
	}
	rows, err := integrationDB.QueryContext(context.Background(),
		`SELECT t FROM unnest($1::timestamptz[]) WITH ORDINALITY AS u(t, ord) ORDER BY ord`, pgsql.Array(want))
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var got []time.Time
	for rows.Next() {
		var ts time.Time
		require.NoError(t, rows.Scan(&ts))
		got = append(got, ts)
	}
	require.NoError(t, rows.Err())
	require.Len(t, got, len(want))
	for i := range want {
		require.True(t, want[i].Equal(got[i]), "element %d: want %s got %s", i, want[i], got[i])
	}
}
