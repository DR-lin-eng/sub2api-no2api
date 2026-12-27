package gateway

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/errorpolicy"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const OpenAIRequestFilteredReason domain.GatewayFailureReason = "openai_request_filtered"

const requestFilteredAuditComponent = "openai.request_filtered.audit"

type requestFilteredKey struct{}

// WithOpenAIRequestFilteredFailover opts in only the native HTTP Responses loop.
// Other callers of Forward must never receive an unwritten retry signal.
func WithOpenAIRequestFilteredFailover(ctx context.Context, retry bool) context.Context {
	return context.WithValue(ctx, requestFilteredKey{}, retry)
}

// OpenAIRequestFilteredHost checks both legs, including the scheduler's final
// hydrated account. A different key, port or path does not make a different host.
func (s *OpenAIGatewayService) OpenAIRequestFilteredHost(a *domain.Account) string {
	if a == nil || !a.IsPoolMode() {
		return ""
	}
	return s.requestFilteredCandidateHost(a)
}

// Scheduler projections retain base_url but can omit pool_mode. Check pool
// membership on the full account before sending, never assume it from the host.
func (s *OpenAIGatewayService) requestFilteredCandidateHost(a *domain.Account) string {
	if s == nil || s.cfg == nil || s.cfg.UsesSharedSimpleModePool() || a == nil || !a.IsOpenAIApiKey() ||
		a.IsShadow() || a.IsOpenAIPassthroughEnabled() || !a.ShouldHandleErrorCode(http.StatusBadRequest) ||
		a.IsCodexPrewarmContinuationEnabled() || a.IsExcelBPSEnabled() || a.RoutesProtocolByModel() ||
		a.IsAnthropicProtocol() || domain.ShouldForwardOpenAIResponsesViaRawChatCompletions(a) {
		return ""
	}
	u, err := url.Parse(a.GetOpenAIBaseURL())
	if err != nil || u.Hostname() == "" || u.ForceQuery || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return ""
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "" {
		return ""
	}
	for _, trusted := range s.cfg.Gateway.OpenAIRequestFilteredHosts {
		if strings.EqualFold(host, strings.TrimSpace(trusted)) {
			return host
		}
	}
	return ""
}

// Exclude only for this request, before sticky selection or slot acquisition.
// The ordinary scheduler remains responsible for model, price and capacity.
func (s *OpenAIGatewayService) PrepareOpenAIRequestFilteredRetry(ctx context.Context, groupID *int64, source string, excluded map[int64]struct{}) bool {
	accounts, err := s.ListSchedulableAccounts(ctx, groupID, domain.PlatformOpenAI)
	if err != nil {
		return false
	}
	found := false
	for i := range accounts {
		a := &accounts[i]
		if host := s.requestFilteredCandidateHost(a); host == "" || host == source {
			excluded[a.ID] = struct{}{}
		} else if _, failed := excluded[a.ID]; !failed {
			found = true
		}
	}
	return found
}

// CanForwardOpenAIRequestFilteredRetry checks the actual post-slot account.
// Legacy selection hydrates after the DB check, even without a profit gate.
// A subsequent profit refresh may also replace it. Check both snapshots by
// admission rules, not by the presence of expanded DB relations in Redis.
func (s *OpenAIGatewayService) CanForwardOpenAIRequestFilteredRetry(ctx context.Context, group *domain.Group, selected, latest *domain.Account, model string, capability domain.OpenAIEndpointCapability) bool {
	if group == nil || group.RequireOAuthOnly || selected == nil || latest == nil || latest.ID != selected.ID ||
		latest.Concurrency != selected.Concurrency || latest.GetOpenAIBaseURL() != selected.GetOpenAIBaseURL() ||
		latest.BillingRateMultiplier() != selected.BillingRateMultiplier() {
		return false
	}
	ctx = s.withOpenAIQuotaAutoPauseContext(ctx)
	if s.checkChannelPricingRestriction(ctx, &group.ID, model) {
		return false
	}
	ctx = s.withOpenAIPrivacyRequirement(ctx, &group.ID)
	privacy := group.RequirePrivacySet
	checkUpstream := s.NeedsUpstreamChannelRestrictionCheck(ctx, &group.ID)
	eligible := func(a *domain.Account) bool {
		return s.OpenAIRequestFilteredHost(a) != "" && s.OpenAIAccountMatchesSchedulingGroup(a, &group.ID) &&
			(!privacy || a.IsPrivacySet()) &&
			IsOpenAICompatibleAccountEligibleForRequest(ctx, a, domain.PlatformOpenAI, model, false, capability) &&
			!s.IsOpenAIAccountRequestRuntimeBlocked(a, model) &&
			!s.IsOpenAIProxyStreamQuarantined(ctx, a) &&
			(!checkUpstream || !s.IsUpstreamModelRestrictedByChannel(ctx, group.ID, a, model, false))
	}
	if !eligible(selected) {
		return false
	}
	if latest == selected {
		return true
	}
	if !eligible(latest) {
		return false
	}
	return selected.GetMappedModel(model) == latest.GetMappedModel(model)
}

func requestFilteredFailure() *domain.UpstreamFailoverError {
	return &domain.UpstreamFailoverError{
		StatusCode: http.StatusBadRequest, Stage: "request_compatibility",
		Scope: domain.GatewayFailureScopeRequest, Reason: OpenAIRequestFilteredReason,
	}
}

// Respect operator rules before returning an unwritten signal. Do not retain
// upstream request IDs, headers or response bodies on the retry path.
func (s *OpenAIGatewayService) requestFilteredSignal(c *gin.Context, body []byte) bool {
	if int64(len(body)) >= openAIUpstreamErrorBodyReadLimitForConfig(s.cfg) || !isOpenAIRequestFiltered(body) {
		return false
	}
	rules := errorpolicy.GetBoundErrorPassthroughService(c)
	return rules == nil || rules.MatchRule(domain.PlatformOpenAI, http.StatusBadRequest, body) == nil
}

// Positive grammar only. Arbitrary prose, including explicit moderation or
// context errors decorated with the same suffix, is not a routing signal.
var requestFilteredMessage = regexp.MustCompile(`^(请求被策略拒绝|Request filtered) \(code: request_filtered\)( \(request id: [0-9A-Za-z_-]{1,128}\))?$`)

func isOpenAIRequestFiltered(body []byte) bool {
	if !gjson.ValidBytes(body) {
		return false
	}
	root := gjson.ParseBytes(body)
	e := root.Get("error")
	if !filteredObject(root, "error") || !filteredObject(e, "code", "type", "message", "param") {
		return false
	}
	typ, code, msg := e.Get("type"), e.Get("code"), e.Get("message")
	switch typ.String() {
	case "new_api_error", "invalid_request_error", "":
	default:
		return false
	}
	if (typ.Exists() && typ.Type != gjson.String) || (msg.Exists() && msg.Type != gjson.String) {
		return false
	}
	param := e.Get("param")
	wrapped := typ.Str == "new_api_error" && requestFilteredMessage.MatchString(msg.Str)
	if param.Type != gjson.Null && (!wrapped || param.Type != gjson.String || param.Str != "") {
		return false
	}
	if code.Str == "request_rejected" {
		return wrapped
	}
	if code.Exists() && code.Str != "request_filtered" {
		return false
	}
	if requestFilteredMessage.MatchString(msg.Str) {
		return code.Exists() || typ.Str == "new_api_error"
	}
	return code.Exists() && (msg.Str == "" || msg.Str == "Request filtered" || msg.Str == "request_filtered" || msg.Str == "请求被策略拒绝")
}

// Reject duplicate keys and unknown fields rather than silently ignoring
// conflicting signals or a new form of provider-private state.
func filteredObject(v gjson.Result, fields ...string) bool {
	if !v.IsObject() {
		return false
	}
	var seen uint64
	valid := true
	v.ForEach(func(k, _ gjson.Result) bool {
		idx := slices.Index(fields, k.Str)
		if idx < 0 || idx >= 64 {
			valid = false
			return false
		}
		mask := uint64(1) << idx
		valid = seen&mask == 0
		seen |= mask
		return valid
	})
	return valid
}

// OpenAIRequestFilteredReplaySafe examines the original input, before any
// per-account stripping of encrypted reasoning, IDs or continuation fields.
func OpenAIRequestFilteredReplaySafe(c *gin.Context, body []byte) bool {
	if c == nil || c.Writer == nil || c.Request == nil || c.Writer.Written() || ops.IsResponseCommitted(c) || gatewayprotocol.GetOpsOpenAISafety(c) != nil || GetOpsCyberPolicy(c) != nil || c.Request.Context().Err() != nil {
		return false
	}
	for key := range c.Request.Header {
		key = strings.ToLower(key)
		if strings.HasPrefix(key, "x-codex-") || key == "conversation_id" || key == "session_id" || key == "session-id" || key == "conversation-id" || key == strings.ToLower(gatewayprotocol.ResponsesLiteHeader) {
			return false
		}
	}
	if !gjson.ValidBytes(body) {
		return false
	}
	req := jsonview.ParseRaw(body)
	if domain.IsImageGenerationSafetyModel(req.Get("model").Str) {
		return false
	}
	if !filteredObject(req, "model", "input", "instructions", "stream", "store", "temperature", "top_p", "max_output_tokens", "reasoning", "text", "service_tier", "prompt_cache_key") {
		return false
	}
	for _, field := range []string{"model", "instructions", "service_tier", "prompt_cache_key", "reasoning.effort", "reasoning.summary", "text.verbosity"} {
		if value := req.Get(field); value.Exists() && value.Type != gjson.String {
			return false
		}
	}
	for _, field := range []string{"temperature", "top_p", "max_output_tokens"} {
		if value := req.Get(field); value.Exists() && value.Type != gjson.Number {
			return false
		}
	}
	if stream := req.Get("stream"); stream.Exists() && stream.Type != gjson.True && stream.Type != gjson.False {
		return false
	}
	if store := req.Get("store"); store.Exists() && store.Type != gjson.False {
		return false
	}
	if reasoning := req.Get("reasoning"); reasoning.Exists() && !filteredObject(reasoning, "effort", "summary") {
		return false
	}
	if text := req.Get("text"); text.Exists() && !filteredObject(text, "verbosity") {
		return false
	}
	input := req.Get("input")
	if input.Type == gjson.String {
		return true
	}
	return filteredArray(input, func(item gjson.Result) bool {
		if !filteredObject(item, "type", "role", "content") || (item.Get("type").Exists() && item.Get("type").Str != "message") {
			return false
		}
		switch item.Get("role").Str {
		case "system", "developer", "user", "assistant":
		default:
			return false
		}
		content := item.Get("content")
		if content.Type == gjson.String {
			return true
		}
		return filteredArray(content, func(part gjson.Result) bool {
			return filteredObject(part, "type", "text") && part.Get("type").Str == "input_text" && part.Get("text").Type == gjson.String
		})
	})
}

func filteredArray(v gjson.Result, check func(gjson.Result) bool) bool {
	if !v.IsArray() {
		return false
	}
	valid := false
	v.ForEach(func(_, item gjson.Result) bool {
		valid = check(item)
		return valid
	})
	return valid
}

func filteredAttempt(ctx context.Context) (bool, bool) {
	if ctx == nil {
		return false, false
	}
	retry, enabled := ctx.Value(requestFilteredKey{}).(bool)
	return retry, enabled
}
