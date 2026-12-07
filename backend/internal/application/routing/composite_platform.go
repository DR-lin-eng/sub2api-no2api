package routing

import (
	"context"
	"slices"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// WithResolvedTargetPlatform stores the concrete provider chosen for a request
// made through a composite group.
func WithResolvedTargetPlatform(ctx context.Context, platform string) context.Context {
	platform = strings.TrimSpace(platform)
	if ctx == nil || platform == "" {
		return ctx
	}
	return context.WithValue(ctx, ctxkey.ResolvedTargetPlatform, platform)
}

// ResolvedTargetPlatformFromContext returns the concrete provider chosen for
// the current request, if one was resolved.
func ResolvedTargetPlatformFromContext(ctx context.Context) (string, bool) {
	if ctx == nil {
		return "", false
	}
	platform, ok := ctx.Value(ctxkey.ResolvedTargetPlatform).(string)
	platform = strings.TrimSpace(platform)
	if !ok || platform == "" {
		return "", false
	}
	return platform, true
}

// NormalizeCompositeCandidatePlatforms 归一化候选平台集合：去空白、去空项、
// 去重并按升序排列；输入为空时返回 nil。池集合在写入 ctx / decision 前必须
// 经过该函数，保证「稳定候选契约」:同一候选集在请求生命周期内表现一致。
func NormalizeCompositeCandidatePlatforms(platforms []string) []string {
	normalized := make([]string, 0, len(platforms))
	for _, platform := range platforms {
		platform = strings.TrimSpace(platform)
		if platform == "" {
			continue
		}
		if slices.Contains(normalized, platform) {
			continue
		}
		normalized = append(normalized, platform)
	}
	if len(normalized) == 0 {
		return nil
	}
	slices.Sort(normalized)
	return normalized
}

// WithCompositeCandidatePlatforms 在 ctx 上携带 composite 多平台候选池。输入
// 会被归一化（去重升序），存入 ctx 的是内部副本；空集合不写入。
func WithCompositeCandidatePlatforms(ctx context.Context, platforms []string) context.Context {
	if ctx == nil {
		return ctx
	}
	normalized := NormalizeCompositeCandidatePlatforms(platforms)
	if len(normalized) == 0 {
		return ctx
	}
	return context.WithValue(ctx, ctxkey.CompositeCandidatePlatforms, normalized)
}

// CompositeCandidatePlatformsFromContext 返回当前请求的候选池快照（去重升序）。
// 返回值为副本，调用方修改不会影响 ctx；未携带池时返回 nil。
func CompositeCandidatePlatformsFromContext(ctx context.Context) []string {
	if ctx == nil {
		return nil
	}
	platforms, ok := ctx.Value(ctxkey.CompositeCandidatePlatforms).([]string)
	if !ok || len(platforms) == 0 {
		return nil
	}
	return slices.Clone(platforms)
}

func withCompositeRequiredClaimStrength(ctx context.Context, strength domain.CompositeClaimStrength) context.Context {
	if strength <= domain.CompositeClaimNone {
		return ctx
	}
	return context.WithValue(ctx, ctxkey.CompositeRequiredClaimStrength, strength)
}

// WithoutCompositeRouteContext 清除请求切换到兜底/降级分组前残留的原分组 composite
// 路由与候选池上下文，避免非 composite 兜底分组误继承原分组的候选池或目标平台。
func WithoutCompositeRouteContext(ctx context.Context) context.Context {
	if ctx == nil {
		return nil
	}
	ctx = context.WithValue(ctx, ctxkey.ResolvedTargetPlatform, "")
	ctx = context.WithValue(ctx, ctxkey.ResolvedUpstreamModel, "")
	ctx = context.WithValue(ctx, ctxkey.RequestedPublicModel, "")
	ctx = context.WithValue(ctx, ctxkey.CompositeRouteSource, "")
	ctx = context.WithValue(ctx, ctxkey.CompositeRequiredClaimStrength, domain.CompositeClaimNone)
	ctx = context.WithValue(ctx, ctxkey.CompositeCandidatePlatforms, ([]string)(nil))
	ctx = context.WithValue(ctx, ctxkey.CompositePoolDeniedPlatforms, ([]string)(nil))
	return ctx
}

func WithCompositeRouteDecision(ctx context.Context, decision CompositeRouteDecision) context.Context {
	if ctx == nil || !decision.Matched {
		return ctx
	}
	ctx = context.WithValue(ctx, ctxkey.CompositeRouteEndpoint, decision.Endpoint)
	if isCompositePoolDecision(decision) {
		// pool 决策：只携带候选集合与公开模型/来源，不写 ResolvedTargetPlatform /
		// ResolvedUpstreamModel——最终平台由 selector 选定，选号/重试期间不得被
		// 单一账号平台覆盖，池请求也不改写 body 模型。
		ctx = WithCompositeCandidatePlatforms(ctx, decision.CandidatePlatforms)
		if model := strings.TrimSpace(decision.PublicModel); model != "" {
			ctx = context.WithValue(ctx, ctxkey.RequestedPublicModel, model)
		}
		if source := strings.TrimSpace(decision.Source); source != "" {
			ctx = context.WithValue(ctx, ctxkey.CompositeRouteSource, source)
		}
		return withCompositeRequiredClaimStrength(ctx, decision.RequiredClaimStrength)
	}
	ctx = WithResolvedTargetPlatform(ctx, decision.TargetPlatform)
	if model := strings.TrimSpace(decision.UpstreamModel); model != "" {
		ctx = context.WithValue(ctx, ctxkey.ResolvedUpstreamModel, model)
	}
	if model := strings.TrimSpace(decision.PublicModel); model != "" {
		ctx = context.WithValue(ctx, ctxkey.RequestedPublicModel, model)
	}
	if source := strings.TrimSpace(decision.Source); source != "" {
		ctx = context.WithValue(ctx, ctxkey.CompositeRouteSource, source)
	}
	return withCompositeRequiredClaimStrength(ctx, decision.RequiredClaimStrength)
}

// RewriteCompositeRequestModel puts a composite route's upstream model into the
// request body at modelPath. The client chose its thinking mode for the model
// it asked for, so a mode the upstream model rejects becomes the nearest mode
// it accepts. The body is returned unchanged when it cannot be rewritten.
func RewriteCompositeRequestModel(body []byte, modelPath, upstreamModel string) []byte {
	rewritten, err := sjson.SetBytes(body, modelPath, upstreamModel)
	if err != nil {
		return body
	}
	return AdaptThinkingToClaude55(rewritten, upstreamModel)
}

func ResolvedUpstreamModelFromContext(ctx context.Context) (string, bool) {
	if ctx == nil {
		return "", false
	}
	model, ok := ctx.Value(ctxkey.ResolvedUpstreamModel).(string)
	model = strings.TrimSpace(model)
	if !ok || model == "" {
		return "", false
	}
	return model, true
}

func RequestedPublicModelFromContext(ctx context.Context) (string, bool) {
	if ctx == nil {
		return "", false
	}
	model, ok := ctx.Value(ctxkey.RequestedPublicModel).(string)
	model = strings.TrimSpace(model)
	if !ok || model == "" {
		return "", false
	}
	return model, true
}

// compositeClientModel returns the public model the client asked for when a
// composite route sent a different model upstream, and fallback otherwise. The
// response reports that public name whatever model the upstream says served it.
func CompositeClientModel(ctx context.Context, fallback string) string {
	publicModel, ok := RequestedPublicModelFromContext(ctx)
	if !ok {
		return fallback
	}
	if upstreamModel, ok := ResolvedUpstreamModelFromContext(ctx); !ok || upstreamModel == publicModel {
		return fallback
	}
	return publicModel
}

// restoreCompositeClientModel reports the client's public model in an Anthropic
// response body when a composite route rewrote the model.
func RestoreCompositeClientModel(ctx context.Context, body []byte) []byte {
	clientModel := CompositeClientModel(ctx, "")
	if clientModel == "" || !gjson.GetBytes(body, "model").Exists() {
		return body
	}
	if rewritten, err := sjson.SetBytes(body, "model", clientModel); err == nil {
		return rewritten
	}
	return body
}

// CompositeWSFrameModel maps a WebSocket frame's public composite alias to the
// connection's resolved upstream model, matching HTTP where the route rewrites
// the request body before admission-to-billing processing.
func CompositeWSFrameModel(ctx context.Context, model string) string {
	publicModel, ok := RequestedPublicModelFromContext(ctx)
	if !ok || model != publicModel {
		return model
	}
	if upstreamModel, ok := ResolvedUpstreamModelFromContext(ctx); ok {
		return upstreamModel
	}
	return model
}

func CompositeRouteSourceFromContext(ctx context.Context) (string, bool) {
	if ctx == nil {
		return "", false
	}
	source, ok := ctx.Value(ctxkey.CompositeRouteSource).(string)
	source = strings.TrimSpace(source)
	if !ok || source == "" {
		return "", false
	}
	return source, true
}

// DetectModelPlatform maps common public model IDs to the concrete provider
// platform used by sub2api. It intentionally returns false for ambiguous model
// names so composite groups fail closed instead of guessing.
func DetectModelPlatform(model string) (string, bool) {
	return domain.DetectModelPlatform(model)
}

func IsConcreteRequestPlatform(platform string) bool {
	switch platform {
	case domain.PlatformAnthropic, domain.PlatformOpenAI, domain.PlatformGemini, domain.PlatformAntigravity, domain.PlatformGrok,
		domain.PlatformKimi, domain.PlatformZhipu, domain.PlatformDeepseek, domain.PlatformMiniMax, domain.PlatformOpenCodeGo, domain.PlatformCommandCode, domain.PlatformCline, domain.PlatformTypeSafe,
		domain.PlatformMultimodal:
		return true
	default:
		return false
	}
}
