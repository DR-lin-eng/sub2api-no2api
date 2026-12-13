package admin

import (
	"strconv"
	"strings"

	appaccounts "github.com/DR-lin-eng/sub2api-no2api/internal/application/accounts"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/response"
	"github.com/gin-gonic/gin"
)

type upstreamBillingProbeEnabledRequest struct {
	Enabled *bool `json:"enabled" binding:"required"`
}

type upstreamBillingProbeBatchRequest struct {
	AccountIDs []int64 `json:"account_ids" binding:"required"`
}

func (h *AccountHandler) GetUpstreamBillingProbeSettings(c *gin.Context) {
	if h.upstreamBillingProbe == nil {
		response.ErrorFrom(c, appaccounts.ErrUpstreamBillingProbeUnavailable)
		return
	}
	settings, err := h.upstreamBillingProbe.GetSettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, settings)
}

func (h *AccountHandler) UpdateUpstreamBillingProbeSettings(c *gin.Context) {
	if h.upstreamBillingProbe == nil {
		response.ErrorFrom(c, appaccounts.ErrUpstreamBillingProbeUnavailable)
		return
	}
	var req appsettings.UpstreamBillingProbeSettings
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	if err := h.upstreamBillingProbe.UpdateSettings(c.Request.Context(), &req); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	settings, err := h.upstreamBillingProbe.GetSettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, settings)
}

func (h *AccountHandler) SetUpstreamBillingProbeEnabled(c *gin.Context) {
	if h.upstreamBillingProbe == nil {
		response.ErrorFrom(c, appaccounts.ErrUpstreamBillingProbeUnavailable)
		return
	}
	accountID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || accountID <= 0 {
		response.BadRequest(c, "Invalid account ID")
		return
	}
	var req upstreamBillingProbeEnabledRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	if err := h.upstreamBillingProbe.SetAccountEnabled(c.Request.Context(), accountID, *req.Enabled); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"account_id": accountID, "enabled": *req.Enabled})
}

func (h *AccountHandler) ProbeUpstreamBilling(c *gin.Context) {
	if h.upstreamBillingProbe == nil {
		response.ErrorFrom(c, appaccounts.ErrUpstreamBillingProbeUnavailable)
		return
	}
	accountID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || accountID <= 0 {
		response.BadRequest(c, "Invalid account ID")
		return
	}
	snapshot, err := h.upstreamBillingProbe.ProbeAccount(c.Request.Context(), accountID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, appaccounts.UpstreamBillingProbeResult{AccountID: accountID, Snapshot: snapshot})
}

// QueryUpstreamQuota reads quota directly from the configured upstream. The
// result is transient and is never stored in the local database.
func (h *AccountHandler) QueryUpstreamQuota(c *gin.Context) {
	if h.upstreamBillingProbe == nil {
		response.ErrorFrom(c, appaccounts.ErrUpstreamBillingProbeUnavailable)
		return
	}
	accountID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || accountID <= 0 {
		response.BadRequest(c, "Invalid account ID")
		return
	}
	result, err := h.upstreamBillingProbe.QueryAccountQuota(c.Request.Context(), accountID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}

func (h *AccountHandler) ProbeUpstreamBillingBatch(c *gin.Context) {
	if h.upstreamBillingProbe == nil {
		response.ErrorFrom(c, appaccounts.ErrUpstreamBillingProbeUnavailable)
		return
	}
	var req upstreamBillingProbeBatchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	if len(req.AccountIDs) == 0 || len(req.AccountIDs) > appsettings.UpstreamBillingProbeMaxPerCycle {
		response.BadRequest(c, "account_ids must contain between 1 and 20 items")
		return
	}
	seen := make(map[int64]struct{}, len(req.AccountIDs))
	accountIDs := make([]int64, 0, len(req.AccountIDs))
	for _, accountID := range req.AccountIDs {
		if accountID <= 0 {
			response.BadRequest(c, "account_ids must contain positive IDs")
			return
		}
		if _, exists := seen[accountID]; exists {
			continue
		}
		seen[accountID] = struct{}{}
		accountIDs = append(accountIDs, accountID)
	}
	response.Success(c, gin.H{"results": h.upstreamBillingProbe.ProbeAccounts(c.Request.Context(), accountIDs)})
}

type upstreamGroupPreviewRequest struct {
	AccountID int64  `json:"account_id" binding:"min=0"`
	Platform  string `json:"platform"`
	BaseURL   string `json:"base_url"`
	APIKey    string `json:"api_key"`
	ProxyID   *int64 `json:"proxy_id" binding:"omitempty,gt=0"`
}

// PreviewUpstreamGroup reads the upstream group's display text using either a saved
// account's connection or the editor's draft credentials. Nothing is persisted.
func (h *AccountHandler) PreviewUpstreamGroup(c *gin.Context) {
	if h.upstreamBillingProbe == nil {
		response.ErrorFrom(c, appaccounts.ErrUpstreamBillingProbeUnavailable)
		return
	}
	var req upstreamGroupPreviewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid group preview request")
		return
	}
	ctx := c.Request.Context()
	var account *domain.Account
	if req.AccountID > 0 {
		// A stored key must only be sent with its stored URL, headers and proxy.
		if req.Platform != "" || req.BaseURL != "" || req.APIKey != "" || req.ProxyID != nil {
			response.BadRequest(c, "Use either a saved account or draft credentials")
			return
		}
		var err error
		if account, err = h.adminService.GetAccount(ctx, req.AccountID); err != nil {
			response.ErrorFrom(c, err)
			return
		}
	} else {
		baseURL, apiKey := strings.TrimSpace(req.BaseURL), strings.TrimSpace(req.APIKey)
		if !gatewayprotocol.IsUpstreamBillingProbeIdentity(req.Platform, domain.AccountTypeAPIKey) || baseURL == "" || apiKey == "" {
			response.BadRequest(c, "A supported platform, base URL and API key are required")
			return
		}
		account = &domain.Account{
			Platform: req.Platform, Type: domain.AccountTypeAPIKey, ProxyID: req.ProxyID,
			Credentials: map[string]any{"base_url": baseURL, "api_key": apiKey},
		}
		if req.ProxyID != nil {
			proxy, err := h.adminService.GetProxy(ctx, *req.ProxyID)
			if err != nil {
				response.ErrorFrom(c, err)
				return
			}
			account.Proxy = proxy
		}
	}
	group, err := h.upstreamBillingProbe.PreviewGroup(ctx, account)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, group)
}
