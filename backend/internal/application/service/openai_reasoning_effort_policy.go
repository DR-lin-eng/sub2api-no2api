package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const (
	maxReasoningEffortMappings = 64
	maxReasoningEffortValueLen = 64
	maxReasoningEffortModelLen = 200

	// ReasoningEffortOverLimitDowngrade rewrites values above the ceiling.
	ReasoningEffortOverLimitDowngrade = "downgrade"
	// ReasoningEffortOverLimitDeny rejects requests above the ceiling.
	ReasoningEffortOverLimitDeny = "deny"
)

// ReasoningEffortOverLimitError is returned when a deny policy rejects an
// explicit effort above the group ceiling.
type ReasoningEffortOverLimitError struct {
	Requested string
	Max       string
}

func (e *ReasoningEffortOverLimitError) Error() string {
	if e == nil {
		return "reasoning effort exceeds this group's limit"
	}
	return fmt.Sprintf("reasoning effort %q exceeds this group's limit of %q", e.Requested, e.Max)
}

// IsReasoningEffortPolicyDenied reports whether err is a local group policy rejection.
func IsReasoningEffortPolicyDenied(err error) bool {
	var overLimit *ReasoningEffortOverLimitError
	return errors.As(err, &overLimit)
}

var openAIReasoningEffortValues = []string{"minimal", "low", "medium", "high", "xhigh", "max"}

type openAIReasoningEffortPolicyContextKey struct{}

type requestedReasoningEffortContextKey struct{}

// requestedReasoningEffortHolder lets a handler bind the client effort before
// the service decides whether the bound policy actually rewrites it.
type requestedReasoningEffortHolder struct {
	value   string
	applied atomic.Bool
}

type openAIReasoningEffortPolicy struct {
	maxEffort string
	overLimit string
	mappings  []ReasoningEffortMapping
}

var reasoningEffortSeparatorReplacer = strings.NewReplacer("-", "", "_", "", " ", "")

// NormalizeMaxReasoningEffort validates and canonicalizes a group policy value.
// Empty means that the group does not impose a ceiling.
func NormalizeMaxReasoningEffort(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return ""
	}
	value = strings.ToLower(value)
	value = reasoningEffortSeparatorReplacer.Replace(value)
	switch value {
	case "":
		return ""
	case "minimal":
		return "minimal"
	case "low":
		return "low"
	case "medium":
		return "medium"
	case "high":
		return "high"
	case "xhigh", "extrahigh":
		return "xhigh"
	case "max":
		return "max"
	default:
		return ""
	}
}

// anthropicReasoningEffortValues are the output_config.effort levels Claude accepts.
var anthropicReasoningEffortValues = []string{"low", "medium", "high", "xhigh", "max"}

func reasoningEffortValuesForPlatform(platform string) []string {
	switch platform {
	case PlatformOpenAI, PlatformComposite:
		return openAIReasoningEffortValues
	case PlatformAnthropic:
		return anthropicReasoningEffortValues
	default:
		return nil
	}
}

func normalizeMaxReasoningEffortForPlatform(platform, raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", nil
	}

	allowedValues := reasoningEffortValuesForPlatform(platform)
	if len(allowedValues) == 0 {
		return "", fmt.Errorf(
			"reasoning effort policy is only supported for platforms %q, %q and %q",
			PlatformAnthropic,
			PlatformOpenAI,
			PlatformComposite,
		)
	}

	value := NormalizeMaxReasoningEffort(raw)
	for _, allowed := range allowedValues {
		if value == allowed {
			return value, nil
		}
	}
	return "", fmt.Errorf(
		"reasoning effort %q is not supported for platform %q; allowed values: %s",
		raw,
		platform,
		strings.Join(allowedValues, ", "),
	)
}

// NormalizeMaxReasoningEffortOverLimit canonicalizes the over-limit action;
// empty keeps the historical downgrade behavior.
func NormalizeMaxReasoningEffortOverLimit(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", ReasoningEffortOverLimitDowngrade:
		return ReasoningEffortOverLimitDowngrade
	case ReasoningEffortOverLimitDeny:
		return ReasoningEffortOverLimitDeny
	default:
		return ""
	}
}

func normalizeMaxReasoningEffortOverLimitForPlatform(platform, raw string) (string, error) {
	value := NormalizeMaxReasoningEffortOverLimit(raw)
	if value == "" {
		return "", fmt.Errorf("reasoning effort over-limit action %q is not supported; allowed values: %s, %s",
			raw, ReasoningEffortOverLimitDowngrade, ReasoningEffortOverLimitDeny)
	}
	if value == ReasoningEffortOverLimitDeny && len(reasoningEffortValuesForPlatform(platform)) == 0 {
		return "", fmt.Errorf("reasoning effort policy is only supported for platforms %q, %q and %q", PlatformAnthropic, PlatformOpenAI, PlatformComposite)
	}
	return value, nil
}

func normalizeReasoningEffortMatchType(matchType, model string) (string, error) {
	if strings.TrimSpace(model) == "" {
		return "", nil
	}
	switch strings.ToLower(strings.TrimSpace(matchType)) {
	case "", domain.ReasoningEffortMatchExact:
		return domain.ReasoningEffortMatchExact, nil
	case domain.ReasoningEffortMatchPrefix:
		return domain.ReasoningEffortMatchPrefix, nil
	case domain.ReasoningEffortMatchSuffix:
		return domain.ReasoningEffortMatchSuffix, nil
	default:
		return "", fmt.Errorf("invalid match_type %q", matchType)
	}
}

func reasoningEffortRank(raw string) (int, bool) {
	switch NormalizeMaxReasoningEffort(raw) {
	case "minimal":
		return 1, true
	case "low":
		return 2, true
	case "medium":
		return 3, true
	case "high":
		return 4, true
	case "xhigh":
		return 5, true
	case "max":
		return 6, true
	default:
		return 0, false
	}
}

// NormalizeReasoningEffortMappings validates group mapping rules against the
// fixed effort values supported by OpenAI routes.
func NormalizeReasoningEffortMappings(platform string, raw []ReasoningEffortMapping) ([]ReasoningEffortMapping, error) {
	if len(raw) > maxReasoningEffortMappings {
		return nil, fmt.Errorf("reasoning effort mappings cannot exceed %d entries", maxReasoningEffortMappings)
	}

	normalized := make([]ReasoningEffortMapping, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for i, mapping := range raw {
		from := NormalizeMaxReasoningEffort(mapping.From)
		to := NormalizeMaxReasoningEffort(mapping.To)
		if from == "" || to == "" {
			return nil, fmt.Errorf("reasoning effort mapping %d contains an empty or unknown value", i+1)
		}
		if len(from) > maxReasoningEffortValueLen || len(to) > maxReasoningEffortValueLen {
			return nil, fmt.Errorf("reasoning effort mapping %d values cannot exceed %d characters", i+1, maxReasoningEffortValueLen)
		}
		if _, err := normalizeMaxReasoningEffortForPlatform(platform, from); err != nil {
			return nil, fmt.Errorf("reasoning effort mapping %d source: %w", i+1, err)
		}
		if _, err := normalizeMaxReasoningEffortForPlatform(platform, to); err != nil {
			return nil, fmt.Errorf("reasoning effort mapping %d target: %w", i+1, err)
		}
		model := strings.TrimSpace(mapping.Model)
		if len(model) > maxReasoningEffortModelLen {
			return nil, fmt.Errorf("reasoning effort mapping %d model cannot exceed %d characters", i+1, maxReasoningEffortModelLen)
		}
		matchType, err := normalizeReasoningEffortMatchType(mapping.MatchType, model)
		if err != nil {
			return nil, fmt.Errorf("reasoning effort mapping %d: %w", i+1, err)
		}
		key := from + "\x00" + matchType + "\x00" + strings.ToLower(model)
		if _, exists := seen[key]; exists {
			if model == "" {
				return nil, fmt.Errorf("duplicate reasoning effort mapping source %q", from)
			}
			return nil, fmt.Errorf("duplicate reasoning effort mapping source %q for %s model %q", from, matchType, strings.ToLower(model))
		}
		seen[key] = struct{}{}
		normalized = append(normalized, ReasoningEffortMapping{From: from, To: to, MatchType: matchType, Model: model})
	}
	return normalized, nil
}

// WithOpenAIReasoningEffortPolicy binds a group policy after the concrete
// request target has been resolved to OpenAI. Copying mappings prevents retries
// and asynchronous forwarding from observing later slice mutations.
func WithOpenAIReasoningEffortPolicy(ctx context.Context, maxEffort string, mappings []ReasoningEffortMapping, overLimit string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	policy := openAIReasoningEffortPolicy{
		maxEffort: maxEffort,
		overLimit: overLimit,
		mappings:  append([]ReasoningEffortMapping(nil), mappings...),
	}
	return context.WithValue(ctx, openAIReasoningEffortPolicyContextKey{}, policy)
}

// ApplyOpenAIReasoningEffortPolicyFromContext applies a bound policy. An
// unbound request is returned byte-for-byte unchanged.
func ApplyOpenAIReasoningEffortPolicyFromContext(ctx context.Context, body []byte) ([]byte, bool, error) {
	if ctx == nil {
		return body, false, nil
	}
	policy, ok := ctx.Value(openAIReasoningEffortPolicyContextKey{}).(openAIReasoningEffortPolicy)
	if !ok {
		return body, false, nil
	}
	out, changed, err := ApplyOpenAIReasoningEffortPolicy(body, policy.maxEffort, policy.mappings, policy.overLimit)
	if changed && err == nil {
		markRequestedReasoningEffortApplied(ctx)
	}
	return out, changed, err
}

// mapReasoningEffort selects the most specific matching rule in one pass:
// exact model > longest prefix/suffix > all-models, earlier rules win ties.
func mapReasoningEffort(raw string, mappings []ReasoningEffortMapping, requestModel string) (string, bool) {
	value := strings.TrimSpace(raw)
	canonical := NormalizeMaxReasoningEffort(value)
	if canonical == "" {
		return value, false
	}
	bestIndex, bestStrength, bestLen := -1, 0, 0
	for i := range mappings {
		mapping := &mappings[i]
		if canonical != NormalizeMaxReasoningEffort(mapping.From) {
			continue
		}
		strength, patternLen := 1, 0
		if scope := mapping.Model; scope != "" {
			if !reasoningEffortModelMatches(requestModel, mapping.MatchType, scope) {
				continue
			}
			strength, patternLen = 2, len(scope)
			if mapping.MatchType == "" || mapping.MatchType == domain.ReasoningEffortMatchExact {
				strength = 3
			}
		}
		if strength > bestStrength || (strength == bestStrength && patternLen > bestLen) {
			bestIndex, bestStrength, bestLen = i, strength, patternLen
		}
	}
	if bestIndex < 0 {
		return value, false
	}
	return strings.TrimSpace(mappings[bestIndex].To), true
}

func reasoningEffortModelMatches(requestModel, matchType, scope string) bool {
	if requestModel == "" {
		return false
	}
	switch matchType {
	case "", domain.ReasoningEffortMatchExact:
		return strings.EqualFold(requestModel, scope)
	case domain.ReasoningEffortMatchPrefix:
		return len(requestModel) >= len(scope) && strings.EqualFold(requestModel[:len(scope)], scope)
	case domain.ReasoningEffortMatchSuffix:
		return len(requestModel) >= len(scope) && strings.EqualFold(requestModel[len(requestModel)-len(scope):], scope)
	default:
		return false
	}
}

func reasoningEffortMappingsNeedModel(mappings []ReasoningEffortMapping) bool {
	for i := range mappings {
		if mappings[i].Model != "" {
			return true
		}
	}
	return false
}

func sanitizeGroupReasoningEffortPolicy(group *Group) {
	if group == nil {
		return
	}
	maxEffort, maxErr := normalizeMaxReasoningEffortForPlatform(group.Platform, group.MaxReasoningEffort)
	mappings, mappingsErr := NormalizeReasoningEffortMappings(group.Platform, group.ReasoningEffortMappings)
	if maxErr != nil {
		maxEffort = ""
	}
	if mappingsErr != nil {
		mappings = []ReasoningEffortMapping{}
	}
	overLimit, overLimitErr := normalizeMaxReasoningEffortOverLimitForPlatform(group.Platform, group.MaxReasoningEffortOverLimit)
	if overLimitErr != nil {
		overLimit = ReasoningEffortOverLimitDowngrade
	}
	group.MaxReasoningEffortOverLimit = overLimit
	group.MaxReasoningEffort = maxEffort
	group.ReasoningEffortMappings = mappings
}

// ApplyOpenAIReasoningEffortPolicy applies one exact mapping and then caps
// known effort levels. Omitted values remain untouched so upstream defaults
// stay in control.
func ApplyOpenAIReasoningEffortPolicy(body []byte, maxEffort string, mappings []ReasoningEffortMapping, overLimit string) ([]byte, bool, error) {
	if len(body) == 0 || (maxEffort == "" && len(mappings) == 0) {
		return body, false, nil
	}
	maxRank, hasMax := reasoningEffortRank(maxEffort)
	if !hasMax && len(mappings) == 0 {
		return body, false, nil
	}
	deny := hasMax && NormalizeMaxReasoningEffortOverLimit(overLimit) == ReasoningEffortOverLimitDeny
	requestModel := ""
	if reasoningEffortMappingsNeedModel(mappings) {
		requestModel = strings.TrimSpace(gjson.GetBytes(body, "model").String())
	}

	result := body
	changed := false
	for _, path := range []string{"reasoning.effort", "reasoning_effort", "output_config.effort"} {
		field := gjson.GetBytes(result, path)
		if !field.Exists() || field.Type != gjson.String {
			continue
		}
		original := strings.TrimSpace(field.String())
		if original == "" {
			continue
		}

		effective, _ := mapReasoningEffort(original, mappings, requestModel)
		if currentRank, recognized := reasoningEffortRank(effective); recognized {
			effective = NormalizeMaxReasoningEffort(effective)
			if hasMax && currentRank > maxRank {
				if deny {
					return body, false, &ReasoningEffortOverLimitError{Requested: effective, Max: NormalizeMaxReasoningEffort(maxEffort)}
				}
				effective = NormalizeMaxReasoningEffort(maxEffort)
			}
		}
		if effective == original {
			continue
		}

		updated, err := sjson.SetBytes(result, path, effective)
		if err != nil {
			continue
		}
		result = updated
		changed = true
	}
	return result, changed, nil
}

// applyOpenAIWSReasoningEffortPolicy also returns the client effort when the
// policy rewrote it, so usage can show the value before mapping.
func applyOpenAIWSReasoningEffortPolicy(payload []byte, hooks *OpenAIWSIngressHooks) ([]byte, *string, error) {
	if hooks == nil || (hooks.MaxReasoningEffort == "" && len(hooks.ReasoningEffortMappings) == 0) {
		return payload, nil, nil
	}
	capped, changed, err := ApplyOpenAIReasoningEffortPolicy(payload, hooks.MaxReasoningEffort, hooks.ReasoningEffortMappings, hooks.MaxReasoningEffortOverLimit)
	if err != nil {
		return payload, nil, err
	}
	if changed {
		return capped, RequestedReasoningEffortFromBody(payload), nil
	}
	return payload, nil, nil
}

// RequestedReasoningEffortFromBody returns the explicit client effort in
// canonical form ("max" is kept), or nil when absent or unrecognized.
func RequestedReasoningEffortFromBody(body []byte) *string {
	for _, field := range gjson.GetManyBytes(body, "reasoning.effort", "reasoning_effort", "output_config.effort") {
		if field.Type != gjson.String {
			continue
		}
		if canonical := NormalizeMaxReasoningEffort(field.String()); canonical != "" {
			return &canonical
		}
	}
	return nil
}

// WithRequestedReasoningEffort binds the client effort of a request whose
// effort the group policy already rewrote.
func WithRequestedReasoningEffort(ctx context.Context, effort *string) context.Context {
	return withRequestedReasoningEffort(ctx, effort, true)
}

// WithPendingRequestedReasoningEffort binds the client effort for a policy
// that is applied later by ApplyOpenAIReasoningEffortPolicyFromContext; it is
// reported only if that call rewrites the effort.
func WithPendingRequestedReasoningEffort(ctx context.Context, effort *string) context.Context {
	return withRequestedReasoningEffort(ctx, effort, false)
}

func withRequestedReasoningEffort(ctx context.Context, effort *string, applied bool) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if effort == nil || strings.TrimSpace(*effort) == "" {
		return ctx
	}
	holder := &requestedReasoningEffortHolder{value: strings.TrimSpace(*effort)}
	holder.applied.Store(applied)
	return context.WithValue(ctx, requestedReasoningEffortContextKey{}, holder)
}

// RequestedReasoningEffortFromContext returns the bound client effort once a
// policy rewrite has been applied, otherwise nil.
func RequestedReasoningEffortFromContext(ctx context.Context) *string {
	if ctx == nil {
		return nil
	}
	holder, ok := ctx.Value(requestedReasoningEffortContextKey{}).(*requestedReasoningEffortHolder)
	if !ok || holder == nil || !holder.applied.Load() {
		return nil
	}
	value := holder.value
	return &value
}

func markRequestedReasoningEffortApplied(ctx context.Context) {
	if holder, ok := ctx.Value(requestedReasoningEffortContextKey{}).(*requestedReasoningEffortHolder); ok && holder != nil {
		holder.applied.Store(true)
	}
}

func firstNonNilString(values ...*string) *string {
	for _, value := range values {
		if value != nil {
			return value
		}
	}
	return nil
}

// requestedReasoningEffortForUsage keeps the requested effort only when it
// differs from the forwarded one, so unchanged requests store NULL.
func requestedReasoningEffortForUsage(requested, effective *string) *string {
	if requested == nil {
		return nil
	}
	value := strings.TrimSpace(*requested)
	if value == "" {
		return nil
	}
	if effective != nil && strings.EqualFold(value, strings.TrimSpace(*effective)) {
		return nil
	}
	return &value
}
