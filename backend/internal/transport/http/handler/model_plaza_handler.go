package handler

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/identity"
	appmodelhealth "github.com/DR-lin-eng/sub2api-no2api/internal/application/modelhealth"
	approuting "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/response"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"

	"github.com/gin-gonic/gin"
)

// ModelPlazaHandler 处理「模型广场」查询。
//
// 广场路由挂 OptionalJWT 中间件：匿名可访问（除非 require_auth 开启），带 token 则
// 识别用户。可见性规则（橱窗语义，与「可用渠道」的可绑定语义不同）：
//   - 匿名：仅非专属分组（订阅型照常展示）；
//   - 登录：专属分组需要显式授权或有效订阅，限制公开分组的用户也按授权裁剪公开分组。
type ModelPlazaHandler struct {
	channelService *approuting.ChannelService
	gatewayService *gatewaycore.GatewayService
	apiKeyService  *identity.APIKeyService
	settingService *appsettings.SettingService
	healthService  *appmodelhealth.ModelPlazaHealthService
}

// NewModelPlazaHandler 创建模型广场 handler。
func NewModelPlazaHandler(
	channelService *approuting.ChannelService,
	gatewayService *gatewaycore.GatewayService,
	apiKeyService *identity.APIKeyService,
	settingService *appsettings.SettingService,
	healthService *appmodelhealth.ModelPlazaHealthService,
) *ModelPlazaHandler {
	return &ModelPlazaHandler{
		channelService: channelService,
		gatewayService: gatewayService,
		apiKeyService:  apiKeyService,
		settingService: settingService,
		healthService:  healthService,
	}
}

// modelPlazaOfficialPricing LiteLLM 官方参考价（USD per token）。
type modelPlazaOfficialPricing struct {
	InputPrice        *float64 `json:"input_price"`
	OutputPrice       *float64 `json:"output_price"`
	CacheWritePrice   *float64 `json:"cache_write_price"`
	CacheWrite1hPrice *float64 `json:"cache_write_1h_price,omitempty"`
	CacheReadPrice    *float64 `json:"cache_read_price"`
	Currency          string   `json:"currency,omitempty"`
}

// modelPlazaCapabilities 模型能力元信息（compact=1 时在顶层按模型名去重返回）。
type modelPlazaCapabilities struct {
	Mode                  string `json:"mode,omitempty"`
	SupportsPromptCaching bool   `json:"supports_prompt_caching,omitempty"`
	LongContextThreshold  int    `json:"long_context_threshold,omitempty"`
	SupportsVision        bool   `json:"supports_vision,omitempty"`
	SupportsReasoning     bool   `json:"supports_reasoning,omitempty"`
}

// modelPlazaModel 广场模型条目：渠道定价（白名单形态）+ 官方参考价。
type modelPlazaModel struct {
	Name            string                     `json:"name"`
	Platform        string                     `json:"platform"`
	SupportsVideo   bool                       `json:"supports_video,omitempty"`
	Pricing         *userSupportedModelPricing `json:"pricing"`
	OfficialPricing *modelPlazaOfficialPricing `json:"official_pricing"`
	Currency        string                     `json:"currency,omitempty"`
}

// compactModelPlazaModel 紧凑模式的模型条目：省略重复的 official_pricing，
// 由顶层 official_catalog 按 lowercase(name) O(1) 查表还原。
type compactModelPlazaModel struct {
	Name          string                     `json:"name"`
	Platform      string                     `json:"platform"`
	SupportsVideo bool                       `json:"supports_video,omitempty"`
	Pricing       *userSupportedModelPricing `json:"pricing"`
	Currency      string                     `json:"currency,omitempty"`
}

// modelPlazaGroup 广场分组条目（白名单字段）。
type modelPlazaGroup struct {
	ID                   int64             `json:"id"`
	Name                 string            `json:"name"`
	Description          string            `json:"description"`
	Platform             string            `json:"platform"`
	SubscriptionType     string            `json:"subscription_type"`
	RateMultiplier       float64           `json:"rate_multiplier"`
	SortOrder            int               `json:"sort_order,omitempty"`
	UserRateMultiplier   *float64          `json:"user_rate_multiplier,omitempty"`
	PeakRateEnabled      bool              `json:"peak_rate_enabled"`
	PeakStart            string            `json:"peak_start"`
	PeakEnd              string            `json:"peak_end"`
	PeakRateMultiplier   float64           `json:"peak_rate_multiplier"`
	IsExclusive          bool              `json:"is_exclusive"`
	ImageRateIndependent bool              `json:"image_rate_independent"`
	ImageRateMultiplier  float64           `json:"image_rate_multiplier"`
	VideoRateIndependent bool              `json:"video_rate_independent"`
	VideoRateMultiplier  float64           `json:"video_rate_multiplier"`
	Models               []modelPlazaModel `json:"models"`
}

// compactModelPlazaGroup 紧凑模式分组条目。
type compactModelPlazaGroup struct {
	ID                   int64                    `json:"id"`
	Name                 string                   `json:"name"`
	Description          string                   `json:"description"`
	Platform             string                   `json:"platform"`
	SubscriptionType     string                   `json:"subscription_type"`
	RateMultiplier       float64                  `json:"rate_multiplier"`
	SortOrder            int                      `json:"sort_order,omitempty"`
	UserRateMultiplier   *float64                 `json:"user_rate_multiplier,omitempty"`
	PeakRateEnabled      bool                     `json:"peak_rate_enabled"`
	PeakStart            string                   `json:"peak_start"`
	PeakEnd              string                   `json:"peak_end"`
	PeakRateMultiplier   float64                  `json:"peak_rate_multiplier"`
	IsExclusive          bool                     `json:"is_exclusive"`
	ImageRateIndependent bool                     `json:"image_rate_independent"`
	ImageRateMultiplier  float64                  `json:"image_rate_multiplier"`
	VideoRateIndependent bool                     `json:"video_rate_independent"`
	VideoRateMultiplier  float64                  `json:"video_rate_multiplier"`
	Models               []compactModelPlazaModel `json:"models"`
}

// modelPlazaResponse 广场页响应（默认全量兼容形态）。
type modelPlazaResponse struct {
	Description   string            `json:"description"`
	Groups        []modelPlazaGroup `json:"groups"`
	HealthEnabled bool              `json:"health_enabled,omitempty"`
}

// compactModelPlazaResponse 广场页紧凑响应（?compact=1），通过顶层字典消除
// 同名模型官方参考价与能力元信息在多分组下的重复序列化。
type compactModelPlazaResponse struct {
	Description       string                                `json:"description"`
	OfficialCatalog   map[string]*modelPlazaOfficialPricing `json:"official_catalog"`
	ModelCapabilities map[string]*modelPlazaCapabilities    `json:"model_capabilities,omitempty"`
	Groups            []compactModelPlazaGroup              `json:"groups"`
	HealthEnabled     bool                                  `json:"health_enabled,omitempty"`
}

// Get 返回模型广场数据。
// GET /api/v1/model-plaza
func (h *ModelPlazaHandler) Get(c *gin.Context) {
	if h.settingService == nil {
		response.NotFound(c, "Model plaza is not enabled")
		return
	}
	rt := h.settingService.GetModelPlazaRuntime(c.Request.Context())
	if !rt.Enabled {
		response.NotFound(c, "Model plaza is not enabled")
		return
	}

	subject, authed := middleware.GetAuthSubjectFromContext(c)
	if rt.RequireAuth && !authed {
		response.Unauthorized(c, "Authentication required")
		return
	}

	visible, err := h.listVisibleGroups(c.Request.Context(), rt, subject.UserID, authed)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	var userRates map[int64]float64
	if authed {
		userRates, err = h.apiKeyService.GetUserGroupRates(c.Request.Context(), subject.UserID)
		if err != nil {
			slog.Warn("model_plaza_user_rates_failed", "error", err, "user_id", subject.UserID)
			userRates = nil
		}
	}

	acceptLang := c.GetHeader("Accept-Language")
	compact := isCompactPlazaQuery(c.Query("compact"))

	healthEnabled := h.healthService.Enabled(c.Request.Context())
	var payload any
	if compact {
		compactResponse := buildCompactModelPlazaResponse(rt.Description, visible, userRates, acceptLang)
		compactResponse.HealthEnabled = healthEnabled
		payload = compactResponse
	} else {
		payload = modelPlazaResponse{
			Description:   rt.Description,
			Groups:        toLocalizedModelPlazaGroups(visible, userRates, acceptLang),
			HealthEnabled: healthEnabled,
		}
	}

	c.Writer.Header().Add("Vary", "Accept-Language")
	c.Writer.Header().Add("Vary", "Authorization")

	if authed {
		// 登录态包含专属分组与个人倍率，严禁公共/CDN 缓存。
		c.Header("Cache-Control", "private, no-store")
		response.Success(c, payload)
		return
	}

	// 匿名请求：输出 ETag 与短时公共缓存头，支持 304 Not Modified。
	body, err := json.Marshal(response.Response{
		Code:    0,
		Message: "success",
		Data:    payload,
	})
	if err != nil {
		response.Success(c, payload)
		return
	}
	sum := sha256.Sum256(body)
	etag := fmt.Sprintf("\"%x\"", sum[:16])
	c.Header("ETag", etag)
	c.Header("Cache-Control", "public, max-age=30, stale-while-revalidate=60")
	if etagMatches(c.GetHeader("If-None-Match"), etag) {
		c.Status(http.StatusNotModified)
		return
	}
	c.Data(http.StatusOK, "application/json; charset=utf-8", body)
}

// GetHealth 返回模型广场各可见分组/模型的被动监控健康度与性能快照。
// GET /api/v1/model-plaza/health
func (h *ModelPlazaHandler) GetHealth(c *gin.Context) {
	c.Writer.Header().Add("Vary", "Authorization")
	c.Header("Cache-Control", "private, no-store")
	ctx := c.Request.Context()
	if h.settingService == nil || !h.healthService.Enabled(ctx) {
		response.NotFound(c, "Model plaza health is not enabled")
		return
	}

	rt := h.settingService.GetModelPlazaRuntime(ctx)
	if !rt.Enabled {
		response.NotFound(c, "Model plaza is not enabled")
		return
	}
	subject, authed := middleware.GetAuthSubjectFromContext(c)
	if rt.RequireAuth && !authed {
		response.Unauthorized(c, "Authentication required")
		return
	}

	snap := h.healthService.GetSnapshot(ctx)
	if snap == nil || len(snap.Groups) == 0 {
		c.Header("Cache-Control", "private, max-age=30")
		response.Success(c, appmodelhealth.FilterPlazaHealthSnapshot(snap, nil))
		return
	}
	visible, err := h.listVisibleGroups(ctx, rt, subject.UserID, authed)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	c.Header("Cache-Control", "private, max-age=30")
	response.Success(c, appmodelhealth.FilterPlazaHealthSnapshot(snap, visible))
}

func (h *ModelPlazaHandler) listVisibleGroups(ctx context.Context, rt appsettings.ModelPlazaRuntime, userID int64, authed bool) ([]approuting.PlazaGroup, error) {
	groups, err := h.channelService.ListPlazaGroups(ctx, approuting.PlazaListOptions{
		AutoPublicModels: rt.AutoPublicModels,
		ModelSource:      h.gatewayService,
	})
	if err != nil {
		return nil, err
	}
	if !authed {
		return filterPlazaVisibleGroups(groups, nil), nil
	}
	allowed, restrictPublic, err := h.apiKeyService.GetUserGroupVisibility(ctx, userID)
	if err != nil {
		return nil, err
	}
	visible := filterPlazaVisibleGroups(groups, allowed)
	if restrictPublic {
		visible = filterRestrictedPublicPlazaGroups(visible, allowed)
	}
	return visible, nil
}

func isCompactPlazaQuery(raw string) bool {
	v := strings.TrimSpace(strings.ToLower(raw))
	return v == "1" || v == "true"
}

func etagMatches(ifNoneMatch, etag string) bool {
	if strings.TrimSpace(ifNoneMatch) == "" {
		return false
	}
	for _, candidate := range strings.Split(ifNoneMatch, ",") {
		tag := strings.TrimSpace(candidate)
		if tag == "*" || tag == etag || strings.TrimPrefix(tag, "W/") == etag {
			return true
		}
	}
	return false
}

// filterPlazaVisibleGroups 按登录态裁剪分组可见性。
// allowedExclusive == nil 表示匿名（仅非专属）；非 nil 表示登录（非专属 + 授权专属）。
func filterPlazaVisibleGroups(
	groups []approuting.PlazaGroup,
	allowedExclusive map[int64]struct{},
) []approuting.PlazaGroup {
	visible := make([]approuting.PlazaGroup, 0, len(groups))
	for _, g := range groups {
		if g.IsExclusive {
			if allowedExclusive == nil {
				continue
			}
			if _, ok := allowedExclusive[g.ID]; !ok {
				continue
			}
		}
		visible = append(visible, g)
	}
	return visible
}

// filterRestrictedPublicPlazaGroups 对开启公开分组限制的用户，隐藏未授权的公开分组，
// 避免广场展示用户实际无法绑定的分组。
func filterRestrictedPublicPlazaGroups(groups []approuting.PlazaGroup, allowed map[int64]struct{}) []approuting.PlazaGroup {
	visible := make([]approuting.PlazaGroup, 0, len(groups))
	for _, g := range groups {
		if _, ok := allowed[g.ID]; g.IsExclusive || ok {
			visible = append(visible, g)
		}
	}
	return visible
}

func buildCompactModelPlazaResponse(
	description string,
	visible []approuting.PlazaGroup,
	userRates map[int64]float64,
	acceptLanguage string,
) compactModelPlazaResponse {
	officialCatalog := make(map[string]*modelPlazaOfficialPricing)
	capabilities := make(map[string]*modelPlazaCapabilities)
	groups := make([]compactModelPlazaGroup, 0, len(visible))

	for i := range visible {
		g := &visible[i]
		models := make([]compactModelPlazaModel, 0, len(g.Models))
		for j := range g.Models {
			m := &g.Models[j]
			key := strings.ToLower(strings.TrimSpace(m.Name))
			if key != "" {
				if m.OfficialPricing != nil {
					if _, exists := officialCatalog[key]; !exists {
						officialCatalog[key] = toModelPlazaOfficialPricing(m.OfficialPricing)
					}
				}
				if m.Capabilities != nil {
					if _, exists := capabilities[key]; !exists {
						capabilities[key] = toModelPlazaCapabilities(m.Capabilities)
					}
				}
			}
			models = append(models, compactModelPlazaModel{
				Name:          m.Name,
				Platform:      m.Platform,
				SupportsVideo: m.SupportsVideo,
				Pricing:       toUserPricing(m.Pricing),
				Currency:      m.Currency,
			})
		}

		name, desc := g.I18n.Localize(acceptLanguage, g.Name, g.Description)
		dto := compactModelPlazaGroup{
			ID:                   g.ID,
			Name:                 name,
			Description:          desc,
			Platform:             g.Platform,
			SubscriptionType:     g.SubscriptionType,
			RateMultiplier:       g.RateMultiplier,
			SortOrder:            g.SortOrder,
			PeakRateEnabled:      g.PeakRateEnabled,
			PeakStart:            g.PeakStart,
			PeakEnd:              g.PeakEnd,
			PeakRateMultiplier:   g.PeakRateMultiplier,
			IsExclusive:          g.IsExclusive,
			ImageRateIndependent: g.ImageRateIndependent,
			ImageRateMultiplier:  g.ImageRateMultiplier,
			VideoRateIndependent: g.VideoRateIndependent,
			VideoRateMultiplier:  g.VideoRateMultiplier,
			Models:               models,
		}
		if rate, ok := userRates[g.ID]; ok {
			dto.UserRateMultiplier = &rate
		}
		groups = append(groups, dto)
	}

	resp := compactModelPlazaResponse{
		Description:     description,
		OfficialCatalog: officialCatalog,
		Groups:          groups,
	}
	if len(capabilities) > 0 {
		resp.ModelCapabilities = capabilities
	}
	return resp
}

func toModelPlazaCapabilities(c *approuting.PlazaModelCapabilities) *modelPlazaCapabilities {
	if c == nil {
		return nil
	}
	return &modelPlazaCapabilities{
		Mode:                  c.Mode,
		SupportsPromptCaching: c.SupportsPromptCaching,
		LongContextThreshold:  c.LongContextThreshold,
		SupportsVision:        c.SupportsVision,
		SupportsReasoning:     c.SupportsReasoning,
	}
}

// toLocalizedModelPlazaGroups 转换可见分组，并把名称与描述换成请求首选语言的版本。
func toLocalizedModelPlazaGroups(visible []approuting.PlazaGroup, userRates map[int64]float64, acceptLanguage string) []modelPlazaGroup {
	out := make([]modelPlazaGroup, 0, len(visible))
	for i := range visible {
		group := toModelPlazaGroupDTO(&visible[i], userRates)
		group.Name, group.Description = visible[i].I18n.Localize(acceptLanguage, group.Name, group.Description)
		out = append(out, group)
	}
	return out
}

// toModelPlazaGroupDTO 将 service 层广场分组映射为白名单 DTO,并合并用户专属倍率。
func toModelPlazaGroupDTO(g *approuting.PlazaGroup, userRates map[int64]float64) modelPlazaGroup {
	models := make([]modelPlazaModel, 0, len(g.Models))
	for i := range g.Models {
		m := &g.Models[i]
		models = append(models, modelPlazaModel{
			Name:            m.Name,
			Platform:        m.Platform,
			SupportsVideo:   m.SupportsVideo,
			Pricing:         toUserPricing(m.Pricing),
			OfficialPricing: toModelPlazaOfficialPricing(m.OfficialPricing),
			Currency:        m.Currency,
		})
	}
	dto := modelPlazaGroup{
		ID:                   g.ID,
		Name:                 g.Name,
		Description:          g.Description,
		Platform:             g.Platform,
		SubscriptionType:     g.SubscriptionType,
		RateMultiplier:       g.RateMultiplier,
		SortOrder:            g.SortOrder,
		PeakRateEnabled:      g.PeakRateEnabled,
		PeakStart:            g.PeakStart,
		PeakEnd:              g.PeakEnd,
		PeakRateMultiplier:   g.PeakRateMultiplier,
		IsExclusive:          g.IsExclusive,
		ImageRateIndependent: g.ImageRateIndependent,
		ImageRateMultiplier:  g.ImageRateMultiplier,
		VideoRateIndependent: g.VideoRateIndependent,
		VideoRateMultiplier:  g.VideoRateMultiplier,
		Models:               models,
	}
	if rate, ok := userRates[g.ID]; ok {
		dto.UserRateMultiplier = &rate
	}
	return dto
}

// toModelPlazaOfficialPricing 转换官方参考价；nil 透传（前端显示 "-"）。
func toModelPlazaOfficialPricing(p *approuting.PlazaOfficialPricing) *modelPlazaOfficialPricing {
	if p == nil {
		return nil
	}
	return &modelPlazaOfficialPricing{
		InputPrice:        p.InputPrice,
		OutputPrice:       p.OutputPrice,
		CacheWritePrice:   p.CacheWritePrice,
		CacheWrite1hPrice: p.CacheWrite1hPrice,
		CacheReadPrice:    p.CacheReadPrice,
		Currency:          p.Currency,
	}
}
