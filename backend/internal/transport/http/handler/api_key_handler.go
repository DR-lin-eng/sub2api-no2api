// Package handler provides HTTP request handlers for the application.
package handler

import (
	"context"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/idempotency"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/identity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ip"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/response"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/handler/dto"
	middleware2 "github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"

	"github.com/gin-gonic/gin"
)

// APIKeyHandler handles API key-related requests
type APIKeyHandler struct {
	apiKeyService *identity.APIKeyService
}

// NewAPIKeyHandler creates a new APIKeyHandler
func NewAPIKeyHandler(apiKeyService *identity.APIKeyService) *APIKeyHandler {
	return &APIKeyHandler{
		apiKeyService: apiKeyService,
	}
}

// CreateAPIKeyRequest represents the create API key request payload
type CreateAPIKeyRequest struct {
	Name             string                              `json:"name" binding:"required"`
	GroupID          *int64                              `json:"group_id"` // nullable
	GroupBindings    *[]identity.APIKeyGroupBindingInput `json:"group_bindings"`
	CustomKey        *string                             `json:"custom_key"`        // 可选的自定义key
	IPWhitelist      []string                            `json:"ip_whitelist"`      // IP 白名单
	IPBlacklist      []string                            `json:"ip_blacklist"`      // IP 黑名单
	Quota            *float64                            `json:"quota"`             // 配额限制 (USD)
	ConcurrencyLimit *int                                `json:"concurrency_limit"` // 最大并发数 (0 = 无限制)
	ExpiresInDays    *int                                `json:"expires_in_days"`   // 过期天数

	// Rate limit fields (0 = unlimited)
	RateLimit5h *float64 `json:"rate_limit_5h"`
	RateLimit1d *float64 `json:"rate_limit_1d"`
	RateLimit7d *float64 `json:"rate_limit_7d"`
}

// UpdateAPIKeyRequest represents the update API key request payload
type UpdateAPIKeyRequest struct {
	Name             string                              `json:"name"`
	GroupID          *int64                              `json:"group_id"`
	GroupBindings    *[]identity.APIKeyGroupBindingInput `json:"group_bindings"`
	Status           string                              `json:"status" binding:"omitempty,oneof=active inactive"`
	IPWhitelist      *[]string                           `json:"ip_whitelist"` // IP 白名单（nil 不修改，空数组清空）
	IPBlacklist      *[]string                           `json:"ip_blacklist"` // IP 黑名单（nil 不修改，空数组清空）
	Quota            *float64                            `json:"quota"`        // 配额限制 (USD), 0=无限制
	ExpiresAt        *string                             `json:"expires_at"`   // 过期时间 (ISO 8601)
	ResetQuota       *bool                               `json:"reset_quota"`  // 重置已用配额
	ConcurrencyLimit *int                                `json:"concurrency_limit"`

	// Rate limit fields (nil = no change, 0 = unlimited)
	RateLimit5h         *float64 `json:"rate_limit_5h"`
	RateLimit1d         *float64 `json:"rate_limit_1d"`
	RateLimit7d         *float64 `json:"rate_limit_7d"`
	ResetRateLimitUsage *bool    `json:"reset_rate_limit_usage"` // 重置限速用量
}

func validAPIKeyLimit(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0
}

func validateAPIKeyCreateRequest(req CreateAPIKeyRequest) error {
	if req.Quota != nil && !validAPIKeyLimit(*req.Quota) {
		return errors.New("invalid quota")
	}
	if req.RateLimit5h != nil && !validAPIKeyLimit(*req.RateLimit5h) {
		return errors.New("invalid rate_limit_5h")
	}
	if req.RateLimit1d != nil && !validAPIKeyLimit(*req.RateLimit1d) {
		return errors.New("invalid rate_limit_1d")
	}
	if req.RateLimit7d != nil && !validAPIKeyLimit(*req.RateLimit7d) {
		return errors.New("invalid rate_limit_7d")
	}
	if req.ConcurrencyLimit != nil && *req.ConcurrencyLimit < 0 {
		return errors.New("invalid concurrency_limit")
	}
	if req.ExpiresInDays != nil && *req.ExpiresInDays <= 0 {
		return errors.New("invalid expires_in_days")
	}
	return nil
}

func validateAPIKeyUpdateRequest(req UpdateAPIKeyRequest) error {
	for _, value := range []*float64{req.Quota, req.RateLimit5h, req.RateLimit1d, req.RateLimit7d} {
		if value != nil && !validAPIKeyLimit(*value) {
			return errors.New("invalid numeric limit")
		}
	}
	return nil
}

// List handles listing user's API keys with pagination
// GET /api/v1/api-keys
func (h *APIKeyHandler) List(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}

	page, pageSize := response.ParsePagination(c)
	params := pagination.PaginationParams{
		Page:      page,
		PageSize:  pageSize,
		SortBy:    c.DefaultQuery("sort_by", "created_at"),
		SortOrder: c.DefaultQuery("sort_order", "desc"),
	}

	// Parse filter parameters
	var filters domain.APIKeyListFilters
	if search := strings.TrimSpace(c.Query("search")); search != "" {
		if len(search) > 100 {
			search = search[:100]
		}
		filters.Search = search
	}
	filters.Status = c.Query("status")
	if groupIDStr := c.Query("group_id"); groupIDStr != "" {
		gid, err := strconv.ParseInt(groupIDStr, 10, 64)
		if err == nil {
			filters.GroupID = &gid
		}
	}

	keys, result, err := h.apiKeyService.List(c.Request.Context(), subject.UserID, params, filters)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	acceptLanguage := c.GetHeader("Accept-Language")
	managedKeys, managedErr := h.apiKeyService.ListManagedMediaStudioKeys(c.Request.Context(), subject.UserID, filters)
	if managedErr != nil {
		managedKeys = nil
	}

	if len(managedKeys) <= 1 {
		out := make([]dto.APIKey, 0, len(keys))
		for i := range keys {
			out = append(out, *dto.APIKeyFromService(&keys[i]).Localized(acceptLanguage))
		}
		response.Paginated(c, out, result.Total, page, pageSize)
		return
	}

	aggregated := dto.AggregateManagedMediaStudioKeys(managedKeys, acceptLanguage)
	anchorID := selectManagedAnchorID(managedKeys, params.SortBy, params.SortOrder)
	out := make([]dto.APIKey, 0, len(keys))
	emittedAggregated := false
	for i := range keys {
		if domain.IsMediaStudioAPIKeyName(keys[i].Name) {
			if !emittedAggregated && (keys[i].ID == anchorID || (anchorID == 0 && page == 1)) {
				out = append(out, *aggregated)
				emittedAggregated = true
			}
			continue
		}
		out = append(out, *dto.APIKeyFromService(&keys[i]).Localized(acceptLanguage))
	}

	adjustedTotal := result.Total - int64(len(managedKeys)-1)
	if adjustedTotal < int64(len(out)) {
		adjustedTotal = int64(len(out))
	}
	response.Paginated(c, out, adjustedTotal, page, pageSize)
}

func selectManagedAnchorID(managedKeys []domain.APIKey, sortBy, sortOrder string) int64 {
	if len(managedKeys) == 0 {
		return 0
	}
	asc := strings.EqualFold(strings.TrimSpace(sortOrder), "asc")
	anchor := managedKeys[0]
	for _, candidate := range managedKeys[1:] {
		switch strings.ToLower(strings.TrimSpace(sortBy)) {
		case "id":
			if (asc && candidate.ID < anchor.ID) || (!asc && candidate.ID > anchor.ID) {
				anchor = candidate
			}
		case "current_concurrency":
			if (asc && (candidate.CurrentConcurrency < anchor.CurrentConcurrency || (candidate.CurrentConcurrency == anchor.CurrentConcurrency && candidate.ID < anchor.ID))) ||
				(!asc && (candidate.CurrentConcurrency > anchor.CurrentConcurrency || (candidate.CurrentConcurrency == anchor.CurrentConcurrency && candidate.ID > anchor.ID))) {
				anchor = candidate
			}
		default: // created_at (default) and fallback
			if asc {
				if candidate.CreatedAt.Before(anchor.CreatedAt) || (candidate.CreatedAt.Equal(anchor.CreatedAt) && candidate.ID < anchor.ID) {
					anchor = candidate
				}
			} else {
				if candidate.CreatedAt.After(anchor.CreatedAt) || (candidate.CreatedAt.Equal(anchor.CreatedAt) && candidate.ID > anchor.ID) {
					anchor = candidate
				}
			}
		}
	}
	return anchor.ID
}

// GetClientIP returns the resolved client IP address for IP restriction helpers.
// GET /api/v1/keys/client-ip
func (h *APIKeyHandler) GetClientIP(c *gin.Context) {
	if _, ok := middleware2.GetAuthSubjectFromContext(c); !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	c.Header("Cache-Control", "private, no-store")
	response.Success(c, gin.H{"ip": strings.TrimSpace(ip.GetClientIP(c))})
}

// GetByID handles getting a single API key
// GET /api/v1/api-keys/:id
func (h *APIKeyHandler) GetByID(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}

	keyID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "Invalid key ID")
		return
	}

	key, err := h.apiKeyService.GetByID(c.Request.Context(), keyID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	// 验证所有权
	if key.UserID != subject.UserID {
		response.NotFound(c, "API key not found")
		return
	}

	response.Success(c, dto.APIKeyFromService(key).Localized(c.GetHeader("Accept-Language")))
}

// Create handles creating a new API key
// POST /api/v1/api-keys
func (h *APIKeyHandler) Create(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}

	var req CreateAPIKeyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	if err := validateAPIKeyCreateRequest(req); err != nil {
		response.BadRequest(c, "Invalid request: numeric limits must be finite and non-negative, and expires_in_days must be greater than zero")
		return
	}

	svcReq := identity.CreateAPIKeyRequest{
		Name:          req.Name,
		GroupID:       req.GroupID,
		GroupBindings: req.GroupBindings,
		CustomKey:     req.CustomKey,
		IPWhitelist:   req.IPWhitelist,
		IPBlacklist:   req.IPBlacklist,
		ExpiresInDays: req.ExpiresInDays,
	}
	if req.Quota != nil {
		svcReq.Quota = *req.Quota
	}
	if req.ConcurrencyLimit != nil {
		svcReq.ConcurrencyLimit = *req.ConcurrencyLimit
	}
	if req.RateLimit5h != nil {
		svcReq.RateLimit5h = *req.RateLimit5h
	}
	if req.RateLimit1d != nil {
		svcReq.RateLimit1d = *req.RateLimit1d
	}
	if req.RateLimit7d != nil {
		svcReq.RateLimit7d = *req.RateLimit7d
	}

	executeUserIdempotentJSON(c, "user.api_keys.create", req, idempotency.DefaultWriteIdempotencyTTL(), func(ctx context.Context) (any, error) {
		key, err := h.apiKeyService.Create(ctx, subject.UserID, svcReq)
		if err != nil {
			return nil, err
		}
		return dto.APIKeyFromService(key).Localized(c.GetHeader("Accept-Language")), nil
	})
}

// Update handles updating an API key
// PUT /api/v1/api-keys/:id
func (h *APIKeyHandler) Update(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}

	keyID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "Invalid key ID")
		return
	}

	var req UpdateAPIKeyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	if err := validateAPIKeyUpdateRequest(req); err != nil {
		response.BadRequest(c, "Invalid request: numeric limits must be finite and non-negative")
		return
	}

	svcReq := apiKeyUpdateRequestToService(req)
	// Parse expires_at if provided
	if req.ExpiresAt != nil {
		if *req.ExpiresAt == "" {
			// Empty string means clear expiration
			svcReq.ExpiresAt = nil
			svcReq.ClearExpiration = true
		} else {
			t, err := time.Parse(time.RFC3339, *req.ExpiresAt)
			if err != nil {
				response.BadRequest(c, "Invalid expires_at format: "+err.Error())
				return
			}
			svcReq.ExpiresAt = &t
		}
	}

	key, err := h.apiKeyService.Update(c.Request.Context(), keyID, subject.UserID, svcReq)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	response.Success(c, dto.APIKeyFromService(key).Localized(c.GetHeader("Accept-Language")))
}

func apiKeyUpdateRequestToService(req UpdateAPIKeyRequest) identity.UpdateAPIKeyRequest {
	svcReq := identity.UpdateAPIKeyRequest{
		IPWhitelist:         req.IPWhitelist,
		IPBlacklist:         req.IPBlacklist,
		Quota:               req.Quota,
		ResetQuota:          req.ResetQuota,
		ConcurrencyLimit:    req.ConcurrencyLimit,
		RateLimit5h:         req.RateLimit5h,
		RateLimit1d:         req.RateLimit1d,
		RateLimit7d:         req.RateLimit7d,
		ResetRateLimitUsage: req.ResetRateLimitUsage,
	}
	if req.Name != "" {
		svcReq.Name = &req.Name
	}
	svcReq.GroupID = req.GroupID
	svcReq.GroupBindings = req.GroupBindings
	if req.Status != "" {
		svcReq.Status = &req.Status
	}
	return svcReq
}

// Delete handles deleting an API key
// DELETE /api/v1/api-keys/:id
func (h *APIKeyHandler) Delete(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}

	keyID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "Invalid key ID")
		return
	}

	err = h.apiKeyService.Delete(c.Request.Context(), keyID, subject.UserID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	response.Success(c, gin.H{"message": "API key deleted successfully"})
}

// GetAvailableGroups 获取用户可以绑定的分组列表
// GET /api/v1/groups/available
func (h *APIKeyHandler) GetAvailableGroups(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}

	groups, err := h.apiKeyService.GetAvailableGroups(c.Request.Context(), subject.UserID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	out := make([]dto.Group, 0, len(groups))
	for i := range groups {
		out = append(out, *dto.GroupFromService(&groups[i]).Localized(c.GetHeader("Accept-Language")))
	}
	response.Success(c, out)
}

// GetUserGroupRates 获取当前用户的专属分组倍率配置
// GET /api/v1/groups/rates
func (h *APIKeyHandler) GetUserGroupRates(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}

	rates, err := h.apiKeyService.GetUserGroupRates(c.Request.Context(), subject.UserID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	response.Success(c, rates)
}

// GetAuthenticatedAPIKeyGroups returns all group metadata and effective rate
// multipliers visible to the API key owner's user account.
// GET /v1/api-key-groups
func (h *APIKeyHandler) GetAuthenticatedAPIKeyGroups(c *gin.Context) {
	if h == nil || h.apiKeyService == nil {
		response.InternalError(c, "API key service not available")
		return
	}

	apiKey, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok {
		response.Unauthorized(c, "API key not authenticated")
		return
	}

	groups, err := h.apiKeyService.GetAuthenticatedAPIKeyGroups(c.Request.Context(), apiKey)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	response.Success(c, groups)
}
