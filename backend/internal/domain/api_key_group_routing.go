package domain

import (
	"context"
	"math"
	"sync"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
)

type ApiKeyGroupRoutingState struct {
	mu            sync.RWMutex
	ApiKey        *APIKey `json:"-" yaml:"-"`
	selectedIndex int
}

type ApiKeyGroupRoutingAttemptKey struct{}

// WithAPIKeyGroupRouting installs request-local routing state and selects the
// first currently eligible binding for the pre-selection authorization checks.
func WithAPIKeyGroupRouting(ctx context.Context, apiKey *APIKey) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if apiKey == nil || len(apiKey.GroupBindings) == 0 {
		return ctx
	}
	state := &ApiKeyGroupRoutingState{ApiKey: apiKey, selectedIndex: -1}
	for i := range apiKey.GroupBindings {
		if apiKeyGroupBindingEligible(apiKey, &apiKey.GroupBindings[i]) {
			state.selectedIndex = i
			applyAPIKeyRoutingBinding(apiKey, &apiKey.GroupBindings[i])
			break
		}
	}
	return context.WithValue(ctx, ctxkey.APIKeyGroupRouting, state)
}

func apiKeyGroupBindingEligible(apiKey *APIKey, binding *APIKeyRuntimeGroupBinding) bool {
	if apiKey == nil || binding == nil || binding.Group == nil || !binding.Group.IsActive() {
		return false
	}
	if apiKey.User != nil && !binding.Group.IsSubscriptionType() &&
		!apiKey.User.CanBindGroup(binding.GroupID, binding.Group.IsExclusive) {
		return false
	}
	if binding.MaxRateMultiplier == nil {
		return true
	}
	rate := binding.EffectiveRateMultiplier
	return !math.IsNaN(rate) && !math.IsInf(rate, 0) && rate <= *binding.MaxRateMultiplier+1e-12
}

func applyAPIKeyRoutingBinding(apiKey *APIKey, binding *APIKeyRuntimeGroupBinding) {
	if apiKey == nil || binding == nil {
		return
	}
	groupID := binding.GroupID
	if apiKey.GroupID == nil {
		apiKey.GroupID = &groupID
	} else {
		*apiKey.GroupID = groupID
	}
	apiKey.Group = binding.Group
}

func ApiKeyGroupRoutingCandidates(ctx context.Context, groupID *int64) ([]APIKeyRuntimeGroupBinding, bool) {
	if ctx == nil || ctx.Value(ApiKeyGroupRoutingAttemptKey{}) != nil {
		return nil, false
	}
	state, ok := ctx.Value(ctxkey.APIKeyGroupRouting).(*ApiKeyGroupRoutingState)
	if !ok || state == nil || state.ApiKey == nil || len(state.ApiKey.GroupBindings) == 0 {
		return nil, false
	}
	state.mu.RLock()
	defer state.mu.RUnlock()
	if groupID != nil && state.ApiKey.GroupID != nil && *groupID != *state.ApiKey.GroupID {
		return nil, false
	}
	start := state.selectedIndex
	if start < 0 {
		start = 0
	}
	candidates := make([]APIKeyRuntimeGroupBinding, 0, len(state.ApiKey.GroupBindings)-start)
	for i := start; i < len(state.ApiKey.GroupBindings); i++ {
		binding := state.ApiKey.GroupBindings[i]
		if apiKeyGroupBindingEligible(state.ApiKey, &binding) {
			candidates = append(candidates, binding)
		}
	}
	return candidates, true
}

func WithAPIKeyGroupRoutingAttempt(ctx context.Context, binding APIKeyRuntimeGroupBinding) context.Context {
	ctx = context.WithValue(ctx, ApiKeyGroupRoutingAttemptKey{}, binding.GroupID)
	if IsGroupContextValid(binding.Group) {
		ctx = context.WithValue(ctx, ctxkey.Group, binding.Group)
		if _, ok := TokenRequestPricingAtFromContext(ctx); ok {
			ctx = context.WithValue(ctx, TokenRequestBillingGroupCtxKey{}, binding.Group)
		}
	}
	return ctx
}

// currentAPIKeyRoutingGroupID returns the group currently selected for the request's key, or 0.
func currentAPIKeyRoutingGroupID(ctx context.Context) int64 {
	if ctx == nil {
		return 0
	}
	state, ok := ctx.Value(ctxkey.APIKeyGroupRouting).(*ApiKeyGroupRoutingState)
	if !ok || state == nil || state.ApiKey == nil {
		return 0
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.ApiKey.GroupID == nil {
		return 0
	}
	return *state.ApiKey.GroupID
}

func MarkAPIKeyGroupRoutingSelected(ctx context.Context, groupID int64) {
	if ctx == nil || groupID <= 0 {
		return
	}
	state, ok := ctx.Value(ctxkey.APIKeyGroupRouting).(*ApiKeyGroupRoutingState)
	if !ok || state == nil || state.ApiKey == nil {
		return
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	for i := range state.ApiKey.GroupBindings {
		if state.ApiKey.GroupBindings[i].GroupID == groupID {
			state.selectedIndex = i
			applyAPIKeyRoutingBinding(state.ApiKey, &state.ApiKey.GroupBindings[i])
			return
		}
	}
}

func SelectedAPIKeyRoutingGroup(ctx context.Context, groupID int64) *Group {
	if ctx == nil || groupID <= 0 {
		return nil
	}
	state, ok := ctx.Value(ctxkey.APIKeyGroupRouting).(*ApiKeyGroupRoutingState)
	if !ok || state == nil || state.ApiKey == nil {
		return nil
	}
	state.mu.RLock()
	defer state.mu.RUnlock()
	if state.ApiKey.GroupID == nil || *state.ApiKey.GroupID != groupID {
		return nil
	}
	return state.ApiKey.Group
}

func CurrentAPIKeyRoutingGroup(ctx context.Context) *Group {
	if ctx == nil {
		return nil
	}
	state, ok := ctx.Value(ctxkey.APIKeyGroupRouting).(*ApiKeyGroupRoutingState)
	if !ok || state == nil || state.ApiKey == nil {
		return nil
	}
	state.mu.RLock()
	defer state.mu.RUnlock()
	if IsGroupContextValid(state.ApiKey.Group) {
		return state.ApiKey.Group
	}
	return nil
}

// EligibleAPIKeyGroupBindings returns the request-visible routing candidates in
// their configured order. It is used by metadata endpoints such as /v1/models.
func EligibleAPIKeyGroupBindings(apiKey *APIKey) []APIKeyRuntimeGroupBinding {
	if apiKey == nil {
		return nil
	}
	out := make([]APIKeyRuntimeGroupBinding, 0, len(apiKey.GroupBindings))
	for i := range apiKey.GroupBindings {
		if apiKeyGroupBindingEligible(apiKey, &apiKey.GroupBindings[i]) {
			out = append(out, apiKey.GroupBindings[i])
		}
	}
	return out
}

// BillingRate returns the rate frozen at admission for this user and binding.
// Old cache entries and failed rate lookups leave BillingRateKnown false.
func (k *APIKey) BillingRate(userID, groupID int64) (float64, bool) {
	if k == nil || userID <= 0 || groupID <= 0 || userID != k.UserID {
		return 0, false
	}
	for i := range k.GroupBindings {
		binding := &k.GroupBindings[i]
		if binding.GroupID == groupID && binding.BillingRateKnown {
			return binding.EffectiveRateMultiplier, true
		}
	}
	return 0, false
}

type turnBillingRateKey struct{}

// WithTurnBillingRate keeps the turn snapshot independent of connection routing.
func WithTurnBillingRate(ctx context.Context, key *APIKey) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, turnBillingRateKey{}, key)
}

func RequestBillingRate(ctx context.Context, userID, groupID int64) (float64, bool) {
	if ctx == nil {
		return 0, false
	}
	if key, ok := ctx.Value(turnBillingRateKey{}).(*APIKey); ok {
		return key.BillingRate(userID, groupID)
	}
	if state, _ := ctx.Value(ctxkey.APIKeyGroupRouting).(*ApiKeyGroupRoutingState); state != nil {
		state.mu.RLock()
		defer state.mu.RUnlock()
		return state.ApiKey.BillingRate(userID, groupID)
	}
	return 0, false
}
