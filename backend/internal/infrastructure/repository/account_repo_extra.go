package repository

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"strings"

	dbent "github.com/DR-lin-eng/sub2api-no2api/ent"
	appaccounts "github.com/DR-lin-eng/sub2api-no2api/internal/application/accounts"
	appadmin "github.com/DR-lin-eng/sub2api-no2api/internal/application/admin"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pgsql"
)

func (r *accountRepository) UpdateExtra(ctx context.Context, id int64, updates map[string]any) error {
	updates = maps.Clone(updates)
	delete(updates, "openai_lenovo_attribution")
	if len(updates) == 0 {
		return nil
	}

	// 使用 JSONB 合并操作实现原子更新，避免读-改-写的并发丢失更新问题
	payload, err := json.Marshal(updates)
	if err != nil {
		return err
	}

	clearProbeSnapshot := upstreamBillingProbeExplicitlyDisabled(updates) || upstreamBillingProbeSnapshotClearRequested(updates)
	durableSchedulerChange := shouldEnqueueSchedulerOutboxForExtraUpdates(updates) || clearProbeSnapshot
	baseCtx := ctx
	contextTx := dbent.TxFromContext(ctx)
	client := clientFromContext(ctx, r.client)
	var tx *dbent.Tx
	if durableSchedulerChange && contextTx == nil {
		var txErr error
		tx, txErr = r.client.Tx(ctx)
		if txErr != nil && !errors.Is(txErr, dbent.ErrTxStarted) {
			return txErr
		}
		if tx != nil {
			defer func() { _ = tx.Rollback() }()
			ctx = dbent.NewTxContext(ctx, tx)
			client = tx.Client()
		}
	}
	extraExpression := "COALESCE(extra, '{}'::jsonb) || $1::jsonb"
	extraExpression = applyVideoOverrideClear(extraExpression, updates)
	if clearProbeSnapshot {
		extraExpression = "(" + extraExpression + ") - 'upstream_billing_probe'"
	}
	result, err := client.ExecContext(
		ctx,
		"UPDATE accounts SET extra = "+extraExpression+", updated_at = NOW() WHERE id = $2 AND deleted_at IS NULL",
		string(payload), id,
	)

	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return domain.ErrAccountNotFound
	}
	if durableSchedulerChange {
		if err := enqueueSchedulerOutbox(ctx, client, domain.SchedulerOutboxEventAccountChanged, &id, nil, nil); err != nil {
			return err
		}
		if tx != nil {
			if err := tx.Commit(); err != nil {
				return err
			}
		}
		if contextTx == nil {
			r.syncSchedulerAccountSnapshot(baseCtx, id)
		}
	} else {
		// 观测型 extra 字段不需要触发 bucket 重建，但仍同步单账号快照，
		// 让 sticky session / GetAccount 命中缓存时也能读到最新数据，
		// 同时避免缓存局部 patch 覆盖掉并发写入的其它账号字段。
		if dbent.TxFromContext(ctx) == nil {
			r.syncSchedulerAccountSnapshot(ctx, id)
		}
	}
	return nil
}

// UpdateUpstreamBillingProbeSnapshot stores a probe result only while the
// network identity used by that probe is still current.
func (r *accountRepository) UpdateUpstreamBillingProbeSnapshot(
	ctx context.Context,
	account *domain.Account,
	snapshot *gatewayprotocol.UpstreamBillingProbeSnapshot,
	rateMultiplier *float64,
) error {
	if account == nil || snapshot == nil {
		return domain.ErrAccountNilInput
	}
	if snapshot.Status != gatewayprotocol.UpstreamBillingProbeStatusOK {
		rateMultiplier = nil
	}
	if dbent.TxFromContext(ctx) == nil {
		tx, err := r.client.Tx(ctx)
		if errors.Is(err, dbent.ErrTxStarted) {
			return r.updateUpstreamBillingProbeSnapshotInTx(ctx, account, snapshot, rateMultiplier)
		}
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()

		if err := r.updateUpstreamBillingProbeSnapshotInTx(dbent.NewTxContext(ctx, tx), account, snapshot, rateMultiplier); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		// The durable outbox event is committed with the snapshot. This direct
		// cache write only reduces visibility latency on the current instance.
		r.syncSchedulerAccountSnapshot(ctx, account.ID)
		return nil
	}
	return r.updateUpstreamBillingProbeSnapshotInTx(ctx, account, snapshot, rateMultiplier)
}

func (r *accountRepository) updateUpstreamBillingProbeSnapshotInTx(
	ctx context.Context,
	account *domain.Account,
	snapshot *gatewayprotocol.UpstreamBillingProbeSnapshot,
	rateMultiplier *float64,
) error {
	payload, err := json.Marshal(map[string]any{appsettings.UpstreamBillingProbeExtraKey: snapshot})
	if err != nil {
		return err
	}
	credentials, err := json.Marshal(account.Credentials)
	if err != nil {
		return err
	}
	var expectedSnapshot any
	if account.Extra != nil {
		expectedSnapshot = account.Extra[appsettings.UpstreamBillingProbeExtraKey]
	}
	expectedSnapshotJSON, err := json.Marshal(expectedSnapshot)
	if err != nil {
		return err
	}
	var expectedEnabled any
	if account.Extra != nil {
		expectedEnabled = account.Extra[appsettings.UpstreamBillingProbeEnabledExtraKey]
	}
	expectedEnabledJSON, err := json.Marshal(expectedEnabled)
	if err != nil {
		return err
	}
	var expectedRateSyncEnabled any
	if account.Extra != nil {
		expectedRateSyncEnabled = account.Extra[appsettings.UpstreamBillingRateSyncEnabledExtraKey]
	}
	expectedRateSyncEnabledJSON, err := json.Marshal(expectedRateSyncEnabled)
	if err != nil {
		return err
	}
	var groupName, groupNotes string
	if snapshot.Status == gatewayprotocol.UpstreamBillingProbeStatusOK && snapshot.GroupSync != nil {
		groupName, groupNotes = snapshot.GroupSync.Name, snapshot.GroupSync.Description
	}
	client := clientFromContext(ctx, r.client)
	proxyMatches, err := lockAndMatchProbeProxyIdentity(ctx, client, account)
	if err != nil {
		return err
	}
	if !proxyMatches {
		return appaccounts.ErrUpstreamBillingProbeIdentityChanged
	}
	var proxyID any
	if account.ProxyID != nil {
		proxyID = *account.ProxyID
	}
	result, err := client.ExecContext(ctx, `
		UPDATE accounts
		SET
			extra = COALESCE(extra, '{}'::jsonb) || $1::jsonb,
			rate_multiplier = CASE
				WHEN $10::numeric IS NOT NULL
					AND extra @> '{"upstream_billing_probe_enabled": true}'::jsonb
					AND extra @> '{"upstream_billing_rate_sync_enabled": true}'::jsonb
				THEN $10::numeric
				ELSE rate_multiplier
			END,
			name = CASE
				WHEN $11::text <> ''
					AND extra @> '{"upstream_billing_probe_enabled": true}'::jsonb
					AND extra @> '{"upstream_billing_group_sync_enabled": true}'::jsonb
				THEN $11::text
				ELSE name
			END,
			notes = CASE
				WHEN $12::text <> ''
					AND extra @> '{"upstream_billing_probe_enabled": true}'::jsonb
					AND extra @> '{"upstream_billing_group_sync_enabled": true}'::jsonb
				THEN $12::text
				ELSE notes
			END,
			updated_at = NOW()
		WHERE id = $2
			AND platform = $3
			AND type = $4
			AND credentials = $5::jsonb
			AND proxy_id IS NOT DISTINCT FROM $6
			AND COALESCE(extra -> 'upstream_billing_probe', 'null'::jsonb) = $7::jsonb
			AND COALESCE(extra -> 'upstream_billing_probe_enabled', 'null'::jsonb) = $8::jsonb
			AND COALESCE(extra -> 'upstream_billing_rate_sync_enabled', 'null'::jsonb) = $9::jsonb
			AND deleted_at IS NULL
	`, string(payload), account.ID, account.Platform, account.Type, string(credentials), proxyID, string(expectedSnapshotJSON), string(expectedEnabledJSON), string(expectedRateSyncEnabledJSON), rateMultiplier, groupName, groupNotes)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return appaccounts.ErrUpstreamBillingProbeIdentityChanged
	}
	return enqueueSchedulerOutbox(ctx, client, domain.SchedulerOutboxEventAccountChanged, &account.ID, nil, nil)
}

func lockAndMatchProbeProxyIdentity(ctx context.Context, client *dbent.Client, account *domain.Account) (bool, error) {
	if account.ProxyID == nil {
		return true, nil
	}
	rows, err := client.QueryContext(ctx, `
		SELECT protocol, host, port, COALESCE(username, ''), COALESCE(password, ''), status
		FROM proxies
		WHERE id = $1 AND deleted_at IS NULL
		FOR SHARE
	`, *account.ProxyID)
	if err != nil {
		return false, err
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return false, err
		}
		return account.Proxy == nil, nil
	}
	if account.Proxy == nil || account.Proxy.ID != *account.ProxyID {
		return false, nil
	}
	var current proxyProbeIdentity
	if err := rows.Scan(&current.protocol, &current.host, &current.port, &current.username, &current.password, &current.status); err != nil {
		return false, err
	}
	return current == proxyProbeIdentityFromService(account.Proxy), rows.Err()
}

func shouldEnqueueSchedulerOutboxForExtraUpdates(updates map[string]any) bool {
	if len(updates) == 0 {
		return false
	}
	for key := range updates {
		if isSchedulerNeutralExtraKey(key) {
			continue
		}
		return true
	}
	return false
}

func isSchedulerNeutralExtraKey(key string) bool {
	key = strings.TrimSpace(key)
	if key == "" {
		return false
	}
	if _, ok := schedulerNeutralExtraKeys[key]; ok {
		return true
	}
	for _, prefix := range schedulerNeutralExtraKeyPrefixes {
		if strings.HasPrefix(key, prefix) {
			return true
		}
	}
	return false
}

func upstreamBillingProbeExplicitlyDisabled(extra map[string]any) bool {
	enabled, ok := extra[appsettings.UpstreamBillingProbeEnabledExtraKey].(bool)
	return ok && !enabled
}

func upstreamBillingProbeSnapshotClearRequested(extra map[string]any) bool {
	value, ok := extra[appsettings.UpstreamBillingProbeExtraKey]
	return ok && value == nil
}

func ollamaCloudUsageSnapshotClearRequested(extra map[string]any) bool {
	value, ok := extra[appsettings.OllamaCloudUsageSnapshotExtraKey]
	return ok && value == nil
}

func accountBulkUpdateRequiresImmediateSchedulerSync(updates domain.AccountBulkUpdate) bool {
	if updates.Concurrency != nil || updates.Priority != nil || updates.LoadFactor != nil || updates.ExcelBPSEnabled != nil {
		return true
	}
	for _, key := range []string{
		appscheduler.CPAModeCredentialKey,
		appscheduler.CPAManagementURLCredentialKey,
		appscheduler.CPAManagementKeyCredentialKey,
		appscheduler.CPAConcurrencyPerCredentialCredentialKey,
		appscheduler.CPAExcludeAbnormalCredentialsCredentialKey,
	} {
		if _, ok := updates.Credentials[key]; ok {
			return true
		}
		for _, deletedKey := range updates.CredentialKeysToDelete {
			if deletedKey == key {
				return true
			}
		}
	}
	return false
}

func (r *accountRepository) BulkUpdate(ctx context.Context, ids []int64, updates domain.AccountBulkUpdate) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}

	// Generic extra patches must not bypass the typed eligibility check.
	updates.Extra = maps.Clone(updates.Extra)
	delete(updates.Extra, "openai_lenovo_attribution")
	delete(updates.Extra, domain.ExcelBPSEnabledExtraKey)
	delete(updates.Extra, "openai_excel_bps")
	if updates.ExcelBPSEnabled != nil {
		// Merge an explicit JSON boolean so a legacy true cannot override false.
		if updates.Extra == nil {
			updates.Extra = make(map[string]any)
		}
		updates.Extra[domain.ExcelBPSEnabledExtraKey] = *updates.ExcelBPSEnabled
	}
	setClauses := make([]string, 0, 8)
	args := make([]any, 0, 8)

	idx := 1
	ollamaProxyIdentityChanged := ""
	if updates.Name != nil {
		setClauses = append(setClauses, "name = $"+itoa(idx))
		args = append(args, *updates.Name)
		idx++
	}
	if updates.ProxyID != nil {
		// 0 表示清除代理（前端发送 0 而不是 null 来表达清除意图）
		if *updates.ProxyID == 0 {
			setClauses = append(setClauses, "proxy_id = NULL")
			ollamaProxyIdentityChanged = "proxy_id IS NOT NULL"
		} else {
			proxyPlaceholder := "$" + itoa(idx)
			setClauses = append(setClauses, "proxy_id = "+proxyPlaceholder)
			ollamaProxyIdentityChanged = "proxy_id IS DISTINCT FROM " + proxyPlaceholder
			args = append(args, *updates.ProxyID)
			idx++
		}
	}
	if updates.Concurrency != nil {
		setClauses = append(setClauses, "concurrency = $"+itoa(idx))
		args = append(args, *updates.Concurrency)
		idx++
	}
	if updates.Priority != nil {
		setClauses = append(setClauses, "priority = $"+itoa(idx))
		args = append(args, *updates.Priority)
		idx++
	}
	if updates.RateMultiplier != nil {
		setClauses = append(setClauses, "rate_multiplier = $"+itoa(idx))
		args = append(args, *updates.RateMultiplier)
		idx++
	}
	if updates.LoadFactor != nil {
		if *updates.LoadFactor <= 0 {
			setClauses = append(setClauses, "load_factor = NULL")
		} else {
			setClauses = append(setClauses, "load_factor = $"+itoa(idx))
			args = append(args, *updates.LoadFactor)
			idx++
		}
	}
	if updates.Status != nil {
		setClauses = append(setClauses, "status = $"+itoa(idx))
		args = append(args, *updates.Status)
		idx++
	}
	if updates.Schedulable != nil {
		setClauses = append(setClauses, "schedulable = $"+itoa(idx))
		args = append(args, *updates.Schedulable)
		idx++
	}
	clearSchedulingDisabledReason := updates.Schedulable != nil && *updates.Schedulable
	clearAutoEnableMetadata := updates.Schedulable != nil
	if updates.ProbeEnabled != nil {
		if updates.Extra == nil {
			updates.Extra = make(map[string]any)
		}
		updates.Extra[appsettings.UpstreamBillingProbeEnabledExtraKey] = *updates.ProbeEnabled
		if !*updates.ProbeEnabled {
			updates.Extra[appsettings.UpstreamBillingRateSyncEnabledExtraKey] = false
			updates.Extra[appaccounts.UpstreamBillingGroupSyncEnabledExtraKey] = false
		}
	}
	// JSONB 需要合并而非覆盖，使用 raw SQL 保持旧行为。
	credentialPlaceholder := ""
	credentialExpression := "COALESCE(credentials, '{}'::jsonb)"
	if len(updates.Credentials) > 0 {
		payload, err := json.Marshal(updates.Credentials)
		if err != nil {
			return 0, err
		}
		credentialPlaceholder = "$" + itoa(idx)
		credentialExpression += " || " + credentialPlaceholder + "::jsonb"
		args = append(args, payload)
		idx++
	}
	for _, key := range updates.CredentialKeysToDelete {
		credentialExpression = "(" + credentialExpression + ") - $" + itoa(idx)
		args = append(args, key)
		idx++
	}
	if base, ok := updates.Credentials["base_url"].(string); ok && strings.TrimSpace(base) != "" {
		credentialExpression = "CASE WHEN platform = 'ollama_cloud' AND jsonb_typeof(credentials -> 'api_base_urls') = 'object' THEN jsonb_set((" + credentialExpression + "), '{api_base_urls}', (SELECT COALESCE(jsonb_object_agg(protocol, " + credentialPlaceholder + "::jsonb -> 'base_url'), '{}'::jsonb) FROM jsonb_object_keys(credentials -> 'api_base_urls') AS protocol)) ELSE (" + credentialExpression + ") END"
	}
	if len(updates.Credentials) > 0 || len(updates.CredentialKeysToDelete) > 0 {
		setClauses = append(setClauses, "credentials = "+credentialExpression)
	}

	ollamaGroupIdentityChanges := make([]string, 0, 2)
	if _, ok := updates.Credentials["api_key"]; ok {
		ollamaGroupIdentityChanges = append(ollamaGroupIdentityChanges, "credentials -> 'api_key' IS DISTINCT FROM "+credentialPlaceholder+"::jsonb -> 'api_key'")
	}
	if _, ok := updates.Credentials["base_url"]; ok {
		ollamaGroupIdentityChanges = append(ollamaGroupIdentityChanges,
			"COALESCE(NOT ("+ollamaCloudBaseURLMatchesSQL("credentials ->> 'base_url'")+
				" AND "+ollamaCloudBaseURLMatchesSQL(credentialPlaceholder+"::jsonb ->> 'base_url'")+"), true)")
	}

	_, changesBaseURL := updates.Credentials["base_url"]
	_, explicitServiceTierSetting := updates.Extra[domain.OpenAIIgnoreDefaultServiceTierDowngradeExtraKey]
	resetServiceTierSetting := changesBaseURL && !explicitServiceTierSetting
	if len(updates.Extra) > 0 || len(ollamaGroupIdentityChanges) > 0 || ollamaProxyIdentityChanged != "" || clearAutoEnableMetadata || resetServiceTierSetting {
		extraExpression := "COALESCE(extra, '{}'::jsonb)"
		if len(updates.Extra) > 0 {
			payload, err := json.Marshal(updates.Extra)
			if err != nil {
				return 0, err
			}
			extraExpression += " || $" + itoa(idx) + "::jsonb"
			args = append(args, payload)
			idx++
			if upstreamBillingProbeExplicitlyDisabled(updates.Extra) || upstreamBillingProbeSnapshotClearRequested(updates.Extra) {
				extraExpression = "(" + extraExpression + ") - 'upstream_billing_probe'"
			}
			extraExpression = applyVideoOverrideClear(extraExpression, updates.Extra)
			if ollamaCloudUsageSnapshotClearRequested(updates.Extra) {
				extraExpression = "(" + extraExpression + ") - 'ollama_cloud_usage_snapshot'"
			}
		}
		if clearSchedulingDisabledReason {
			extraExpression = "(" + extraExpression + ") - '" + domain.AccountSchedulingDisabledReasonExtraKey + "'"
		}
		if clearAutoEnableMetadata {
			extraExpression = "(" + extraExpression + ")" +
				" - '" + gatewayprotocol.AccountAutoEnableSourceExtraKey + "'" +
				" - '" + gatewayprotocol.AccountAutoEnableAtExtraKey + "'"
		}
		eligibleAccount := "platform IN (" + ollamaCloudUsagePlatformsSQL + ") AND type = 'apikey'"
		groupIdentityChanged := ""
		if len(ollamaGroupIdentityChanges) > 0 {
			groupIdentityChanged = "(" + eligibleAccount + " AND (" + joinClauses(ollamaGroupIdentityChanges, " OR ") + "))"
		}
		snapshotIdentityChanged := groupIdentityChanged
		if ollamaProxyIdentityChanged != "" {
			proxyChanged := "(" + eligibleAccount + " AND " + ollamaProxyIdentityChanged + ")"
			if snapshotIdentityChanged == "" {
				snapshotIdentityChanged = proxyChanged
			} else {
				snapshotIdentityChanged = "(" + snapshotIdentityChanged + " OR " + proxyChanged + ")"
			}
		}
		if groupIdentityChanged != "" {
			extraExpression = "CASE" +
				" WHEN " + groupIdentityChanged + " THEN (" + extraExpression + ") - 'ollama_cloud_usage_session' - 'ollama_cloud_usage_auto_refresh' - 'ollama_cloud_usage_snapshot'" +
				" WHEN " + snapshotIdentityChanged + " THEN (" + extraExpression + ") - 'ollama_cloud_usage_snapshot'" +
				" ELSE " + extraExpression + " END"
		} else if snapshotIdentityChanged != "" {
			extraExpression = "CASE WHEN " + snapshotIdentityChanged + " THEN (" + extraExpression + ") - 'ollama_cloud_usage_snapshot' ELSE " + extraExpression + " END"
		}
		if resetServiceTierSetting {
			baseURLChanged := "(credentials ->> 'base_url') IS DISTINCT FROM (" + credentialPlaceholder + "::jsonb ->> 'base_url')"
			extraExpression = "(" + extraExpression + ") - (CASE WHEN platform = 'openai' AND " + baseURLChanged + " THEN ARRAY['" + domain.OpenAIIgnoreDefaultServiceTierDowngradeExtraKey + "'] ELSE ARRAY[]::text[] END)"
		}
		setClauses = append(setClauses, "extra = "+extraExpression)
	}

	if len(setClauses) == 0 {
		return 0, nil
	}

	setClauses = append(setClauses, "updated_at = NOW()")

	whereClause := " WHERE id = ANY($" + itoa(idx) + ") AND deleted_at IS NULL"
	args = append(args, pgsql.Array(ids))
	idx++
	if updates.ExcelBPSEnabled != nil {
		// Recheck eligibility at write time if the account changed since prefetch.
		whereClause += " AND platform = 'openai' AND type = 'oauth' AND parent_account_id IS NULL" +
			" AND LOWER(BTRIM(COALESCE(credentials->>'auth_mode', ''))) NOT IN ('agentidentity', 'personalaccesstoken', 'personal_access_token', 'siwc')" +
			" AND LOWER(BTRIM(COALESCE(credentials->>'openai_auth_mode', ''))) NOT IN ('personalaccesstoken', 'personal_access_token')"
	}
	if updates.ProbeEnabled != nil {
		whereClause += " AND platform = ANY($" + itoa(idx) + ") AND type = $" + itoa(idx+1)
		args = append(args, pgsql.Array([]string{domain.PlatformOpenAI, domain.PlatformAnthropic, domain.PlatformGemini, domain.PlatformAntigravity, domain.PlatformGrok}), domain.AccountTypeAPIKey)
	}
	query := "UPDATE accounts SET " + joinClauses(setClauses, ", ") + whereClause

	baseCtx := ctx
	contextTx := dbent.TxFromContext(ctx)
	exec := r.sql
	var tx *dbent.Tx
	if contextTx != nil {
		exec = contextTx.Client()
	} else if r.client != nil {
		var txErr error
		tx, txErr = r.client.Tx(ctx)
		if txErr != nil && !errors.Is(txErr, dbent.ErrTxStarted) {
			return 0, txErr
		}
		if tx != nil {
			defer func() { _ = tx.Rollback() }()
			ctx = dbent.NewTxContext(ctx, tx)
			exec = tx.Client()
		}
	}

	result, err := exec.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if updates.ExcelBPSEnabled != nil {
		seenIDs := make(map[int64]struct{}, len(ids))
		for _, id := range ids {
			seenIDs[id] = struct{}{}
		}
		if rows != int64(len(seenIDs)) {
			// Return before committing the local transaction: no partial BPS batch.
			return 0, appadmin.ErrExcelBPSBulkTargetChanged
		}
	}
	if updates.ProbeEnabled != nil {
		expectedRows := int64(0)
		seenIDs := make(map[int64]struct{}, len(ids))
		for _, id := range ids {
			if _, seen := seenIDs[id]; seen {
				continue
			}
			seenIDs[id] = struct{}{}
			expectedRows++
		}
		if rows != expectedRows {
			return 0, appaccounts.ErrUpstreamBillingProbeAccountInvalid
		}
	}
	if rows > 0 {
		payload := map[string]any{"account_ids": ids}
		if err := enqueueSchedulerOutbox(ctx, exec, domain.SchedulerOutboxEventAccountBulkChanged, nil, nil, payload); err != nil {
			return 0, err
		}
	}
	if tx != nil {
		if err := tx.Commit(); err != nil {
			return 0, err
		}
	}
	if rows > 0 && contextTx == nil {
		shouldSync := accountBulkUpdateRequiresImmediateSchedulerSync(updates)
		if updates.Status != nil && (*updates.Status == domain.StatusError || *updates.Status == domain.StatusDisabled) {
			shouldSync = true
		}
		if updates.Schedulable != nil && !*updates.Schedulable {
			shouldSync = true
		}
		if shouldSync {
			r.syncSchedulerAccountSnapshots(baseCtx, ids)
		}
	}
	return rows, nil
}

// Clearing the canonical value must not resurrect an old nested override.
// JSONB path deletion leaves unrelated OpenAI settings untouched.
func applyVideoOverrideClear(expr string, changes map[string]any) string {
	v, ok := changes[domain.CodexVideoReadBridgeExtraKey]
	legacy, hasLegacy := changes[domain.CodexVideoReadBridgeLegacyExtraKey]
	clearCanonical := ok && v == nil
	if !clearCanonical && (!hasLegacy || legacy != nil) {
		return expr
	}
	expr = "(" + expr + ")"
	if clearCanonical {
		expr += " - 'codex_video_read_bridge'"
	}
	return expr + " - 'codex_video_read_bridge_enabled' #- '{openai,codex_video_read_bridge}' #- '{openai,codex_video_read_bridge_enabled}'"
}
