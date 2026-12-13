package repository

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	dbent "github.com/DR-lin-eng/sub2api-no2api/ent"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pgsql"
)

const (
	ollamaCloudBaseURLRegexSQL       = `^[hH][tT][tT][pP][sS]://([wW][wW][wW]\.)?[oO][lL][lL][aA][mM][aA]\.[cC][oO][mM](:443)?(/v1)?$`
	ollamaCloudBaseURLMatchSQLPrefix = "btrim("
	ollamaCloudBaseURLMatchSQLSuffix = ") ~ '" + ollamaCloudBaseURLRegexSQL + "'"
	// ollamaCloudUsagePlatformsSQL mirrors service.isOllamaCloudUsagePlatform and
	// the partial index predicates in migration 360. Every Ollama Cloud platform
	// allowlist in SQL must reference this constant.
	ollamaCloudUsagePlatformsSQL = "'ollama_cloud', 'openai', 'anthropic', 'kimi', 'zhipu', 'deepseek', 'minimax'"
	ollamaCloudUsageEligibleSQL  = `
	platform IN (` + ollamaCloudUsagePlatformsSQL + `)
		AND type = 'apikey'
		AND ` + ollamaCloudBaseURLMatchSQLPrefix + `credentials ->> 'base_url'` + ollamaCloudBaseURLMatchSQLSuffix + `
		AND jsonb_typeof(credentials -> 'api_key') = 'string'
		AND credentials ->> 'api_key' <> ''
`
)

func ollamaCloudBaseURLMatchesSQL(expression string) string {
	return ollamaCloudBaseURLMatchSQLPrefix + expression + ollamaCloudBaseURLMatchSQLSuffix
}

// ListOllamaCloudUsageGroupAccounts resolves every sibling for all supplied
// identities with one ID query and one batch hydration. API keys are query
// parameters only; no derived shared key is persisted.
func (r *accountRepository) ListOllamaCloudUsageGroupAccounts(ctx context.Context, accounts []*domain.Account) ([]domain.Account, error) {
	if r == nil || r.sql == nil {
		return nil, appsettings.ErrOllamaCloudUsageUnavailable
	}
	keys := make([]string, 0, len(accounts))
	seen := make(map[string]struct{}, len(accounts))
	for _, account := range accounts {
		if !gatewayprotocol.IsOllamaCloudUsageAccount(account) || account.Credentials == nil {
			continue
		}
		apiKey, ok := account.Credentials["api_key"].(string)
		if !ok || apiKey == "" {
			continue
		}
		if _, duplicate := seen[apiKey]; duplicate {
			continue
		}
		seen[apiKey] = struct{}{}
		keys = append(keys, apiKey)
	}
	if len(keys) == 0 {
		return []domain.Account{}, nil
	}
	rows, err := r.sql.QueryContext(ctx, `
		WITH requested_keys AS MATERIALIZED (
			SELECT DISTINCT api_key
			FROM unnest($1::text[]) AS requested(api_key)
			WHERE api_key <> ''
		)
		SELECT account.id
		FROM requested_keys
		CROSS JOIN LATERAL (
			SELECT id
			FROM accounts
			WHERE deleted_at IS NULL
				AND `+ollamaCloudUsageEligibleSQL+`
				AND jsonb_typeof(extra -> 'ollama_cloud_usage_session') = 'string'
				AND credentials ->> 'api_key' = requested_keys.api_key
			OFFSET 0
		) AS account
		ORDER BY account.id
	`, pgsql.Array(keys))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	ids := make([]int64, 0, len(keys))
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	hydrated, err := r.GetByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	result := make([]domain.Account, 0, len(hydrated))
	for _, account := range hydrated {
		if account != nil {
			result = append(result, *account)
		}
	}
	return result, nil
}

func (r *accountRepository) SaveOllamaCloudUsageSession(ctx context.Context, account *domain.Account, ciphertext string, autoRefresh bool) error {
	return r.updateOllamaCloudUsageGroup(ctx, account, map[string]any{
		appsettings.OllamaCloudUsageSessionExtraKey:     ciphertext,
		appsettings.OllamaCloudUsageAutoRefreshExtraKey: autoRefresh,
	}, false)
}

func (r *accountRepository) DeleteOllamaCloudUsageSession(ctx context.Context, account *domain.Account) error {
	return r.updateOllamaCloudUsageGroup(ctx, account, map[string]any{}, false)
}

func (r *accountRepository) SetOllamaCloudUsageAutoRefresh(ctx context.Context, account *domain.Account, enabled bool) error {
	if !ollamaCloudUsageAccountHasSession(account) {
		return appsettings.ErrOllamaCloudUsageSessionRequired
	}
	payload := ollamaCloudUsageManagedPayload(account)
	payload[appsettings.OllamaCloudUsageAutoRefreshExtraKey] = enabled
	return r.updateOllamaCloudUsageGroup(ctx, account, payload, true)
}

func (r *accountRepository) UpdateOllamaCloudUsageSnapshot(ctx context.Context, account *domain.Account, snapshot *gatewayprotocol.OllamaCloudUsageSnapshot) error {
	if account == nil || snapshot == nil {
		return domain.ErrAccountNilInput
	}
	if !ollamaCloudUsageAccountHasSession(account) {
		return appsettings.ErrOllamaCloudUsageSessionRequired
	}
	payload := ollamaCloudUsageManagedPayload(account)
	payload[appsettings.OllamaCloudUsageSnapshotExtraKey] = snapshot
	return r.updateOllamaCloudUsageGroup(ctx, account, payload, true)
}

// DisableOllamaCloudUsageAutoRefresh is group-scoped and retains the loaded
// identity CAS. It cannot disable a new group after the account changes key.
func (r *accountRepository) DisableOllamaCloudUsageAutoRefresh(ctx context.Context, account *domain.Account) error {
	if !ollamaCloudUsageAccountHasSession(account) {
		return appsettings.ErrOllamaCloudUsageSessionRequired
	}
	payload := ollamaCloudUsageManagedPayload(account)
	payload[appsettings.OllamaCloudUsageAutoRefreshExtraKey] = false
	delete(payload, appsettings.OllamaCloudUsageSnapshotExtraKey)
	return r.updateOllamaCloudUsageGroup(ctx, account, payload, true)
}

func ollamaCloudUsageManagedPayload(account *domain.Account) map[string]any {
	payload := make(map[string]any, 3)
	if account == nil || account.Extra == nil {
		return payload
	}
	for _, key := range []string{
		appsettings.OllamaCloudUsageSessionExtraKey,
		appsettings.OllamaCloudUsageAutoRefreshExtraKey,
		appsettings.OllamaCloudUsageSnapshotExtraKey,
	} {
		if value, ok := account.Extra[key]; ok {
			payload[key] = value
		}
	}
	return payload
}

func ollamaCloudUsageAccountHasSession(account *domain.Account) bool {
	if account == nil || account.Extra == nil {
		return false
	}
	value, ok := account.Extra[appsettings.OllamaCloudUsageSessionExtraKey].(string)
	return ok && value != ""
}

type lockedOllamaCloudUsageMember struct {
	id            int64
	anchorMatches bool
	sessionJSON   string
	autoJSON      string
	snapshotJSON  string
}

func (r *accountRepository) updateOllamaCloudUsageGroup(
	ctx context.Context,
	account *domain.Account,
	payload map[string]any,
	requireExpectedState bool,
) error {
	if account == nil {
		return domain.ErrAccountNilInput
	}
	if r == nil || r.client == nil || !gatewayprotocol.IsOllamaCloudUsageAccount(account) {
		return appsettings.ErrOllamaCloudUsageUnavailable
	}
	apiKey, ok := account.Credentials["api_key"].(string)
	if !ok || apiKey == "" {
		return appsettings.ErrOllamaCloudUsageAccountInvalid
	}
	var syncedIDs []int64
	apply := func(txCtx context.Context, client *dbent.Client) error {
		matchesProxy, err := lockAndMatchProbeProxyIdentity(txCtx, client, account)
		if err != nil {
			return err
		}
		if !matchesProxy {
			return appsettings.ErrOllamaCloudUsageIdentityChanged
		}
		members, err := lockOllamaCloudUsageGroup(txCtx, client, account, apiKey)
		if err != nil {
			return err
		}
		anchorMatches := false
		for _, member := range members {
			anchorMatches = anchorMatches || member.anchorMatches
		}
		if !anchorMatches {
			return appsettings.ErrOllamaCloudUsageIdentityChanged
		}
		if requireExpectedState {
			expectedSession, err := canonicalAccountExtraJSON(account, appsettings.OllamaCloudUsageSessionExtraKey)
			if err != nil {
				return err
			}
			expectedAuto, err := canonicalAccountExtraJSON(account, appsettings.OllamaCloudUsageAutoRefreshExtraKey)
			if err != nil {
				return err
			}
			expectedSnapshot, err := canonicalAccountExtraJSON(account, appsettings.OllamaCloudUsageSnapshotExtraKey)
			if err != nil {
				return err
			}
			stateMatches := false
			for _, member := range members {
				if canonicalJSON(member.sessionJSON) == expectedSession &&
					canonicalJSON(member.autoJSON) == expectedAuto &&
					canonicalJSON(member.snapshotJSON) == expectedSnapshot {
					stateMatches = true
					break
				}
			}
			if !stateMatches {
				return appsettings.ErrOllamaCloudUsageIdentityChanged
			}
		}
		encoded, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		memberIDs := make([]int64, len(members))
		for index := range members {
			memberIDs[index] = members[index].id
		}
		result, err := client.ExecContext(txCtx, `
			UPDATE accounts
			SET extra = (COALESCE(extra, '{}'::jsonb)
					- 'ollama_cloud_usage_session'
					- 'ollama_cloud_usage_auto_refresh'
					- 'ollama_cloud_usage_snapshot') || $1::jsonb,
				updated_at = NOW()
			WHERE deleted_at IS NULL
				AND `+ollamaCloudUsageEligibleSQL+`
				AND credentials ->> 'api_key' = $2
				AND id = ANY($3)
		`, string(encoded), apiKey, pgsql.Array(memberIDs))
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected != int64(len(members)) {
			return appsettings.ErrOllamaCloudUsageIdentityChanged
		}
		if _, err := client.ExecContext(txCtx, `INSERT INTO scheduler_outbox (event_type, account_id) SELECT $1, member_id FROM unnest($2::bigint[]) AS member_id`, domain.SchedulerOutboxEventAccountChanged, pgsql.Array(memberIDs)); err != nil {
			return err
		}
		syncedIDs = memberIDs
		return nil
	}
	if tx := dbent.TxFromContext(ctx); tx != nil {
		if err := apply(ctx, tx.Client()); err != nil {
			return err
		}
		tx.OnCommit(func(next dbent.Committer) dbent.Committer {
			return dbent.CommitFunc(func(ctx context.Context, tx *dbent.Tx) error {
				if err := next.Commit(ctx, tx); err != nil {
					return err
				}
				r.syncSchedulerAccountSnapshots(context.WithoutCancel(ctx), syncedIDs)
				return nil
			})
		})
		return nil
	}
	tx, err := r.client.Tx(ctx)
	if errors.Is(err, dbent.ErrTxStarted) {
		return apply(ctx, r.client)
	}
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	txCtx := dbent.NewTxContext(ctx, tx)
	if err := apply(txCtx, tx.Client()); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	r.syncSchedulerAccountSnapshots(context.WithoutCancel(ctx), syncedIDs)
	return nil
}

func lockOllamaCloudUsageGroup(
	ctx context.Context,
	client *dbent.Client,
	account *domain.Account,
	apiKey string,
) ([]lockedOllamaCloudUsageMember, error) {
	credentials, err := json.Marshal(normalizeJSONMap(account.Credentials))
	if err != nil {
		return nil, err
	}
	var proxyID any
	if account.ProxyID != nil {
		proxyID = *account.ProxyID
	}
	rows, err := client.QueryContext(ctx, `
		SELECT
			id,
			id = $2
				AND platform = $3
				AND type = $4
				AND credentials = $5::jsonb
				AND proxy_id IS NOT DISTINCT FROM $6,
			COALESCE((extra -> 'ollama_cloud_usage_session')::text, 'null'),
			COALESCE((extra -> 'ollama_cloud_usage_auto_refresh')::text, 'null'),
			COALESCE((extra -> 'ollama_cloud_usage_snapshot')::text, 'null')
		FROM accounts
		WHERE deleted_at IS NULL
			AND `+ollamaCloudUsageEligibleSQL+`
			AND credentials ->> 'api_key' = $1
		ORDER BY id
		FOR NO KEY UPDATE
	`, apiKey, account.ID, account.Platform, account.Type, string(credentials), proxyID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	members := make([]lockedOllamaCloudUsageMember, 0, 1)
	for rows.Next() {
		var member lockedOllamaCloudUsageMember
		if err := rows.Scan(&member.id, &member.anchorMatches, &member.sessionJSON, &member.autoJSON, &member.snapshotJSON); err != nil {
			return nil, err
		}
		members = append(members, member)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(members) == 0 {
		return nil, appsettings.ErrOllamaCloudUsageIdentityChanged
	}
	return members, nil
}

func canonicalAccountExtraJSON(account *domain.Account, key string) (string, error) {
	var value any
	if account != nil && account.Extra != nil {
		value = account.Extra[key]
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return canonicalJSON(string(raw)), nil
}

func canonicalJSON(raw string) string {
	var value any
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		return ""
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	return string(encoded)
}

// ollamaCloudUsageParseRFC3339SQL returns an exception-free RFC3339(/Nano)
// parser for a snapshot timestamp expression. PostgreSQL's direct cast handles
// Z, offsets, and nanoseconds efficiently, but it aborts the whole query for an
// impossible date. Validate both the shape and Gregorian day range first so
// malformed stored values still fail open to NULL without the much slower
// per-row jsonpath datetime parser used by the original upstream query.
func ollamaCloudUsageParseRFC3339SQL(expression string) string {
	year := `substring(` + expression + `, 1, 4)::integer`
	month := `substring(` + expression + `, 6, 2)::integer`
	day := `substring(` + expression + `, 9, 2)::integer`
	maxDay := `CASE ` + month + `
		WHEN 2 THEN CASE
			WHEN (` + year + ` % 400 = 0)
				OR (` + year + ` % 4 = 0 AND ` + year + ` % 100 <> 0)
			THEN 29 ELSE 28 END
		WHEN 4 THEN 30
		WHEN 6 THEN 30
		WHEN 9 THEN 30
		WHEN 11 THEN 30
		ELSE 31
	END`
	return `CASE
		WHEN ` + expression + ` IS NULL THEN NULL
		WHEN ` + expression + ` ~ '^[0-9]{4}-(0[1-9]|1[0-2])-([0-2][0-9]|3[0-1])T([0-1][0-9]|2[0-3]):[0-5][0-9]:[0-5][0-9](\.[0-9]+)?(Z|[+-](0[0-9]|1[0-9]|2[0-3]):[0-5][0-9])$'
			AND ` + year + ` BETWEEN 1 AND 9999
			AND ` + day + ` BETWEEN 1 AND (` + maxDay + `)
		THEN ` + expression + `::timestamptz
		ELSE NULL
	END`
}

// ListDueOllamaCloudUsageAccounts returns at most one truly-due activity-driven
// candidate per exact API key. Due timing (debounce, max-wait, failure backoff)
// is evaluated in SQL before LIMIT so non-due active groups cannot starve due ones.
// Account.LastUsedAt is stamped with the group MAX(last_used_at) for a service
// pure-function recheck against races between list and refresh.
//
// Rules mirror service.ollamaCloudUsageAutoRefreshDueAt (keep both in sync):
//   - missing/invalid snapshot or times → fail-open first due
//   - success: activity after fetched_at;
//     due_at = GREATEST(LEAST(last_used+debounce, fetched+maxWait), fetched+minFetchInterval)
//   - failed/unauthorized: activity after last_attempt; activity_due = LEAST(...);
//     final due_at is not earlier than a valid next_refresh_at (invalid/missing fail-open)
func (r *accountRepository) ListDueOllamaCloudUsageAccounts(
	ctx context.Context,
	now time.Time,
	debounce, maxWait time.Duration,
	limit int,
) ([]domain.Account, error) {
	if limit <= 0 {
		return []domain.Account{}, nil
	}
	if r == nil || r.sql == nil {
		return nil, errors.New("account repository SQL executor not configured")
	}
	if debounce <= 0 {
		debounce = time.Minute
	}
	if maxWait <= 0 {
		maxWait = time.Hour
	}
	debounceSeconds := debounce.Seconds()
	maxWaitSeconds := maxWait.Seconds()
	minFetchIntervalSeconds := appsettings.OllamaCloudUsageMinFetchInterval.Seconds()
	rows, err := r.sql.QueryContext(ctx, `
		WITH configured AS (
			SELECT id, status, credentials ->> 'api_key' AS api_key, extra,
				MAX(last_used_at) OVER (
					PARTITION BY credentials ->> 'api_key'
				) AS group_last_used_at
			FROM accounts
			WHERE deleted_at IS NULL
				AND `+ollamaCloudUsageEligibleSQL+`
				AND jsonb_typeof(extra -> 'ollama_cloud_usage_session') = 'string'
		), eligible AS (
			SELECT id, api_key,
				extra -> 'ollama_cloud_usage_snapshot' AS snapshot,
				CASE
					WHEN jsonb_typeof(extra #> '{ollama_cloud_usage_snapshot,next_refresh_unix}') = 'number'
						AND (extra #>> '{ollama_cloud_usage_snapshot,next_refresh_unix}')::numeric =
							trunc((extra #>> '{ollama_cloud_usage_snapshot,next_refresh_unix}')::numeric)
						AND (extra #>> '{ollama_cloud_usage_snapshot,next_refresh_unix}')::numeric
							BETWEEN 0 AND 9223372036854775807
					THEN (extra #>> '{ollama_cloud_usage_snapshot,next_refresh_unix}')::numeric
				END AS next_refresh_unix,
				group_last_used_at
			FROM configured
			WHERE status = 'active'
				AND extra @> '{"ollama_cloud_usage_auto_refresh": true}'::jsonb
		), joined AS (
			SELECT e.id, e.api_key, e.snapshot, e.next_refresh_unix, e.group_last_used_at,
				e.snapshot #>> '{status}' AS status,
				e.snapshot #>> '{fetched_at}' AS fetched_at,
				e.snapshot #>> '{last_attempt_at}' AS last_attempt_at,
				e.snapshot #>> '{next_refresh_at}' AS next_refresh_at
			FROM eligible e
		), parsed AS (
			SELECT id, api_key, snapshot, group_last_used_at, status,
				CASE WHEN status = 'ok'
					THEN `+ollamaCloudUsageParseRFC3339SQL("fetched_at")+`
				END AS parsed_fetched_at,
				CASE WHEN status IN ('failed', 'unauthorized')
					THEN `+ollamaCloudUsageParseRFC3339SQL("last_attempt_at")+`
				END AS parsed_last_attempt_at,
				CASE WHEN status IN ('failed', 'unauthorized') THEN
					CASE
						WHEN next_refresh_unix BETWEEN 0 AND 253402300799
							THEN to_timestamp(next_refresh_unix::double precision)
						ELSE (`+ollamaCloudUsageParseRFC3339SQL("next_refresh_at")+`)::timestamptz
					END
				END AS parsed_next_refresh_at
			FROM joined
			OFFSET 0
		), timed AS (
			SELECT *,
				CASE
					WHEN status = 'ok'
						AND parsed_fetched_at IS NOT NULL
						AND group_last_used_at IS NOT NULL
						AND group_last_used_at > parsed_fetched_at::timestamptz
					THEN GREATEST(
						LEAST(
							group_last_used_at + make_interval(secs => $2::double precision),
							parsed_fetched_at::timestamptz + make_interval(secs => $3::double precision)
						),
						parsed_fetched_at::timestamptz + make_interval(secs => $5::double precision)
					)
					WHEN status IN ('failed', 'unauthorized')
						AND parsed_last_attempt_at IS NOT NULL
						AND group_last_used_at IS NOT NULL
						AND group_last_used_at > parsed_last_attempt_at::timestamptz
					THEN GREATEST(
						LEAST(
							group_last_used_at + make_interval(secs => $2::double precision),
							parsed_last_attempt_at::timestamptz + make_interval(secs => $3::double precision)
						),
						COALESCE(parsed_next_refresh_at, '-infinity'::timestamptz)
					)
					ELSE NULL
				END AS activity_due_at
			FROM parsed
		), candidates AS (
			SELECT *,
				CASE
					WHEN snapshot IS NULL OR snapshot = 'null'::jsonb OR status IS NULL
						OR status NOT IN ('ok', 'failed', 'unauthorized') THEN 0
					WHEN status = 'ok' AND parsed_fetched_at IS NULL THEN 0
					WHEN status IN ('failed', 'unauthorized') AND parsed_last_attempt_at IS NULL THEN 0
					WHEN activity_due_at IS NOT NULL AND $1 >= activity_due_at THEN 1
					ELSE NULL
				END AS due_class,
				activity_due_at AS due_at
			FROM timed
		), due_candidates AS MATERIALIZED (
			SELECT id, api_key, group_last_used_at, due_class, due_at
			FROM candidates
			WHERE due_class IS NOT NULL
		), due_grouped AS (
			SELECT DISTINCT ON (api_key)
				id, api_key, group_last_used_at, due_class, due_at
			FROM due_candidates
			ORDER BY api_key, due_class, due_at NULLS FIRST, id
		)
		SELECT id, group_last_used_at
		FROM due_grouped
		ORDER BY due_class, due_at NULLS FIRST, id
		LIMIT $4
	`, now.UTC(), debounceSeconds, maxWaitSeconds, limit, minFetchIntervalSeconds)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	type dueRow struct {
		id            int64
		groupLastUsed *time.Time
	}
	rowsOut := make([]dueRow, 0, limit)
	ids := make([]int64, 0, limit)
	for rows.Next() {
		var row dueRow
		if err := rows.Scan(&row.id, &row.groupLastUsed); err != nil {
			return nil, err
		}
		rowsOut = append(rowsOut, row)
		ids = append(ids, row.id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	accounts, err := r.GetByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]*domain.Account, len(accounts))
	for _, account := range accounts {
		if account != nil {
			byID[account.ID] = account
		}
	}
	result := make([]domain.Account, 0, len(rowsOut))
	for _, row := range rowsOut {
		account := byID[row.id]
		if account == nil {
			continue
		}
		// Stamp group MAX(last_used_at) for service due evaluation.
		if row.groupLastUsed != nil {
			ts := row.groupLastUsed.UTC()
			account.LastUsedAt = &ts
		} else {
			account.LastUsedAt = nil
		}
		result = append(result, *account)
	}
	return result, nil
}
