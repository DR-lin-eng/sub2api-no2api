package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	approuting "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	middleware2 "github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// CodexModels serves the Codex models manifest for Codex clients.
//
// Codex CLI and the Codex desktop app refresh their model picker from
// GET {base_url}/models?client_version=... (custom provider mode) or
// GET /backend-api/codex/models (chatgpt_base_url mode). Both routes land
// here. ChatGPT manifests are proxied verbatim; custom API key manifests receive
// provider-compatibility normalization and use a short-lived, asynchronously
// revalidated cache to tolerate canceled client requests.
func (h *OpenAIGatewayHandler) CodexModels(c *gin.Context) {
	if c.Request.Context().Err() != nil {
		return
	}
	apiKey, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok || apiKey.Group == nil {
		h.errorResponse(c, http.StatusUnauthorized, "invalid_request_error", "API key group is required")
		return
	}
	if apiKey.Group.Platform != domain.PlatformAnthropic && apiKey.Group.Platform != domain.PlatformMiniMax && apiKey.Group.Platform != domain.PlatformOpenAI && apiKey.Group.Platform != domain.PlatformComposite {
		h.errorResponse(c, http.StatusNotFound, "not_found_error", "Codex models manifest is only available for Anthropic, MiniMax, OpenAI and Composite groups")
		return
	}
	if forced, ok := middleware2.GetForcePlatformFromContext(c); ok && strings.TrimSpace(forced) != "" {
		c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), ctxkey.ForcePlatform, strings.TrimSpace(forced)))
	}
	if apiKey.Group.Platform == domain.PlatformComposite {
		c.Request = c.Request.WithContext(approuting.WithResolvedTargetPlatform(c.Request.Context(), domain.PlatformOpenAI))
	}

	priorityAdmissionEnabled := metadataPriorityAdmissionEnabled(c, h.concurrencyHelper)
	if priorityAdmissionEnabled {
		authSubject, ok := middleware2.GetAuthSubjectFromContext(c)
		if !ok {
			h.errorResponse(c, http.StatusInternalServerError, "api_error", "User context not found")
			return
		}
		userRelease, err := acquireMetadataUserSlot(c, h.concurrencyHelper, authSubject)
		if err != nil {
			h.handleConcurrencyError(c, err, "user", false)
			return
		}
		if userRelease != nil {
			defer userRelease()
		}
	}

	if apiKey.Group.HasPinnedManifest() {
		servePinnedCatalog(c, h.gatewayService, apiKey.Group, true, h.maxAccountSwitches)
		return
	}
	if apiKey.Group.Platform == domain.PlatformComposite || apiKey.Group.Platform == domain.PlatformMiniMax || apiKey.Group.Platform == domain.PlatformAnthropic {
		if h.generatedClaudeCatalog(c, apiKey.Group) {
			return
		}
	}
	filter := h.gatewayService.CodexChannelModelFilter(c.Request.Context(), apiKey.Group, h.compositeResolver)
	maxAccountSwitches := h.maxAccountSwitches
	if maxAccountSwitches <= 0 {
		maxAccountSwitches = 3
	}
	var failedAccountIDs map[int64]struct{}
	switchCount := 0
	var lastUpstreamErr error

	for {
		account, err := h.gatewayService.SelectAccountForModelWithExclusions(c.Request.Context(), apiKey.GroupID, "", "", failedAccountIDs)
		if err != nil {
			if c.Request.Context().Err() != nil {
				return
			}
			if lastUpstreamErr != nil {
				if h.writeLocalCodexModelsFallback(c, apiKey.Group, lastUpstreamErr) {
					return
				}
				h.errorResponse(c, infraerrors.Code(lastUpstreamErr), "upstream_error", infraerrors.Message(lastUpstreamErr))
				return
			}
			h.errorResponse(c, http.StatusServiceUnavailable, "upstream_error", "No available OpenAI accounts")
			return
		}
		// 让 ops 错误日志携带实际选中的上游账号，便于定位失效账号（#4544）。
		setOpsSelectedAccount(c, account.ID, account.Platform)

		var accountRelease func()
		if priorityAdmissionEnabled {
			accountRelease, err = acquireMetadataAccountSlot(c, h.concurrencyHelper, h.cfg, account, h.gatewayService, apiKey.GroupID)
			if err != nil {
				if errors.Is(err, gatewaycore.ErrAccountSchedulingChanged) {
					addFailedAccountID(&failedAccountIDs, account.ID)
					continue
				}
				h.handleConcurrencyError(c, err, "account", false)
				return
			}
		}

		manifest, err := func() (*gatewaycore.CodexModelsManifest, error) {
			if accountRelease != nil {
				defer accountRelease()
			}
			if filter != nil || apiKey.Group.ModelAllowlistEnabled() || gatewaycore.CodexManifestProjectionEnabled(account) {
				return h.gatewayService.FetchCodexModelsManifest(c.Request.Context(), account, c.Query("client_version"), "")
			}
			return h.gatewayService.FetchCodexModelsManifest(c.Request.Context(), account, c.Query("client_version"), c.GetHeader("If-None-Match"))
		}()
		if err != nil {
			if c.Request.Context().Err() != nil {
				return
			}
			if gatewaycore.IsRetryableCodexModelsManifestError(err) {
				if switchCount < maxAccountSwitches {
					addFailedAccountID(&failedAccountIDs, account.ID)
					switchCount++
					lastUpstreamErr = err
					continue
				}
				if h.writeLocalCodexModelsFallback(c, apiKey.Group, err) {
					return
				}
			}
			h.errorResponse(c, infraerrors.Code(err), "upstream_error", infraerrors.Message(err))
			return
		}
		if c.Request.Context().Err() != nil {
			return
		}
		if !manifest.NotModified && gatewaycore.CodexModelsManifestIsEmpty(manifest.Body) &&
			h.writeLocalCodexModelsFallback(c, apiKey.Group, errors.New("upstream returned an empty models manifest")) {
			return
		}
		if gatewaycore.CodexManifestProjectionEnabled(account) {
			ifNoneMatch := c.GetHeader("If-None-Match")
			if filter != nil || apiKey.Group.ModelAllowlistEnabled() {
				ifNoneMatch = ""
			}
			manifest, err = gatewaycore.ProjectCodexModelsManifestForAccount(manifest, account, apiKey.Group, ifNoneMatch)
			if err != nil {
				h.errorResponse(c, http.StatusBadGateway, "upstream_error", "invalid mapped Codex models manifest")
				return
			}
		}
		// Group filters must never mutate a shared cached response's metadata.
		clientManifest := *manifest
		manifest = &clientManifest
		if manifest.NotModified {
			if manifest.ETag != "" {
				c.Header("ETag", manifest.ETag)
			}
			c.Status(http.StatusNotModified)
			return
		}
		if apiKey.Group.ModelAllowlistEnabled() {
			filtered, filterErr := filterCodexManifestByAllowlist(manifest.Body, apiKey.Group.ModelAllowlist)
			if filterErr != nil {
				h.errorResponse(c, http.StatusBadGateway, "upstream_error", "invalid Codex models manifest")
				return
			}
			manifest.Body = filtered
			manifest.ETag = ""
		}
		if filter != nil {
			projected, filterErr := gatewaycore.FilterCodexCatalog(manifest.Body, filter, c.GetHeader("If-None-Match"))
			if filterErr != nil {
				h.errorResponse(c, http.StatusBadGateway, "upstream_error", "invalid Codex models manifest")
				return
			}
			writeCatalogManifest(c, projected)
			return
		}

		if manifest.ETag != "" {
			c.Header("ETag", manifest.ETag)
		}
		c.Data(http.StatusOK, "application/json", manifest.Body)
		return
	}
}

// writeLocalCodexModelsFallback serves a locally built manifest when no upstream
// can serve /models. It returns false when the local list is empty so callers
// keep the original upstream error.
func (h *OpenAIGatewayHandler) writeLocalCodexModelsFallback(c *gin.Context, group *domain.Group, upstreamErr error) bool {
	if h == nil || h.gatewayService == nil || c.Request.Context().Err() != nil {
		return false
	}
	var groupID int64
	if group != nil {
		groupID = group.ID
	}
	reqLog := requestLogger(c, "handler.openai_gateway.codex_models", zap.Int64("group_id", groupID))
	manifest, configured, err := h.gatewayService.BuildLocalCodexModelsFallbackManifest(c.Request.Context(), group, c.GetHeader("If-None-Match"))
	if err != nil {
		reqLog.Warn("openai.codex_models_local_fallback_failed", zap.Error(err), zap.NamedError("upstream_error", upstreamErr))
		return false
	}
	if !configured || manifest == nil {
		return false
	}
	reqLog.Warn("openai.codex_models_local_fallback_served", zap.NamedError("upstream_error", upstreamErr))
	if manifest.ETag != "" {
		c.Header("ETag", manifest.ETag)
	}
	if manifest.NotModified {
		c.Status(http.StatusNotModified)
		c.Writer.WriteHeaderNow()
		return true
	}
	c.Data(http.StatusOK, "application/json", manifest.Body)
	return true
}

func filterCodexManifestByAllowlist(body []byte, allowlist domain.GroupRuntimeModelAllowlist) ([]byte, error) {
	if !allowlist.Enabled {
		return body, nil
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, err
	}
	var models []json.RawMessage
	if raw, ok := envelope["models"]; ok {
		if err := json.Unmarshal(raw, &models); err != nil {
			return nil, err
		}
	}
	filtered := models[:0]
	for _, raw := range models {
		var item struct {
			Slug string `json:"slug"`
			ID   string `json:"id"`
		}
		if err := json.Unmarshal(raw, &item); err != nil {
			return nil, err
		}
		model := strings.TrimSpace(item.Slug)
		if model == "" {
			model = strings.TrimSpace(item.ID)
		}
		if model != "" && allowlist.Allows(model) {
			filtered = append(filtered, raw)
		}
	}
	envelope["models"], _ = json.Marshal(filtered)
	return json.Marshal(envelope)
}

func servePinnedCatalog(c *gin.Context, svc *gatewaycore.OpenAIGatewayService, group *domain.Group, codex bool, switches int) {
	etag := c.GetHeader("If-None-Match")
	if c.Param("model") != "" {
		etag = ""
	}
	m, id, err := svc.FetchPinnedModels(c.Request.Context(), group, codex, c.Query("client_version"), etag, switches)
	if err != nil {
		code := http.StatusBadGateway
		if errors.Is(err, gatewaycore.ErrPinnedModelsUnavailable) {
			code = http.StatusServiceUnavailable
		}
		c.AbortWithStatusJSON(code, gin.H{"error": gin.H{"type": "upstream_error", "message": "Pinned model catalog unavailable"}})
		return
	}
	setOpsSelectedAccount(c, id, domain.PlatformOpenAI)
	if !codex && c.Param("model") != "" {
		var data struct {
			Data []json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(m.Body, &data); err != nil {
			c.AbortWithStatus(http.StatusBadGateway)
			return
		}
		writeModelsListResponse(c, data.Data)
		return
	}
	writeCatalogManifest(c, m)
}

func writeCatalogManifest(c *gin.Context, m *gatewaycore.CodexModelsManifest) {
	c.Header("ETag", m.ETag)
	if m.NotModified {
		c.Status(http.StatusNotModified)
		return
	}
	c.Data(http.StatusOK, "application/json", m.Body)
}

func (h *OpenAIGatewayHandler) generatedClaudeCatalog(c *gin.Context, group *domain.Group) bool {
	m, err := h.gatewayService.ClaudeGroupCatalog(c.Request.Context(), group, defaultModelIDsForPlatform(domain.PlatformAnthropic), c.GetHeader("If-None-Match"), h.compositeResolver)
	if err != nil {
		h.errorResponse(c, http.StatusBadGateway, "upstream_error", "Unable to build group model catalog")
		return true
	}
	if m == nil {
		return false
	}
	writeCatalogManifest(c, m)
	return true
}
