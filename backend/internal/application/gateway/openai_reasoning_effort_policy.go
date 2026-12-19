package gateway

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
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
	mappings  []domain.ReasoningEffortMapping
}

// anthropicReasoningEffortValues are the output_config.effort levels Claude accepts.
var anthropicReasoningEffortValues = []string{"low", "medium", "high", "xhigh", "max"}

func reasoningEffortValuesForPlatform(platform string) []string {
	switch platform {
	case domain.PlatformOpenAI, domain.PlatformComposite:
		return openAIReasoningEffortValues
	case domain.PlatformAnthropic:
		return anthropicReasoningEffortValues
	default:
		return nil
	}
}

func NormalizeMaxReasoningEffortForPlatform(platform, raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", nil
	}

	allowedValues := reasoningEffortValuesForPlatform(platform)
	if len(allowedValues) == 0 {
		return "", fmt.Errorf(
			"reasoning effort policy is only supported for platforms %q, %q and %q",
			domain.PlatformAnthropic,
			domain.PlatformOpenAI,
			domain.PlatformComposite,
		)
	}

	value := domain.NormalizeMaxReasoningEffort(raw)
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

func NormalizeMaxReasoningEffortOverLimitForPlatform(platform, raw string) (string, error) {
	value := NormalizeMaxReasoningEffortOverLimit(raw)
	if value == "" {
		return "", fmt.Errorf("reasoning effort over-limit action %q is not supported; allowed values: %s, %s",
			raw, ReasoningEffortOverLimitDowngrade, ReasoningEffortOverLimitDeny)
	}
	if value == ReasoningEffortOverLimitDeny && len(reasoningEffortValuesForPlatform(platform)) == 0 {
		return "", fmt.Errorf("reasoning effort policy is only supported for platforms %q, %q and %q", domain.PlatformAnthropic, domain.PlatformOpenAI, domain.PlatformComposite)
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
	switch domain.NormalizeMaxReasoningEffort(raw) {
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
func NormalizeReasoningEffortMappings(platform string, raw []domain.ReasoningEffortMapping) ([]domain.ReasoningEffortMapping, error) {
	if len(raw) > maxReasoningEffortMappings {
		return nil, fmt.Errorf("reasoning effort mappings cannot exceed %d entries", maxReasoningEffortMappings)
	}

	normalized := make([]domain.ReasoningEffortMapping, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for i, mapping := range raw {
		from := domain.NormalizeMaxReasoningEffort(mapping.From)
		to := domain.NormalizeMaxReasoningEffort(mapping.To)
		if from == "" || to == "" {
			return nil, fmt.Errorf("reasoning effort mapping %d contains an empty or unknown value", i+1)
		}
		if len(from) > maxReasoningEffortValueLen || len(to) > maxReasoningEffortValueLen {
			return nil, fmt.Errorf("reasoning effort mapping %d values cannot exceed %d characters", i+1, maxReasoningEffortValueLen)
		}
		if _, err := NormalizeMaxReasoningEffortForPlatform(platform, from); err != nil {
			return nil, fmt.Errorf("reasoning effort mapping %d source: %w", i+1, err)
		}
		if _, err := NormalizeMaxReasoningEffortForPlatform(platform, to); err != nil {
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
		normalized = append(normalized, domain.ReasoningEffortMapping{From: from, To: to, MatchType: matchType, Model: model})
	}
	return normalized, nil
}

// WithOpenAIReasoningEffortPolicy binds a group policy after the concrete
// request target has been resolved to OpenAI. Copying mappings prevents retries
// and asynchronous forwarding from observing later slice mutations.
func WithOpenAIReasoningEffortPolicy(ctx context.Context, maxEffort string, mappings []domain.ReasoningEffortMapping, overLimit string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	policy := openAIReasoningEffortPolicy{
		maxEffort: maxEffort,
		overLimit: overLimit,
		mappings:  append([]domain.ReasoningEffortMapping(nil), mappings...),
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
func mapReasoningEffort(raw string, mappings []domain.ReasoningEffortMapping, requestModel string) (string, bool) {
	value := strings.TrimSpace(raw)
	canonical := domain.NormalizeMaxReasoningEffort(value)
	if canonical == "" {
		return value, false
	}
	bestIndex, bestStrength, bestLen := -1, 0, 0
	for i := range mappings {
		mapping := &mappings[i]
		if canonical != domain.NormalizeMaxReasoningEffort(mapping.From) {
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

func SanitizeGroupReasoningEffortPolicy(group *domain.Group) {
	if group == nil {
		return
	}
	maxEffort, maxErr := NormalizeMaxReasoningEffortForPlatform(group.Platform, group.MaxReasoningEffort)
	mappings, mappingsErr := NormalizeReasoningEffortMappings(group.Platform, group.ReasoningEffortMappings)
	if maxErr != nil {
		maxEffort = ""
	}
	if mappingsErr != nil {
		mappings = []domain.ReasoningEffortMapping{}
	}
	overLimit, overLimitErr := NormalizeMaxReasoningEffortOverLimitForPlatform(group.Platform, group.MaxReasoningEffortOverLimit)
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
func ApplyOpenAIReasoningEffortPolicy(body []byte, maxEffort string, mappings []domain.ReasoningEffortMapping, overLimit string) ([]byte, bool, error) {
	if len(body) == 0 || (maxEffort == "" && len(mappings) == 0) {
		return body, false, nil
	}
	return applyResolvedEffortPolicy(body, "", maxEffort, mappings, overLimit, false)
}

// A model alias can be resolved after ingress has applied mappings. At that
// point only enforce the persistent ceiling, never map a second time.
func applyResolvedEffortPolicy(body []byte, model, maxEffort string, mappings []domain.ReasoningEffortMapping, overLimit string, persistentOnly bool) ([]byte, bool, error) {
	maxRank, hasMax := reasoningEffortRank(maxEffort)
	if !hasMax && len(mappings) == 0 {
		return body, false, nil
	}
	// Every applicable wire field contains effort or persistent. A Unicode
	// escape can spell either field, so only skip unambiguous ordinary input.
	if !bytes.Contains(body, []byte("effort")) && !bytes.Contains(body, []byte("persistent")) && !bytes.Contains(body, []byte("\\u00")) {
		return body, false, nil
	}
	var reasoning, topEffort, outputEffort, input gjson.Result
	jsonview.ParseRaw(body).ForEach(func(key, value gjson.Result) bool {
		switch key.Str {
		case "model":
			if model == "" {
				model = strings.TrimSpace(value.Str)
			}
		case "reasoning":
			reasoning = value
		case "reasoning_effort":
			topEffort = value
		case "output_config":
			outputEffort = value.Get("effort")
		case "input":
			input = value
		}
		return true
	})
	astra := openai.IsGPT63AstraModelSpelling(model)
	deny := hasMax && NormalizeMaxReasoningEffortOverLimit(overLimit) == ReasoningEffortOverLimitDeny
	ceiling := domain.NormalizeMaxReasoningEffort(maxEffort)
	result := body
	changed := false
	rewrite := func(path string, field gjson.Result) error {
		if field.Type != gjson.String {
			return nil
		}
		original := strings.TrimSpace(field.Str)
		effective := original
		if effective == "" {
			return nil
		}
		if !persistentOnly {
			effective, _ = mapReasoningEffort(effective, mappings, model)
		}
		exceeds := astra && hasMax && isGPT63PersistentEffort(effective)
		if !persistentOnly {
			if rank, ok := reasoningEffortRank(effective); ok {
				effective = domain.NormalizeMaxReasoningEffort(effective)
				exceeds = hasMax && rank > maxRank
			}
		}
		if exceeds {
			if deny {
				return &ReasoningEffortOverLimitError{Requested: strings.Clone(effective), Max: ceiling}
			}
			effective = ceiling
		}
		if effective == original {
			return nil
		}
		// An update can be at the end of a long transcript. Use its byte
		// offset while the original buffer is still intact.
		if !changed && field.Index > 0 && field.Index+len(field.Raw) <= len(body) && domain.NormalizeMaxReasoningEffort(effective) == effective {
			result = replaceOpenAIRawValue(body, field, `"`+effective+`"`)
			changed = true
			return nil
		}
		next, err := sjson.SetBytes(result, path, effective)
		if err != nil {
			return err
		}
		result, changed = next, true
		return nil
	}
	rewriteReasoning := func(path string, settings gjson.Result) error {
		if !astra || !hasMax || !settings.Get("experimental.persistent").IsObject() {
			return rewrite(path+".effort", settings.Get("effort"))
		}
		if deny {
			return &ReasoningEffortOverLimitError{Requested: "persistent", Max: ceiling}
		}
		var siblings bool
		settings.Get("experimental").ForEach(func(k, _ gjson.Result) bool {
			siblings = k.Str != "persistent"
			return !siblings
		})
		remove := path + ".experimental"
		if siblings {
			remove += ".persistent"
		}
		next, err := sjson.DeleteBytes(result, remove)
		if err != nil {
			return err
		}
		result, err = sjson.SetBytes(next, path+".effort", ceiling)
		if err != nil {
			return err
		}
		changed = true
		return nil
	}
	if err := rewriteReasoning("reasoning", reasoning); err != nil {
		return body, false, err
	}
	if err := rewrite("reasoning_effort", topEffort); err != nil {
		return body, false, err
	}
	if err := rewrite("output_config.effort", outputEffort); err != nil {
		return body, false, err
	}
	// Preserve historical configuration updates exactly, including the cache
	// prefix. Empty or unknown trailing entries do not supersede an active one.
	if idx, settings := latestInputReasoning(input, astra); idx >= 0 {
		if err := rewriteReasoning(fmt.Sprintf("input.%d.reasoning", idx), settings); err != nil {
			return body, false, err
		}
	}
	return result, changed, nil
}

func activeEffortUpdate(body []byte, astra bool) (int, string) {
	if !bytes.Contains(body, []byte("configuration_update")) && !bytes.Contains(body, []byte("\\u00")) {
		return -1, ""
	}
	idx, settings := latestInputReasoning(jsonview.ParseRaw(body).Get("input"), astra)
	return idx, strings.TrimSpace(settings.Get("effort").Str)
}

func latestInputReasoning(input gjson.Result, astra bool) (int, gjson.Result) {
	last, settings := -1, gjson.Result{}
	if input.IsArray() {
		// Skip field lookups for history before the first possible update.
		// Escaped names still take the full JSON path.
		first := strings.Index(input.Raw, "_update")
		if strings.Contains(input.Raw, "\\u00") {
			first = 0
		}
		if first < 0 {
			return last, settings
		}
		i := -1
		input.ForEach(func(_, item gjson.Result) bool {
			i++
			if item.Index-input.Index+len(item.Raw) <= first {
				return true
			}
			if item.Get("type").Str == "configuration_update" {
				reasoning := item.Get("reasoning")
				value := strings.TrimSpace(reasoning.Get("effort").Str)
				if recognizedTurnEffort(value, astra) || (astra && reasoning.Get("experimental.persistent").IsObject()) {
					last, settings = i, reasoning
				}
			}
			return true
		})
	}
	return last, settings
}

// applyOpenAIWSReasoningEffortPolicy also returns the client effort when the
// policy rewrote it, so usage can show the value before mapping.
func applyOpenAIWSReasoningEffortPolicy(payload []byte, hooks *openaiws.OpenAIWSIngressHooks) ([]byte, *string, error) {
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
	return requestedReasoningEffort(body, "")
}

// Keep recording separate from wire normalization and effort limits. A public
// alias can resolve to Astra only after the account has been selected.
const persistentUsageEffort = "persistent"

func usageReasoningEffort(raw, model string) string {
	if isGPT63PersistentEffort(raw) && openai.IsGPT63AstraModelSpelling(model) {
		return persistentUsageEffort
	}
	return gatewayprotocol.NormalizeOpenAIReasoningEffortForModel(raw, model)
}

func requestedReasoningEffort(body []byte, mappedModel string) *string {
	root := jsonview.ParseRaw(body)
	astra := openai.IsGPT63AstraModelSpelling(mappedModel) || openai.IsGPT63AstraModelSpelling(root.Get("model").Str)
	if idx, settings := latestInputReasoning(root.Get("input"), astra); idx >= 0 {
		return requestedUsageValue(settings, astra)
	}
	reasoning := root.Get("reasoning")
	if value := requestedUsageValue(reasoning, astra); value != nil {
		return value
	}
	for _, field := range []string{"reasoning_effort", "output_config.effort"} {
		raw := root.Get(field).Str
		if astra && isGPT63PersistentEffort(raw) {
			return new(persistentUsageEffort)
		}
		if canonical := domain.NormalizeMaxReasoningEffort(raw); canonical != "" {
			return &canonical
		}
	}
	return nil
}

func requestedUsageValue(settings gjson.Result, astra bool) *string {
	raw := settings.Get("effort").Str
	if astra && (isGPT63PersistentEffort(raw) || settings.Get("experimental.persistent").IsObject()) {
		return new(persistentUsageEffort)
	}
	if canonical := domain.NormalizeMaxReasoningEffort(raw); canonical != "" {
		return &canonical
	}
	return nil
}

// A late cap can rewrite a mapped alias after the ingress policy already ran.
func resolvedWSRequestedEffort(previous *string, body []byte, model string, hooks *openaiws.OpenAIWSIngressHooks) *string {
	if previous == nil && hooks != nil && hooks.MaxReasoningEffort != "" && openai.IsGPT63AstraModelSpelling(model) && usesGPT63PersistentReasoning(body, model) {
		return new(persistentUsageEffort)
	}
	return previous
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

func recognizedTurnEffort(value string, astra bool) bool {
	return domain.NormalizeMaxReasoningEffort(value) != "" || strings.EqualFold(value, "none") || (astra && isGPT63PersistentEffort(value))
}

func getOpenAIReasoningEffortFromReqBody(reqBody map[string]any, requestedModel string) (value string, present bool) {
	if reqBody == nil {
		return "", false
	}

	if items, ok := reqBody["input"].([]any); ok {
		astra := openai.IsGPT63AstraModelSpelling(requestedModel)
		for i := len(items) - 1; i >= 0; i-- {
			item, _ := items[i].(map[string]any)
			if item["type"] != "configuration_update" {
				continue
			}
			reasoning, _ := item["reasoning"].(map[string]any)
			if astra && hasGPT63PublicPersistentReasoning(reasoning) {
				return persistentUsageEffort, true
			}
			effort, _ := reasoning["effort"].(string)
			if recognizedTurnEffort(strings.TrimSpace(effort), astra) {
				return usageReasoningEffort(effort, requestedModel), true
			}
		}
	}
	// Primary: reasoning.effort
	if reasoning, ok := reqBody["reasoning"].(map[string]any); ok {
		if hasGPT63PublicPersistentReasoning(reasoning) && openai.IsGPT63AstraModelSpelling(requestedModel) {
			return persistentUsageEffort, true
		}
		if effort, ok := reasoning["effort"].(string); ok {
			return usageReasoningEffort(effort, requestedModel), true
		}
	}

	// Fallback: some clients may use a flat field.
	if effort, ok := reqBody["reasoning_effort"].(string); ok {
		return usageReasoningEffort(effort, requestedModel), true
	}

	return "", false
}
