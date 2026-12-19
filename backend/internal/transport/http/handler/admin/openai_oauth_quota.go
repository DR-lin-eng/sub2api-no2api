package admin

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/response"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/handler/dto"
	"github.com/gin-gonic/gin"
	"golang.org/x/sync/errgroup"
)

type openAIQuotaService interface {
	QueryUsage(ctx context.Context, accountID int64) (*gatewayprotocol.OpenAIQuotaUsage, error)
	CacheResetCreditsSnapshot(ctx context.Context, accountID int64, credits *gatewayprotocol.OpenAIRateLimitResetCredits) error
	ResetCredit(ctx context.Context, accountID int64) (*domain.OpenAIQuotaResetResult, error)
}

type openAIQuotaServerUsageQuerier interface {
	QueryUsageWithServerUsage(ctx context.Context, accountID int64) (*gatewayprotocol.OpenAIQuotaUsage, error)
}

type openAIQuotaRateLimitSnapshotCacher interface {
	CacheRateLimitSnapshot(ctx context.Context, accountID int64, usage *gatewayprotocol.OpenAIQuotaUsage) error
}

type openAIAccountStateRecoverer interface {
	RecoverAccountState(ctx context.Context, accountID int64, options appscheduler.AccountRecoveryOptions) (*appscheduler.SuccessfulTestRecoveryResult, error)
}

type openAIQuotaAccountAutoEnabler interface {
	MaybeAutoEnableOpenAIAccountAfterQuotaQuery(ctx context.Context, accountID int64, usage *gatewayprotocol.OpenAIQuotaUsage) (*domain.Account, bool, error)
}

const (
	openAIQuotaResetWarningCacheRefreshFailed    = "reset_credit_cache_refresh_failed"
	openAIQuotaResetWarningAccountRecoveryFailed = "account_state_recovery_failed"
	openAIQuotaResetWarningAccountRefreshFailed  = "account_state_refresh_failed"
	openAIQuotaResetPostProcessTimeout           = 8 * time.Second
	openAIQuotaRefreshBatchConcurrency           = 4
	openAIQuotaRefreshBatchMaxAccounts           = 20
	openAIQuotaResetBatchConcurrency             = 2
	openAIQuotaResetBatchMaxAccounts             = 20
)

var errOpenAIQuotaEmptyResult = errors.New("openai quota query returned an empty result")

type openAIQuotaResetResponse struct {
	domain.OpenAIQuotaResetResult
	Quota                 *gatewayprotocol.OpenAIQuotaUsage `json:"quota,omitempty"`
	Account               *dto.Account                      `json:"account,omitempty"`
	CacheRefreshed        bool                              `json:"cache_refreshed"`
	AccountStateRecovered bool                              `json:"account_state_recovered"`
	WarningCode           string                            `json:"warning_code,omitempty"`
}

type openAIQuotaRefreshResponse struct {
	gatewayprotocol.OpenAIQuotaUsage
	CachePersisted             bool         `json:"cache_persisted"`
	RateLimitSnapshotPersisted bool         `json:"rate_limit_snapshot_persisted"`
	AccountAutoEnabled         bool         `json:"account_auto_enabled"`
	Account                    *dto.Account `json:"account,omitempty"`
}

// OpenAIQuotaUsage implements json.Unmarshaler for the upstream protocol.
// Because the quota refresh response embeds that type, encoding/json would
// otherwise promote its UnmarshalJSON method and silently drop the sibling
// persistence flags when clients/tests decode the response envelope.
func (r *openAIQuotaRefreshResponse) UnmarshalJSON(data []byte) error {
	if r == nil {
		return nil
	}
	var usage gatewayprotocol.OpenAIQuotaUsage
	if err := json.Unmarshal(data, &usage); err != nil {
		return err
	}
	var meta struct {
		CachePersisted             bool         `json:"cache_persisted"`
		RateLimitSnapshotPersisted bool         `json:"rate_limit_snapshot_persisted"`
		AccountAutoEnabled         bool         `json:"account_auto_enabled"`
		Account                    *dto.Account `json:"account,omitempty"`
	}
	if err := json.Unmarshal(data, &meta); err != nil {
		return err
	}
	r.OpenAIQuotaUsage = usage
	r.CachePersisted = meta.CachePersisted
	r.RateLimitSnapshotPersisted = meta.RateLimitSnapshotPersisted
	r.AccountAutoEnabled = meta.AccountAutoEnabled
	r.Account = meta.Account
	return nil
}

func openAIQuotaResetPostProcessContext(ctx context.Context) (context.Context, context.CancelFunc) {
	base := context.Background()
	if ctx != nil {
		base = context.WithoutCancel(ctx)
	}
	return context.WithTimeout(base, openAIQuotaResetPostProcessTimeout)
}

func (h *OpenAIOAuthHandler) queryOpenAIQuotaUsage(ctx context.Context, accountID int64) (*gatewayprotocol.OpenAIQuotaUsage, error) {
	if detailed, ok := h.quotaService.(openAIQuotaServerUsageQuerier); ok {
		return detailed.QueryUsageWithServerUsage(ctx, accountID)
	}
	return h.quotaService.QueryUsage(ctx, accountID)
}

func (h *OpenAIOAuthHandler) refreshOpenAIQuota(ctx context.Context, accountID int64) (*openAIQuotaRefreshResponse, error) {
	query := h.queryOpenAIQuotaUsage
	if refresher, ok := h.quotaService.(interface {
		RefreshUsage(context.Context, int64) (*gatewayprotocol.OpenAIQuotaUsage, error)
	}); ok {
		query = refresher.RefreshUsage
	}
	usage, err := query(ctx, accountID)
	if err != nil {
		return nil, err
	}
	if usage == nil {
		return nil, errOpenAIQuotaEmptyResult
	}

	result := &openAIQuotaRefreshResponse{OpenAIQuotaUsage: *usage}
	if err := h.quotaService.CacheResetCreditsSnapshot(ctx, accountID, usage.RateLimitResetCredits); err != nil {
		slog.Warn("openai_quota_reset_credit_cache_persist_failed", "account_id", accountID, "error", err)
	} else {
		result.CachePersisted = true
	}
	if cacher, ok := h.quotaService.(openAIQuotaRateLimitSnapshotCacher); ok {
		if err := cacher.CacheRateLimitSnapshot(ctx, accountID, usage); err != nil {
			slog.Warn("openai_quota_rate_limit_snapshot_persist_failed", "account_id", accountID, "error", err)
		} else {
			result.RateLimitSnapshotPersisted = true
		}
	}
	if enabler, ok := h.rateLimitService.(openAIQuotaAccountAutoEnabler); ok {
		account, enabled, err := enabler.MaybeAutoEnableOpenAIAccountAfterQuotaQuery(ctx, accountID, usage)
		if err != nil {
			return nil, err
		}
		result.AccountAutoEnabled = enabled
		if enabled && account != nil {
			result.Account = dto.AccountFromService(account)
		}
	}
	return result, nil
}

// QueryQuota queries the rate-limit / quota usage and may restore an account
// marked by the OAuth failure circuit when the corresponding setting is enabled.
// GET /api/v1/admin/openai/accounts/:id/quota
func (h *OpenAIOAuthHandler) QueryQuota(c *gin.Context) {
	accountID, ok := openAIQuotaAccountID(c)
	if !ok {
		return
	}
	if h.quotaService == nil {
		response.BadRequest(c, "openai quota service is not enabled")
		return
	}
	usage, err := h.queryOpenAIQuotaUsage(c.Request.Context(), accountID)
	if err != nil {
		writeOpenAIAuthenticatedError(c, err)
		return
	}
	if enabler, ok := h.rateLimitService.(openAIQuotaAccountAutoEnabler); ok {
		if _, _, enableErr := enabler.MaybeAutoEnableOpenAIAccountAfterQuotaQuery(c.Request.Context(), accountID, usage); enableErr != nil {
			slog.Warn("openai_quota_query_auto_enable_failed", "account_id", accountID, "error", enableErr)
		}
	}
	response.Success(c, usage)
}

// RefreshQuota queries the latest quota and persists reset-credit expiration data.
// POST /api/v1/admin/openai/accounts/:id/quota/refresh
func (h *OpenAIOAuthHandler) RefreshQuota(c *gin.Context) {
	accountID, ok := openAIQuotaAccountID(c)
	if !ok {
		return
	}
	if h.quotaService == nil {
		response.BadRequest(c, "openai quota service is not enabled")
		return
	}

	result, err := h.refreshOpenAIQuota(c.Request.Context(), accountID)
	if err != nil {
		if errors.Is(err, errOpenAIQuotaEmptyResult) {
			response.Error(c, http.StatusInternalServerError, err.Error())
			return
		}
		writeOpenAIAuthenticatedError(c, err)
		return
	}
	response.Success(c, result)
}

type openAIQuotaRefreshBatchRequest struct {
	AccountIDs []int64 `json:"account_ids"`
}

type openAIQuotaRefreshBatchResponse struct {
	Results           map[int64]*openAIQuotaRefreshResponse `json:"results"`
	Errors            map[int64]string                      `json:"errors"`
	SkippedAccountIDs []int64                               `json:"skipped_account_ids"`
}

type openAIQuotaResetBatchRequest struct {
	AccountIDs []int64 `json:"account_ids"`
}

type openAIQuotaResetBatchResponse struct {
	Results           map[int64]*openAIQuotaResetResponse `json:"results"`
	Errors            map[int64]string                    `json:"errors"`
	SkippedAccountIDs []int64                             `json:"skipped_account_ids"`
}

// RefreshQuotaBatch actively queries selected OpenAI OAuth accounts with bounded concurrency.
// POST /api/v1/admin/openai/accounts/quota/refresh/batch
func (h *OpenAIOAuthHandler) RefreshQuotaBatch(c *gin.Context) {
	var req openAIQuotaRefreshBatchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	accountIDs := normalizeInt64IDList(req.AccountIDs)
	if len(accountIDs) == 0 {
		response.BadRequest(c, "account_ids is required")
		return
	}
	if len(accountIDs) > openAIQuotaRefreshBatchMaxAccounts {
		response.BadRequest(c, "account_ids must contain at most 20 unique IDs")
		return
	}
	if h.quotaService == nil {
		response.BadRequest(c, "openai quota service is not enabled")
		return
	}
	if h.adminService == nil {
		response.Error(c, http.StatusServiceUnavailable, "admin account service is not available")
		return
	}

	accounts, err := h.adminService.GetAccountsByIDs(c.Request.Context(), accountIDs)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	accountsByID := make(map[int64]*domain.Account, len(accounts))
	for _, account := range accounts {
		if account != nil {
			accountsByID[account.ID] = account
		}
	}

	result := openAIQuotaRefreshBatchResponse{
		Results: make(map[int64]*openAIQuotaRefreshResponse),
		Errors:  make(map[int64]string),
	}
	eligibleIDs := make([]int64, 0, len(accountIDs))
	for _, accountID := range accountIDs {
		account := accountsByID[accountID]
		if account == nil {
			result.Errors[accountID] = domain.ErrAccountNotFound.Error()
			continue
		}
		if !account.IsOpenAIOAuth() {
			result.SkippedAccountIDs = append(result.SkippedAccountIDs, accountID)
			continue
		}
		eligibleIDs = append(eligibleIDs, accountID)
	}

	var mu sync.Mutex
	g, gctx := errgroup.WithContext(c.Request.Context())
	g.SetLimit(openAIQuotaRefreshBatchConcurrency)
	for _, accountID := range eligibleIDs {
		accountID := accountID
		g.Go(func() error {
			quota, quotaErr := h.refreshOpenAIQuota(gctx, accountID)
			mu.Lock()
			defer mu.Unlock()
			if quotaErr != nil {
				result.Errors[accountID] = quotaErr.Error()
				return nil
			}
			result.Results[accountID] = quota
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}

// resetOpenAIQuota consumes one non-refundable reset credit and repairs local
// account state. The helper is shared by the single-account and bounded batch
// endpoints so both paths have identical recovery/cache semantics.
func (h *OpenAIOAuthHandler) resetOpenAIQuota(ctx context.Context, accountID int64) (*openAIQuotaResetResponse, error) {
	if h == nil || h.quotaService == nil {
		return nil, errors.New("openai quota service is not enabled")
	}
	result, err := h.quotaService.ResetCredit(ctx, accountID)
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("openai quota reset returned an empty result")
	}

	resetResponse := &openAIQuotaResetResponse{OpenAIQuotaResetResult: *result}
	postCtx, cancelPost := openAIQuotaResetPostProcessContext(ctx)
	defer cancelPost()

	if h.rateLimitService == nil {
		resetResponse.WarningCode = openAIQuotaResetWarningAccountRecoveryFailed
		return resetResponse, nil
	}
	if _, err := h.rateLimitService.RecoverAccountState(postCtx, accountID, appscheduler.AccountRecoveryOptions{
		InvalidateToken: true,
	}); err != nil {
		slog.Warn("openai_quota_reset_account_recovery_failed", "account_id", accountID, "error", err)
		resetResponse.WarningCode = openAIQuotaResetWarningAccountRecoveryFailed
		return resetResponse, nil
	}
	resetResponse.AccountStateRecovered = true

	// Reset post-processing only needs fresh quota/reset-credit state; avoid an
	// additional profile counter request on this latency-sensitive path.
	usage, usageErr := h.quotaService.QueryUsage(postCtx, accountID)
	if usageErr != nil || usage == nil {
		slog.Warn("openai_quota_reset_cache_refresh_failed", "account_id", accountID, "error", usageErr)
		resetResponse.WarningCode = openAIQuotaResetWarningCacheRefreshFailed
	} else {
		creditsErr := h.quotaService.CacheResetCreditsSnapshot(postCtx, accountID, usage.RateLimitResetCredits)
		var snapshotErr error
		if cacher, ok := h.quotaService.(openAIQuotaRateLimitSnapshotCacher); ok {
			snapshotErr = cacher.CacheRateLimitSnapshot(postCtx, accountID, usage)
		}
		if creditsErr != nil {
			slog.Warn("openai_quota_reset_cache_refresh_failed", "account_id", accountID, "error", creditsErr)
		}
		if snapshotErr != nil {
			slog.Warn("openai_quota_rate_limit_snapshot_persist_failed", "account_id", accountID, "error", snapshotErr)
		}
		if creditsErr != nil || snapshotErr != nil {
			resetResponse.WarningCode = openAIQuotaResetWarningCacheRefreshFailed
		} else {
			resetResponse.Quota = usage
			resetResponse.CacheRefreshed = true
		}
	}

	if h.adminService == nil {
		if resetResponse.WarningCode == "" {
			resetResponse.WarningCode = openAIQuotaResetWarningAccountRefreshFailed
		}
		return resetResponse, nil
	}
	account, err := h.adminService.GetAccount(postCtx, accountID)
	if err != nil {
		slog.Warn("openai_quota_reset_account_refresh_failed", "account_id", accountID, "error", err)
		if resetResponse.WarningCode == "" {
			resetResponse.WarningCode = openAIQuotaResetWarningAccountRefreshFailed
		}
		return resetResponse, nil
	}
	resetResponse.Account = dto.AccountFromService(account)
	return resetResponse, nil
}

// ResetQuota consumes a non-refundable reset credit and repairs local account state.
// POST /api/v1/admin/openai/accounts/:id/reset-quota
func (h *OpenAIOAuthHandler) ResetQuota(c *gin.Context) {
	accountID, ok := openAIQuotaAccountID(c)
	if !ok {
		return
	}
	if h.quotaService == nil {
		response.BadRequest(c, "openai quota service is not enabled")
		return
	}
	resetResponse, err := h.resetOpenAIQuota(c.Request.Context(), accountID)
	if err != nil {
		writeOpenAIAuthenticatedError(c, err)
		return
	}
	response.Success(c, resetResponse)
}

// ResetQuotaBatch consumes at most one reset credit per selected OpenAI OAuth
// account. Each account is isolated so one exhausted card or upstream failure
// does not prevent the remaining accounts from being processed.
// POST /api/v1/admin/openai/accounts/quota/reset/batch
func (h *OpenAIOAuthHandler) ResetQuotaBatch(c *gin.Context) {
	var req openAIQuotaResetBatchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	accountIDs := normalizeInt64IDList(req.AccountIDs)
	if len(accountIDs) == 0 {
		response.BadRequest(c, "account_ids is required")
		return
	}
	if len(accountIDs) > openAIQuotaResetBatchMaxAccounts {
		response.BadRequest(c, "account_ids must contain at most 20 unique IDs")
		return
	}
	if h.quotaService == nil {
		response.BadRequest(c, "openai quota service is not enabled")
		return
	}
	if h.adminService == nil {
		response.Error(c, http.StatusServiceUnavailable, "admin account service is not available")
		return
	}

	accounts, err := h.adminService.GetAccountsByIDs(c.Request.Context(), accountIDs)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	accountsByID := make(map[int64]*domain.Account, len(accounts))
	for _, account := range accounts {
		if account != nil {
			accountsByID[account.ID] = account
		}
	}
	result := openAIQuotaResetBatchResponse{
		Results: make(map[int64]*openAIQuotaResetResponse),
		Errors:  make(map[int64]string),
	}
	eligibleIDs := make([]int64, 0, len(accountIDs))
	for _, accountID := range accountIDs {
		account := accountsByID[accountID]
		if account == nil {
			result.Errors[accountID] = domain.ErrAccountNotFound.Error()
			continue
		}
		if !account.IsOpenAIOAuth() || account.IsShadow() {
			result.SkippedAccountIDs = append(result.SkippedAccountIDs, accountID)
			continue
		}
		eligibleIDs = append(eligibleIDs, accountID)
	}

	var mu sync.Mutex
	g, gctx := errgroup.WithContext(c.Request.Context())
	g.SetLimit(openAIQuotaResetBatchConcurrency)
	for _, accountID := range eligibleIDs {
		accountID := accountID
		g.Go(func() error {
			resetResponse, resetErr := h.resetOpenAIQuota(gctx, accountID)
			mu.Lock()
			defer mu.Unlock()
			if resetErr != nil {
				result.Errors[accountID] = resetErr.Error()
				return nil
			}
			result.Results[accountID] = resetResponse
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}

func openAIQuotaAccountID(c *gin.Context) (int64, bool) {
	accountID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "Invalid account ID")
		return 0, false
	}
	return accountID, true
}
