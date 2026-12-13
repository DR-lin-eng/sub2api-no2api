package middleware

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain/adminaccess"
	"github.com/gin-gonic/gin"
)

// AdminResourceScopeResolver resolves the ownership facts of accounts and
// groups for resource-restricted admin API keys.
type AdminResourceScopeResolver interface {
	AccountScopes(ctx context.Context, ids []int64) (map[int64]adminaccess.Account, error)
	GroupPlatform(ctx context.Context, id int64) (string, error)
}

const (
	adminScopeBodyLimit  = 8 << 20
	adminScopeBatchLimit = 2000
	adminAPIPrefix       = "/api/v1/admin"
)

type adminScopeRouteKind uint8

const (
	// The zero value marks an unregistered route, which is denied.
	_ adminScopeRouteKind = iota
	// The repository filters the result set with the policy on the context.
	adminScopeAccountList
	adminScopeAccountByID
	adminScopeAccountCreate
	adminScopeAccountUpdate
	adminScopeAccountBatch
	adminScopeAccountBulkUpdate
	adminScopeGroupList
	adminScopeGroupByID
)

// adminScopeCatalog lists every route a resource-restricted key may call.
// Routes that are absent are denied, so new routes fail closed. Aggregates,
// provider-wide settings, imports and exports are intentionally not listed.
var adminScopeCatalog = map[string]adminScopeRouteKind{
	"GET /accounts":                adminScopeAccountList,
	"GET /accounts/status-summary": adminScopeAccountList,
	"POST /accounts":               adminScopeAccountCreate,

	"GET /accounts/:id":                                 adminScopeAccountByID,
	"PUT /accounts/:id":                                 adminScopeAccountUpdate,
	"DELETE /accounts/:id":                              adminScopeAccountByID,
	"GET /accounts/:id/claude/reset-credits":            adminScopeAccountByID,
	"POST /accounts/:id/claude/reset-credits/redeem":    adminScopeAccountByID,
	"GET /accounts/:id/grok-media-eligibility":          adminScopeAccountByID,
	"PUT /accounts/:id/grok-media-eligibility":          adminScopeAccountByID,
	"PUT /accounts/:id/upstream-billing-probe":          adminScopeAccountByID,
	"POST /accounts/:id/upstream-billing-probe":         adminScopeAccountByID,
	"POST /accounts/:id/upstream-quota/query":           adminScopeAccountByID,
	"POST /accounts/:id/cn-provider/quota":              adminScopeAccountByID,
	"POST /accounts/:id/cn-provider/balance":            adminScopeAccountByID,
	"GET /accounts/:id/ollama-cloud-usage":              adminScopeAccountByID,
	"PUT /accounts/:id/ollama-cloud-usage/session":      adminScopeAccountByID,
	"DELETE /accounts/:id/ollama-cloud-usage/session":   adminScopeAccountByID,
	"PUT /accounts/:id/ollama-cloud-usage/auto-refresh": adminScopeAccountByID,
	"POST /accounts/:id/ollama-cloud-usage/refresh":     adminScopeAccountByID,
	"POST /accounts/:id/test":                           adminScopeAccountByID,
	"POST /accounts/:id/cpa/test":                       adminScopeAccountByID,
	"POST /accounts/:id/cpa/sync":                       adminScopeAccountByID,
	"POST /accounts/:id/recover-state":                  adminScopeAccountByID,
	"POST /accounts/:id/refresh":                        adminScopeAccountByID,
	"POST /accounts/:id/apply-oauth-credentials":        adminScopeAccountByID,
	"POST /accounts/:id/set-privacy":                    adminScopeAccountByID,
	"POST /accounts/:id/refresh-tier":                   adminScopeAccountByID,
	"GET /accounts/:id/stats":                           adminScopeAccountByID,
	"POST /accounts/:id/clear-error":                    adminScopeAccountByID,
	"POST /accounts/:id/revert-proxy-fallback":          adminScopeAccountByID,
	"GET /accounts/:id/usage":                           adminScopeAccountByID,
	"GET /accounts/:id/today-stats":                     adminScopeAccountByID,
	"POST /accounts/:id/clear-rate-limit":               adminScopeAccountByID,
	"POST /accounts/:id/reset-quota":                    adminScopeAccountByID,
	"GET /accounts/:id/temp-unschedulable":              adminScopeAccountByID,
	"DELETE /accounts/:id/temp-unschedulable":           adminScopeAccountByID,
	"POST /accounts/:id/schedulable":                    adminScopeAccountByID,
	"GET /accounts/:id/models":                          adminScopeAccountByID,
	"POST /accounts/:id/models/sync-upstream":           adminScopeAccountByID,

	"POST /accounts/summaries/batch":              adminScopeAccountBatch,
	"POST /accounts/today-stats/batch":            adminScopeAccountBatch,
	"POST /accounts/upstream-billing-probe/batch": adminScopeAccountBatch,
	"POST /accounts/models/sync-upstream-batch":   adminScopeAccountBatch,
	"POST /accounts/batch-update-credentials":     adminScopeAccountBatch,
	"POST /accounts/batch-refresh-tier":           adminScopeAccountBatch,
	"POST /accounts/batch-delete":                 adminScopeAccountBatch,
	"POST /accounts/batch-clear-error":            adminScopeAccountBatch,
	"POST /accounts/batch-refresh":                adminScopeAccountBatch,
	"POST /accounts/bulk-update":                  adminScopeAccountBulkUpdate,

	"GET /groups":                            adminScopeGroupList,
	"GET /groups/all":                        adminScopeGroupList,
	"GET /groups/:id":                        adminScopeGroupByID,
	"GET /groups/:id/models-list-candidates": adminScopeGroupByID,
}

// adminScopeGlobalFamilies are admin areas without account or group data. A
// restricted key reaches them only with the exact family scope; the umbrella
// admin.read/admin.write scopes do not apply.
var adminScopeGlobalFamilies = []string{"/users", "/settings", "/backups", "/system", "/audit"}

func adminScopeRouteKey(c *gin.Context) (string, bool) {
	fullPath := c.FullPath()
	if !strings.HasPrefix(fullPath, adminAPIPrefix) {
		return "", false
	}
	method := c.Request.Method
	if method == http.MethodHead {
		method = http.MethodGet
	}
	return method + " " + strings.TrimPrefix(fullPath, adminAPIPrefix), true
}

// enforceAdminKeyResourceScope applies the key's resource policy. It runs
// after the operation scope check and never widens what that check allowed.
func enforceAdminKeyResourceScope(c *gin.Context, key *appsettings.AdminAPIKey, resolver AdminResourceScopeResolver) bool {
	if !key.ResourceRestricted() {
		return true
	}
	deny := func() bool {
		AbortWithError(c, http.StatusForbidden, "ADMIN_API_KEY_RESOURCE_SCOPE", "Admin API key resource policy does not cover this operation")
		return false
	}
	routeKey, ok := adminScopeRouteKey(c)
	if !ok {
		return deny()
	}
	kind, catalogued := adminScopeCatalog[routeKey]
	if !catalogued {
		_, relative, _ := strings.Cut(routeKey, " ")
		for _, family := range adminScopeGlobalFamilies {
			if relative == family || strings.HasPrefix(relative, family+"/") {
				if slices.Contains(key.Scopes, adminAPIKeyRequiredScope(c.Request.Method, c.Request.URL.Path)) {
					return true
				}
				break
			}
		}
		return deny()
	}
	if resolver == nil {
		AbortWithError(c, http.StatusServiceUnavailable, "ADMIN_API_KEY_RESOURCE_SCOPE_UNAVAILABLE", "Resource policy cannot be evaluated")
		return false
	}
	policy := key.ResourcePolicy
	ctx := c.Request.Context()
	allowed := false
	var err error
	switch kind {
	case adminScopeAccountList, adminScopeGroupList:
		allowed = true
	case adminScopeAccountByID:
		_, allowed, err = adminScopeAccountParam(ctx, c, policy, resolver)
	case adminScopeAccountUpdate:
		allowed, err = adminScopeAccountUpdateAllowed(ctx, c, policy, resolver)
	case adminScopeAccountCreate:
		var body struct {
			Platform string  `json:"platform"`
			Type     string  `json:"type"`
			GroupIDs []int64 `json:"group_ids"`
		}
		if adminScopeBody(c, &body) {
			allowed = policy.AllowsPlacement(body.Type, body.Platform, body.GroupIDs)
		}
	case adminScopeAccountBatch, adminScopeAccountBulkUpdate:
		allowed, err = adminScopeBatchAllowed(ctx, c, policy, resolver, kind == adminScopeAccountBulkUpdate)
	case adminScopeGroupByID:
		id, parseErr := strconv.ParseInt(c.Param("id"), 10, 64)
		if parseErr == nil && id > 0 {
			var platform string
			if platform, err = resolver.GroupPlatform(ctx, id); err == nil {
				allowed = policy.AllowsGroup(id, platform)
			}
		}
	}
	// Lookup failures, including "not found", are reported as a denial so a
	// restricted key cannot probe which resource IDs exist.
	if err != nil || !allowed {
		return deny()
	}
	c.Request = c.Request.WithContext(adminaccess.WithPolicy(ctx, policy))
	return true
}

func adminScopeAccountParam(ctx context.Context, c *gin.Context, policy *adminaccess.Policy, resolver AdminResourceScopeResolver) (adminaccess.Account, bool, error) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		return adminaccess.Account{}, false, nil
	}
	accounts, err := resolver.AccountScopes(ctx, []int64{id})
	if err != nil {
		return adminaccess.Account{}, false, err
	}
	account, ok := accounts[id]
	return account, ok && policy.AllowsAccount(account), nil
}

func adminScopeAccountUpdateAllowed(ctx context.Context, c *gin.Context, policy *adminaccess.Policy, resolver AdminResourceScopeResolver) (bool, error) {
	account, allowed, err := adminScopeAccountParam(ctx, c, policy, resolver)
	if err != nil || !allowed {
		return false, err
	}
	var body struct {
		Type     *string  `json:"type"`
		GroupIDs *[]int64 `json:"group_ids"`
	}
	if !adminScopeBody(c, &body) {
		return false, nil
	}
	if body.Type == nil && body.GroupIDs == nil {
		return true, nil
	}
	// The account must still be inside one rule after the change.
	accountType, groupIDs := account.Type, account.GroupIDs
	if body.Type != nil && *body.Type != "" {
		accountType = *body.Type
	}
	if body.GroupIDs != nil {
		groupIDs = *body.GroupIDs
	}
	return policy.AllowsPlacement(accountType, account.Platform, groupIDs), nil
}

// adminScopeBatchAllowed validates every requested account before the handler
// runs, so a mixed batch fails as a whole instead of partially executing.
func adminScopeBatchAllowed(ctx context.Context, c *gin.Context, policy *adminaccess.Policy, resolver AdminResourceScopeResolver, bulkUpdate bool) (bool, error) {
	var body struct {
		AccountIDs []int64          `json:"account_ids"`
		GroupIDs   *json.RawMessage `json:"group_ids"`
	}
	if !adminScopeBody(c, &body) {
		return false, nil
	}
	if bulkUpdate {
		// Regrouping many accounts cannot be proven to stay inside one rule.
		if body.GroupIDs != nil {
			return false, nil
		}
		// A filter-targeted update is narrowed by the policy-aware repository query.
		if len(body.AccountIDs) == 0 {
			return true, nil
		}
	}
	if len(body.AccountIDs) == 0 || len(body.AccountIDs) > adminScopeBatchLimit {
		return false, nil
	}
	ids := slices.Clone(body.AccountIDs)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	accounts, err := resolver.AccountScopes(ctx, ids)
	if err != nil {
		return false, err
	}
	for _, id := range ids {
		account, ok := accounts[id]
		if !ok || !policy.AllowsAccount(account) {
			return false, nil
		}
	}
	return true, nil
}

// adminScopeBody decodes a bounded copy of the JSON body and restores it for
// the handler. An unreadable or oversized body is treated as a denial.
func adminScopeBody(c *gin.Context, out any) bool {
	if c.Request.Body == nil {
		return false
	}
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, adminScopeBodyLimit+1))
	_ = c.Request.Body.Close()
	c.Request.Body = io.NopCloser(bytes.NewReader(raw))
	if err != nil || len(raw) > adminScopeBodyLimit {
		return false
	}
	return json.Unmarshal(raw, out) == nil
}

// AdminKeyResourceCatalogRoutes returns the routes reachable by a
// resource-restricted key, for route coverage checks.
func AdminKeyResourceCatalogRoutes() map[string]bool {
	out := make(map[string]bool, len(adminScopeCatalog))
	for key := range adminScopeCatalog {
		out[key] = true
	}
	return out
}
