package gateway

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const ReasoningEffortMappingDeny = "deny"

type rawRequestedReasoningEffortContextKey struct{}

func normalizeReasoningEffortMappingSource(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), "none") {
		return "none"
	}
	return domain.NormalizeMaxReasoningEffort(raw)
}

// ReasoningEffortMappingDeniedError is returned when a group mapping target is
// set to deny the explicit reasoning effort on the request.
type ReasoningEffortMappingDeniedError struct {
	Requested string
}

func (e *ReasoningEffortMappingDeniedError) Error() string {
	if e == nil {
		return "reasoning effort is denied by this group's mapping policy"
	}
	requested := strings.TrimSpace(e.Requested)
	if requested == "" {
		return "reasoning effort is denied by this group's mapping policy"
	}
	return fmt.Sprintf("reasoning effort %q is denied by this group's mapping policy", requested)
}

// Diagnostics retain the original spelling only in this request. Usage stores
// a canonical scalar only if the actual outbound effort changed.
func WithRawRequestedReasoningEffort(ctx context.Context, body []byte) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Value(rawRequestedReasoningEffortContextKey{}) != nil || (!bytes.Contains(body, []byte("effort")) && !bytes.Contains(body, []byte("\\u00"))) {
		return ctx
	}
	root := jsonview.ParseRaw(body)
	for _, path := range []string{"reasoning.effort", "reasoning_effort", "output_config.effort"} {
		if raw := root.Get(path).Str; strings.TrimSpace(raw) != "" && len(raw) <= maxReasoningEffortValueLen {
			return context.WithValue(ctx, rawRequestedReasoningEffortContextKey{}, strings.Clone(raw))
		}
	}
	return ctx
}
func diagnosticRequestedReasoningEffortFromContext(ctx context.Context) *string {
	if ctx != nil {
		if value, ok := ctx.Value(rawRequestedReasoningEffortContextKey{}).(string); ok {
			return &value
		}
	}
	return RequestedReasoningEffortFromContext(ctx)
}
func effortDiagnostic(ctx context.Context, err error) error {
	requested := diagnosticRequestedReasoningEffortFromContext(ctx)
	if requested == nil {
		return err
	}
	var denied *ReasoningEffortMappingDeniedError
	var capped *ReasoningEffortOverLimitError
	if errors.As(err, &denied) {
		denied.Requested = *requested
	}
	if errors.As(err, &capped) {
		capped.Requested = *requested
	}
	return err
}

func applyFinalOpenAIReasoningEffortCeiling(ctx context.Context, account *domain.Account, body []byte, upstreamModel string) ([]byte, bool, error) {
	if ctx == nil || account == nil || !account.IsCNProvider() {
		return body, false, nil
	}
	policy, bound := ctx.Value(openAIReasoningEffortPolicyContextKey{}).(openAIReasoningEffortPolicy)
	maxRank, hasMax := reasoningEffortRank(policy.maxEffort)
	if !bound || !hasMax {
		return body, false, nil
	}
	glmModel := strings.HasPrefix(strings.ToLower(strings.TrimSpace(upstreamModel)), "glm-")
	requested := diagnosticRequestedReasoningEffortFromContext(ctx)
	if !glmModel {
		out, changed, err := applyResolvedEffortPolicy(body, upstreamModel, policy.maxEffort, nil, policy.overLimit, false, nil)
		if err != nil {
			err = effortDiagnostic(ctx, err)
		}
		return out, changed, err
	}
	tiers := []string{"high", "max"}
	if isGLMThreeTierForcedThinkingModel(upstreamModel) {
		tiers = []string{"low", "high", "max"}
	}
	result, changed := body, false
	for _, path := range []string{"reasoning.effort", "reasoning_effort", "output_config.effort"} {
		field := jsonview.ParseRaw(body).Get(path)
		effort := strings.ToLower(strings.TrimSpace(field.String()))
		if field.Type != gjson.String || effort == "" || effort == "none" || effort == "minimal" {
			continue
		}
		rank, recognized := reasoningEffortRank(effort)
		original := field.String()
		if requested != nil {
			original = *requested
		}
		policyErr := &ReasoningEffortOverLimitError{Requested: original, Max: domain.NormalizeMaxReasoningEffort(policy.maxEffort)}
		if rank > maxRank {
			if NormalizeMaxReasoningEffortOverLimit(policy.overLimit) == ReasoningEffortOverLimitDeny {
				return body, false, policyErr
			}
			rank = maxRank
		}
		target := ""
		for _, tier := range tiers {
			if tierRank, _ := reasoningEffortRank(tier); recognized && tierRank <= rank {
				target = tier
			}
		}
		if target == "" {
			ceiling := domain.NormalizeMaxReasoningEffort(policy.maxEffort)
			return body, false, fmt.Errorf("%s has no supported native reasoning tier at or below %q: %w", upstreamModel, ceiling, policyErr)
		}
		if target != field.String() {
			updated, err := sjson.SetBytes(result, path, target)
			if err != nil {
				return body, false, err
			}
			result, changed = updated, true
		}
	}
	return result, changed, nil
}

// All conversions enforce the bound ceiling on the actual wire model.
// Mapping is intentionally absent here: it has already run on the client model.
func finalCNEffort(ctx context.Context, c *gin.Context, a *domain.Account, body []byte, model string, anthropic bool, write compatErrorWriter) ([]byte, error) {
	if a == nil || !a.IsCNProvider() || ctx == nil {
		return body, nil
	}
	policy, bound := ctx.Value(openAIReasoningEffortPolicyContextKey{}).(openAIReasoningEffortPolicy)
	if !bound || (policy.maxEffort == "" && !policy.mapped && len(policy.mappings) == 0) {
		return body, nil
	}
	if anthropic {
		body, _ = NormalizeGLM53AnthropicThinking(body, model)
	} else {
		body, _ = NormalizeGLMOpenAIReasoningEffort(body, model)
	}
	out, changed, err := applyFinalOpenAIReasoningEffortCeiling(ctx, a, body, model)
	if err != nil {
		if write != nil {
			ops.MarkOpsClientBusinessLimited(c, domain.OpsClientBusinessLimitedReasonLocalPolicyDenied)
			ops.MarkResponseCommitted(c)
			write(c, 403, "forbidden_error", err.Error())
		}
		return nil, err
	}
	if changed {
		markRequestedReasoningEffortApplied(ctx)
	}
	return out, nil
}

func convertedMessagesEffort(ctx context.Context, c *gin.Context, a *domain.Account, body []byte, model string) ([]byte, bool, error) {
	var out []byte
	var err error
	if a.IsCNProvider() {
		out, err = finalCNEffort(ctx, c, a, body, model, false, nil)
	} else {
		out, _, err = ApplyOpenAIReasoningEffortPolicyFromContext(ctx, body)
	}
	if err != nil {
		return body, false, err
	}
	if strings.EqualFold(model, "gpt-6.1-sol") {
		for _, path := range []string{"reasoning.effort", "reasoning_effort"} {
			if effort := jsonview.ParseRaw(out).Get(path).Str; effort == "none" || effort == "minimal" {
				return body, false, fmt.Errorf("%s does not support reasoning effort %q", model, effort)
			}
		}
	}
	return out, len(out) != len(body) || (len(out) > 0 && &out[0] != &body[0]), nil
}

// The mapped body and the ceiling-only context travel together on same-account retries.
func mapCNMessagesEffort(ctx context.Context, c *gin.Context, body []byte) (context.Context, []byte, error) {
	policy, ok := ctx.Value(openAIReasoningEffortPolicyContextKey{}).(openAIReasoningEffortPolicy)
	if !ok || (len(policy.mappings) == 0 && policy.maxEffort == "") {
		return ctx, body, nil
	}
	if strings.TrimSpace(jsonview.ParseRaw(body).Get("output_config.effort").Str) == "" {
		return WithOpenAIReasoningEffortPolicy(ctx, "", nil, ""), body, nil
	}
	ctx = WithRawRequestedReasoningEffort(ctx, body)
	out, _, err := ApplyOpenAIReasoningEffortPolicyFromContext(ctx, body)
	if err != nil {
		ops.MarkResponseCommitted(c)
		ops.MarkOpsClientBusinessLimited(c, domain.OpsClientBusinessLimitedReasonLocalPolicyDenied)
		writeAnthropicError(c, 403, "forbidden_error", err.Error())
		return ctx, body, err
	}
	policy.mappings = nil
	policy.mapped = true
	return context.WithValue(ctx, openAIReasoningEffortPolicyContextKey{}, policy), out, nil
}

// WithCNFinalEffort retains the fact that a mapping-only policy was applied,
// so final GLM normalization still runs without evaluating any mapping twice.
func WithCNFinalEffort(ctx context.Context, group *domain.Group) context.Context {
	return context.WithValue(ctx, openAIReasoningEffortPolicyContextKey{}, openAIReasoningEffortPolicy{
		maxEffort: group.MaxReasoningEffort, overLimit: group.MaxReasoningEffortOverLimit, mapped: len(group.ReasoningEffortMappings) > 0,
	})
}
