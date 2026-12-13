package admin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	appaccounts "github.com/DR-lin-eng/sub2api-no2api/internal/application/accounts"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/response"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/usagestats"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/handler/dto"
	"github.com/gin-gonic/gin"
)

// AccountWithConcurrency extends Account with real-time concurrency info
type AccountWithConcurrency struct {
	*dto.Account
	CurrentConcurrency        int                                 `json:"current_concurrency"`
	SessionIDGrowthPerMinute  int64                               `json:"session_id_growth_per_minute"`
	CPACapacity               *appscheduler.CPACapacityStatus     `json:"cpa_capacity,omitempty"`
	StreamDegraded            bool                                `json:"stream_degraded"`
	StreamDegradationLevel    int                                 `json:"stream_degradation_level,omitempty"`
	StreamDegradationTimeouts int                                 `json:"stream_degradation_timeouts,omitempty"`
	StreamDegradedSince       *time.Time                          `json:"stream_degraded_since,omitempty"`
	StreamNextProbeAt         *time.Time                          `json:"stream_next_probe_at,omitempty"`
	SchedulerScore            *AccountSchedulerScore              `json:"scheduler_score,omitempty"`
	SchedulerScores           []AccountSchedulerGroupScore        `json:"scheduler_scores,omitempty"`
	HourlyUsage               *usagestats.AccountHourlyUsageStats `json:"hourly_usage,omitempty"`
	// 以下字段仅对 Anthropic OAuth/SetupToken 账号有效，且仅在启用相应功能时返回
	CurrentWindowCost *float64 `json:"current_window_cost,omitempty"` // 当前窗口费用
	ActiveSessions    *int     `json:"active_sessions,omitempty"`     // 当前活跃会话数
	CurrentRPM        *int     `json:"current_rpm,omitempty"`         // 当前分钟 RPM 计数
}

const (
	accountListGroupUngroupedQueryValue = "ungrouped"
	accountHourlyUsageQueryTimeout      = 1500 * time.Millisecond
	accountOAuthQuotaFilterQueryKey     = "oauth_quota"
	accountExcelBPSFilterQueryKey       = "excel_bps"
	accountOAuthPlanFilterQueryKey      = "plan_type"
)

// parseAccountOAuthQuotaFilter accepts the canonical query key and one
// descriptive alias for callers that already use *_status naming. Keeping the
// wire value constrained prevents accidental broad scans for unsupported
// values.
func parseAccountExcelBPSFilter(c *gin.Context) (string, error) {
	value := strings.TrimSpace(c.Query(accountExcelBPSFilterQueryKey))
	if value == "" {
		return "", nil
	}
	normalized, err := appaccounts.NormalizeAccountExcelBPSFilter(value)
	if err != nil {
		return "", infraerrors.BadRequest("INVALID_EXCEL_BPS_FILTER", "invalid Excel BPS filter")
	}
	return normalized, nil
}

func parseAccountOAuthQuotaFilter(c *gin.Context) (string, error) {
	values := make([]string, 0, 2)
	for _, key := range []string{accountOAuthQuotaFilterQueryKey, "oauth_quota_status"} {
		if value := strings.TrimSpace(c.Query(key)); value != "" {
			normalized, err := appaccounts.NormalizeAccountOAuthQuotaFilter(value)
			if err != nil {
				return "", infraerrors.BadRequest("INVALID_OAUTH_QUOTA_FILTER", "invalid OAuth quota filter")
			}
			values = append(values, normalized)
		}
	}
	if len(values) == 2 && values[0] != values[1] {
		return "", infraerrors.BadRequest("INVALID_OAUTH_QUOTA_FILTER", "conflicting OAuth quota filters")
	}
	filter := ""
	if len(values) > 0 {
		filter = values[0]
	}
	return filter, nil
}

func parseAccountOAuthPlanFilter(c *gin.Context) (string, error) {
	value := strings.TrimSpace(c.Query(accountOAuthPlanFilterQueryKey))
	if value == "" {
		value = strings.TrimSpace(c.Query("oauth_plan"))
	}
	if value == "" {
		return "", nil
	}
	normalized, err := appaccounts.NormalizeAccountOAuthPlanFilter(value)
	if err != nil {
		return "", infraerrors.BadRequest("INVALID_OAUTH_PLAN_FILTER", "invalid OAuth plan filter")
	}
	return normalized, nil
}

func (h *AccountHandler) accountResponseFromService(account *domain.Account) *dto.Account {
	out := dto.AccountFromService(account)
	if h != nil && h.ollamaCloudUsage != nil && out != nil {
		h.ollamaCloudUsage.EnrichState(out.OllamaCloudUsage)
	}
	return out
}

func (h *AccountHandler) buildAccountResponseWithRuntime(ctx context.Context, account *domain.Account) AccountWithConcurrency {
	item := AccountWithConcurrency{
		Account:            h.accountResponseFromService(account),
		CurrentConcurrency: 0,
	}
	if account == nil {
		return item
	}

	if h.concurrencyService != nil {
		if counts, err := h.concurrencyService.GetAccountConcurrencyBatch(ctx, []int64{account.ID}); err == nil {
			item.CurrentConcurrency = counts[account.ID]
		}
	}
	item.SessionIDGrowthPerMinute = ops.DefaultOpenAISessionIDRateMetrics().Snapshot([]int64{account.ID}, time.Now().UTC()).Counts[account.ID]
	item.CPACapacity = h.getCPACapacityStatus(ctx, account)
	h.enrichOpenAIStreamDegradation(&item, account.ID)

	if account.IsAnthropicOAuthOrSetupToken() {
		if h.accountUsageService != nil && account.GetWindowCostLimit() > 0 {
			startTime := account.GetCurrentWindowStartTime()
			if stats, err := h.accountUsageService.GetAccountWindowStats(ctx, account.ID, startTime); err == nil && stats != nil {
				cost := stats.StandardCost
				item.CurrentWindowCost = &cost
			}
		}

		if h.sessionLimitCache != nil && account.GetMaxSessions() > 0 {
			idleTimeout := time.Duration(account.GetSessionIdleTimeoutMinutes()) * time.Minute
			idleTimeouts := map[int64]time.Duration{account.ID: idleTimeout}
			if sessions, err := h.sessionLimitCache.GetActiveSessionCountBatch(ctx, []int64{account.ID}, idleTimeouts); err == nil {
				if count, ok := sessions[account.ID]; ok {
					item.ActiveSessions = &count
				}
			}
		}

		if h.rpmCache != nil && account.GetBaseRPM() > 0 {
			if rpm, err := h.rpmCache.GetRPM(ctx, account.ID); err == nil {
				item.CurrentRPM = &rpm
			}
		}
	}

	h.enrichShadowParents(ctx, []AccountWithConcurrency{item})

	return item
}

func (h *AccountHandler) enrichOpenAIStreamDegradation(item *AccountWithConcurrency, accountID int64) {
	if h == nil || item == nil || h.rateLimitService == nil || accountID <= 0 {
		return
	}
	snapshot, degraded := h.rateLimitService.SnapshotOpenAIStreamDegradation(accountID)
	if !degraded {
		return
	}
	item.StreamDegraded = true
	item.StreamDegradationLevel = snapshot.Level
	item.StreamDegradationTimeouts = snapshot.ConsecutiveTimeouts
	if !snapshot.DegradedSince.IsZero() {
		degradedSince := snapshot.DegradedSince
		item.StreamDegradedSince = &degradedSince
	}
	if !snapshot.NextProbeAt.IsZero() {
		nextProbeAt := snapshot.NextProbeAt
		item.StreamNextProbeAt = &nextProbeAt
	}
}

// List handles listing all accounts with pagination
// GET /api/v1/admin/accounts
func (h *AccountHandler) List(c *gin.Context) {
	page, pageSize := response.ParsePagination(c)
	platform := c.Query("platform")
	accountType := c.Query("type")
	status := c.Query("status")
	search := c.Query("search")
	privacyMode := strings.TrimSpace(c.Query("privacy_mode"))
	oauthQuotaFilter, filterErr := parseAccountOAuthQuotaFilter(c)
	if filterErr != nil {
		response.ErrorFrom(c, filterErr)
		return
	}
	planTypeFilter, planFilterErr := parseAccountOAuthPlanFilter(c)
	if planFilterErr != nil {
		response.ErrorFrom(c, planFilterErr)
		return
	}
	excelBPSFilter, bpsFilterErr := parseAccountExcelBPSFilter(c)
	if bpsFilterErr != nil {
		response.ErrorFrom(c, bpsFilterErr)
		return
	}
	sortBy := c.DefaultQuery("sort_by", "name")
	sortOrder := c.DefaultQuery("sort_order", "asc")
	// 标准化和验证 search 参数
	search = strings.TrimSpace(search)
	if len(search) > 100 {
		search = search[:100]
	}
	lite := parseBoolQueryWithDefault(c.Query("lite"), false)
	// 调度分需要跨候选池批量打分并读取负载，默认列表不计算；只有前端列可见时才显式开启。
	includeSchedulerScore := parseBoolQueryWithDefault(c.Query("include_scheduler_score"), false)
	// 最近一小时使用情况涉及 usage_logs + ops_error_logs 聚合，也只在对应列可见时查询。
	includeHourlyUsage := parseBoolQueryWithDefault(c.Query("include_hourly_usage"), false)

	var groupID int64
	if groupIDStr := c.Query("group"); groupIDStr != "" {
		if groupIDStr == accountListGroupUngroupedQueryValue {
			groupID = appscheduler.AccountListGroupUngrouped
		} else {
			parsedGroupID, parseErr := strconv.ParseInt(groupIDStr, 10, 64)
			if parseErr != nil {
				response.ErrorFrom(c, infraerrors.BadRequest("INVALID_GROUP_FILTER", "invalid group filter"))
				return
			}
			if parsedGroupID < 0 {
				response.ErrorFrom(c, infraerrors.BadRequest("INVALID_GROUP_FILTER", "invalid group filter"))
				return
			}
			groupID = parsedGroupID
		}
	}

	var accounts []domain.Account
	var total int64
	var err error
	if planTypeFilter != "" {
		filteredService, ok := h.adminService.(ports.AdminAccountOAuthPlanListService)
		if !ok {
			response.Error(c, http.StatusServiceUnavailable, "account service does not support OAuth plan filtering")
			return
		}
		accounts, total, err = filteredService.ListAccountsWithPlanTypeFilter(
			c.Request.Context(), page, pageSize, platform, accountType, status, search,
			groupID, privacyMode, sortBy, sortOrder, oauthQuotaFilter, excelBPSFilter, planTypeFilter,
		)
	} else if excelBPSFilter != "" {
		filteredService, ok := h.adminService.(ports.AdminAccountFeatureListService)
		if !ok {
			response.Error(c, http.StatusServiceUnavailable, "account service does not support Excel BPS filtering")
			return
		}
		accounts, total, err = filteredService.ListAccountsWithFeatureFilters(
			c.Request.Context(), page, pageSize, platform, accountType, status, search,
			groupID, privacyMode, sortBy, sortOrder, oauthQuotaFilter, excelBPSFilter,
		)
	} else if oauthQuotaFilter != "" {
		filteredService, ok := h.adminService.(ports.AdminAccountOAuthQuotaListService)
		if !ok {
			response.Error(c, http.StatusServiceUnavailable, "account service does not support OAuth quota filtering")
			return
		}
		accounts, total, err = filteredService.ListAccountsWithOAuthQuotaFilter(
			c.Request.Context(), page, pageSize, platform, accountType, status, search,
			groupID, privacyMode, sortBy, sortOrder, oauthQuotaFilter,
		)
	} else {
		accounts, total, err = h.adminService.ListAccounts(c.Request.Context(), page, pageSize, platform, accountType, status, search, groupID, privacyMode, sortBy, sortOrder)
	}
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if h.ollamaCloudUsage != nil && len(accounts) > 0 {
		accountPointers := make([]*domain.Account, len(accounts))
		for index := range accounts {
			accountPointers[index] = &accounts[index]
		}
		if err := h.ollamaCloudUsage.ResolveAccounts(c.Request.Context(), accountPointers); err != nil {
			response.ErrorFrom(c, err)
			return
		}
	}

	// Get current concurrency counts for all accounts
	accountIDs := make([]int64, len(accounts))
	for i, acc := range accounts {
		accountIDs[i] = acc.ID
	}

	if lite {
		items := h.buildAccountListLiteItems(c.Request.Context(), accounts, accountIDs)
		etag := buildAccountsListLiteETag(items, total, page, pageSize, platform, accountType, status, search, oauthQuotaFilter, excelBPSFilter, planTypeFilter, privacyMode, sortBy, sortOrder, strconv.FormatInt(groupID, 10))
		if etag != "" {
			c.Header("ETag", etag)
			c.Header("Vary", "If-None-Match")
			if ifNoneMatchMatched(c.GetHeader("If-None-Match"), etag) {
				c.Status(http.StatusNotModified)
				return
			}
		}
		response.Paginated(c, items, total, page, pageSize)
		return
	}

	// 与 Redis 运行时数据和调度分并行加载，避免可选统计串行增加列表等待时间。
	var hourlyUsage map[int64]*usagestats.AccountHourlyUsageStats
	var hourlyUsageDone chan struct{}
	if includeHourlyUsage && len(accountIDs) > 0 && h.accountUsageService != nil {
		hourlyUsageDone = make(chan struct{})
		now := time.Now().UTC()
		requestCtx := c.Request.Context()
		go func() {
			defer close(hourlyUsageDone)
			queryCtx, cancel := context.WithTimeout(requestCtx, accountHourlyUsageQueryTimeout)
			defer cancel()
			stats, statsErr := h.accountUsageService.GetAccountHourlyUsageStatsBatch(queryCtx, accountIDs, now.Add(-time.Hour), now)
			if statsErr == nil {
				hourlyUsage = stats
			}
		}()
	}

	concurrencyCounts := make(map[int64]int)
	sessionIDGrowth := make(map[int64]int64)
	var windowCosts map[int64]float64
	var activeSessions map[int64]int
	var rpmCounts map[int64]int
	// 双重门控：用户要看该列，且当前页确实有 OpenAI 账号，才进入昂贵的候选池打分路径。
	var schedulerScores map[int64]*AccountSchedulerScore
	var schedulerGroupScores map[int64][]AccountSchedulerGroupScore
	pageHasOpenAIAccounts := false
	for i := range accounts {
		if accounts[i].Platform == domain.PlatformOpenAI {
			pageHasOpenAIAccounts = true
			break
		}
	}
	if includeSchedulerScore && pageHasOpenAIAccounts {
		schedulerFilterPool := h.listAccountSchedulerScoreFilterPool(c.Request.Context(), platform, accountType, status, search, groupID, privacyMode, oauthQuotaFilter, excelBPSFilter, planTypeFilter)
		schedulerScores, schedulerGroupScores = h.buildOpenAIAccountSchedulerScores(c.Request.Context(), accounts, schedulerFilterPool)
	}

	// 始终获取并发数（Redis ZCARD，极低开销）
	if h.concurrencyService != nil {
		if cc, ccErr := h.concurrencyService.GetAccountConcurrencyBatch(c.Request.Context(), accountIDs); ccErr == nil && cc != nil {
			concurrencyCounts = cc
		}
	}
	for accountID, count := range ops.DefaultOpenAISessionIDRateMetrics().Snapshot(accountIDs, time.Now().UTC()).Counts {
		sessionIDGrowth[accountID] = count
	}

	// 识别需要查询窗口费用、会话数和 RPM 的账号（Anthropic OAuth/SetupToken 且启用了相应功能）
	windowCostStarts := make(map[int64]time.Time)
	sessionLimitAccountIDs := make([]int64, 0)
	rpmAccountIDs := make([]int64, 0)
	sessionIdleTimeouts := make(map[int64]time.Duration) // 各账号的会话空闲超时配置
	for i := range accounts {
		acc := &accounts[i]
		if acc.IsAnthropicOAuthOrSetupToken() {
			if acc.GetWindowCostLimit() > 0 {
				windowCostStarts[acc.ID] = acc.GetCurrentWindowStartTime()
			}
			if acc.GetMaxSessions() > 0 {
				sessionLimitAccountIDs = append(sessionLimitAccountIDs, acc.ID)
				sessionIdleTimeouts[acc.ID] = time.Duration(acc.GetSessionIdleTimeoutMinutes()) * time.Minute
			}
			if acc.GetBaseRPM() > 0 {
				rpmAccountIDs = append(rpmAccountIDs, acc.ID)
			}
		}
	}

	// 始终获取 RPM 计数（Redis GET，极低开销）
	if len(rpmAccountIDs) > 0 && h.rpmCache != nil {
		rpmCounts, _ = h.rpmCache.GetRPMBatch(c.Request.Context(), rpmAccountIDs)
		if rpmCounts == nil {
			rpmCounts = make(map[int64]int)
		}
	}

	// 始终获取活跃会话数（Redis ZCARD，低开销）
	if len(sessionLimitAccountIDs) > 0 && h.sessionLimitCache != nil {
		activeSessions, _ = h.sessionLimitCache.GetActiveSessionCountBatch(c.Request.Context(), sessionLimitAccountIDs, sessionIdleTimeouts)
		if activeSessions == nil {
			activeSessions = make(map[int64]int)
		}
	}

	// 一次 SQL 获取各账号独立窗口的费用，避免列表页产生 N+1 聚合查询。
	if len(windowCostStarts) > 0 && h.accountUsageService != nil {
		windowCosts = make(map[int64]float64)
		statsByAccount, _ := h.accountUsageService.GetAccountWindowStatsByStartBatch(c.Request.Context(), windowCostStarts)
		for accountID, stats := range statsByAccount {
			if stats != nil {
				windowCosts[accountID] = stats.StandardCost
			}
		}
	}
	if hourlyUsageDone != nil {
		<-hourlyUsageDone
	}
	cpaCapacities := h.getCPACapacityStatuses(c.Request.Context(), accounts)

	// Build response with concurrency info
	result := make([]AccountWithConcurrency, len(accounts))
	for i := range accounts {
		acc := &accounts[i]
		item := AccountWithConcurrency{
			Account:                  h.accountResponseFromService(acc),
			CurrentConcurrency:       concurrencyCounts[acc.ID],
			SessionIDGrowthPerMinute: sessionIDGrowth[acc.ID],
			CPACapacity:              cpaCapacities[acc.ID],
			SchedulerScore:           schedulerScores[acc.ID],
			SchedulerScores:          schedulerGroupScores[acc.ID],
			HourlyUsage:              hourlyUsage[acc.ID],
		}
		h.enrichOpenAIStreamDegradation(&item, acc.ID)

		// 添加窗口费用（仅当启用时）
		if windowCosts != nil {
			if cost, ok := windowCosts[acc.ID]; ok {
				item.CurrentWindowCost = &cost
			}
		}

		// 添加活跃会话数（仅当启用时）
		if activeSessions != nil {
			if count, ok := activeSessions[acc.ID]; ok {
				item.ActiveSessions = &count
			}
		}

		// 添加 RPM 计数（仅当启用时）
		if rpmCounts != nil {
			if rpm, ok := rpmCounts[acc.ID]; ok {
				item.CurrentRPM = &rpm
			}
		}

		result[i] = item
	}

	h.enrichShadowParents(c.Request.Context(), result)

	// Keep the ordinary list's ETag shape identical when no feature filter is
	// selected; the extended builder includes each selected filter in the hash.
	etag := ""
	if oauthQuotaFilter == "" && excelBPSFilter == "" && planTypeFilter == "" {
		etag = buildAccountsListETag(result, total, page, pageSize, platform, accountType, status, search, lite)
	} else {
		etag = buildAccountsListETagWithOAuthQuota(result, total, page, pageSize, platform, accountType, status, search, oauthQuotaFilter, lite, excelBPSFilter, planTypeFilter)
	}
	if etag != "" {
		c.Header("ETag", etag)
		c.Header("Vary", "If-None-Match")
		if ifNoneMatchMatched(c.GetHeader("If-None-Match"), etag) {
			c.Status(http.StatusNotModified)
			return
		}
	}

	response.Paginated(c, result, total, page, pageSize)
}

// buildAccountsListETag keeps the pre-filter helper signature for callers that
// only need the ordinary account-list ETag.
func buildAccountsListETag(
	items []AccountWithConcurrency,
	total int64,
	page, pageSize int,
	platform, accountType, status, search string,
	lite bool,
) string {
	return buildAccountsListETagWithOAuthQuota(items, total, page, pageSize, platform, accountType, status, search, "", lite)
}

func buildAccountsListETagWithOAuthQuota(
	items []AccountWithConcurrency,
	total int64,
	page, pageSize int,
	platform, accountType, status, search string,
	oauthQuotaFilter string,
	lite bool,
	featureFilters ...string,
) string {
	excelBPSFilter := ""
	planTypeFilter := ""
	if len(featureFilters) > 0 {
		excelBPSFilter = featureFilters[0]
	}
	if len(featureFilters) > 1 {
		planTypeFilter = featureFilters[1]
	}
	payload := struct {
		Total       int64                    `json:"total"`
		Page        int                      `json:"page"`
		PageSize    int                      `json:"page_size"`
		Platform    string                   `json:"platform"`
		AccountType string                   `json:"type"`
		Status      string                   `json:"status"`
		Search      string                   `json:"search"`
		OAuthQuota  string                   `json:"oauth_quota,omitempty"`
		ExcelBPS    string                   `json:"excel_bps,omitempty"`
		PlanType    string                   `json:"plan_type,omitempty"`
		Lite        bool                     `json:"lite"`
		Items       []AccountWithConcurrency `json:"items"`
	}{
		Total:       total,
		Page:        page,
		PageSize:    pageSize,
		Platform:    platform,
		AccountType: accountType,
		Status:      status,
		Search:      search,
		OAuthQuota:  oauthQuotaFilter,
		ExcelBPS:    excelBPSFilter,
		PlanType:    planTypeFilter,
		Lite:        lite,
		Items:       items,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return "\"" + hex.EncodeToString(sum[:]) + "\""
}

func ifNoneMatchMatched(ifNoneMatch, etag string) bool {
	if etag == "" || ifNoneMatch == "" {
		return false
	}
	for _, token := range strings.Split(ifNoneMatch, ",") {
		candidate := strings.TrimSpace(token)
		if candidate == "*" {
			return true
		}
		if candidate == etag {
			return true
		}
		if strings.HasPrefix(candidate, "W/") && strings.TrimPrefix(candidate, "W/") == etag {
			return true
		}
	}
	return false
}
