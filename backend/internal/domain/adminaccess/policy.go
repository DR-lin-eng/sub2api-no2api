// Package adminaccess holds the pure resource-scope rules of admin API keys.
// It has no HTTP, database or configuration dependency.
package adminaccess

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
)

const (
	MaxRules         = 32
	MaxRuleGroupIDs  = 1000
	MaxRuleTypes     = 32
	MaxRulePlatforms = 64
	MaxAllowedIPs    = 100
)

// Rule grants access to accounts that satisfy every condition of the rule.
// Conditions are never combined across rules.
type Rule struct {
	GroupIDs         []int64  `json:"group_ids"`
	AllGroups        bool     `json:"all_groups"`
	IncludeUngrouped bool     `json:"include_ungrouped"`
	AccountTypes     []string `json:"account_types"`
	Platforms        []string `json:"platforms"`
}

// Policy restricts a key to the accounts and groups matched by its rules.
// A nil policy means the key is not resource restricted.
type Policy struct {
	Rules []Rule `json:"rules"`
}

// Account is the minimal ownership projection a rule is evaluated against.
type Account struct {
	ID       int64
	GroupIDs []int64
	Type     string
	Platform string
}

func (r Rule) matchesKind(accountType, platform string) bool {
	if len(r.AccountTypes) > 0 && !slices.Contains(r.AccountTypes, accountType) {
		return false
	}
	return len(r.Platforms) == 0 || slices.Contains(r.Platforms, platform)
}

func (r Rule) allowsGroup(groupID int64) bool {
	return groupID > 0 && (r.AllGroups || slices.Contains(r.GroupIDs, groupID))
}

// Matches reports whether the account is inside the rule. all_groups covers
// present and future groups but never ungrouped accounts.
func (r Rule) Matches(a Account) bool {
	if !r.matchesKind(a.Type, a.Platform) {
		return false
	}
	if len(a.GroupIDs) == 0 {
		return r.IncludeUngrouped
	}
	return slices.ContainsFunc(a.GroupIDs, r.allowsGroup)
}

// AllowsAccount reports whether any single rule covers the account.
func (p *Policy) AllowsAccount(a Account) bool {
	if p == nil {
		return true
	}
	return slices.ContainsFunc(p.Rules, func(r Rule) bool { return r.Matches(a) })
}

// AllowsPlacement reports whether one rule covers an account of the given kind
// placed into exactly the target groups. It guards creation and regrouping so a
// key cannot attach accounts to groups outside the rule that authorizes it.
func (p *Policy) AllowsPlacement(accountType, platform string, groupIDs []int64) bool {
	if p == nil {
		return true
	}
	for _, r := range p.Rules {
		if !r.matchesKind(accountType, platform) {
			continue
		}
		if len(groupIDs) == 0 {
			if r.IncludeUngrouped {
				return true
			}
			continue
		}
		if !slices.ContainsFunc(groupIDs, func(id int64) bool { return !r.allowsGroup(id) }) {
			return true
		}
	}
	return false
}

// AllowsGroup reports whether a rule covers the group. Account types do not
// apply to a whole group; the platform condition still does.
func (p *Policy) AllowsGroup(groupID int64, platform string) bool {
	if p == nil {
		return true
	}
	return slices.ContainsFunc(p.Rules, func(r Rule) bool {
		return r.allowsGroup(groupID) && (len(r.Platforms) == 0 || slices.Contains(r.Platforms, platform))
	})
}

// Clone returns a deep copy so cached key records are never aliased.
func (p *Policy) Clone() *Policy {
	if p == nil {
		return nil
	}
	out := &Policy{Rules: make([]Rule, len(p.Rules))}
	for i, r := range p.Rules {
		out.Rules[i] = Rule{
			GroupIDs: slices.Clone(r.GroupIDs), AllGroups: r.AllGroups, IncludeUngrouped: r.IncludeUngrouped,
			AccountTypes: slices.Clone(r.AccountTypes), Platforms: slices.Clone(r.Platforms),
		}
	}
	return out
}

// Normalize validates the policy in place and removes duplicates. A policy
// without rules is valid and matches nothing.
func (p *Policy) Normalize() error {
	if p == nil {
		return nil
	}
	if len(p.Rules) > MaxRules {
		return fmt.Errorf("resource policy supports at most %d rules", MaxRules)
	}
	for i := range p.Rules {
		r := &p.Rules[i]
		if len(r.GroupIDs) > MaxRuleGroupIDs || len(r.AccountTypes) > MaxRuleTypes || len(r.Platforms) > MaxRulePlatforms {
			return errors.New("resource policy rule exceeds the allowed size")
		}
		for _, id := range r.GroupIDs {
			if id <= 0 {
				return errors.New("resource policy group_ids must be positive")
			}
		}
		var err error
		if r.AccountTypes, err = normalizeTokens(r.AccountTypes, "account type"); err != nil {
			return err
		}
		if r.Platforms, err = normalizeTokens(r.Platforms, "platform"); err != nil {
			return err
		}
		slices.Sort(r.GroupIDs)
		r.GroupIDs = slices.Compact(r.GroupIDs)
		if r.GroupIDs == nil {
			r.GroupIDs = []int64{}
		}
		if !r.AllGroups && !r.IncludeUngrouped && len(r.GroupIDs) == 0 {
			return errors.New("resource policy rule must select groups, all_groups or include_ungrouped")
		}
	}
	if p.Rules == nil {
		p.Rules = []Rule{}
	}
	return nil
}

func normalizeTokens(values []string, label string) ([]string, error) {
	out := make([]string, 0, len(values))
	for _, raw := range values {
		value := strings.TrimSpace(raw)
		if value == "" || len(value) > 64 || value == "*" {
			return nil, fmt.Errorf("resource policy has an invalid %s", label)
		}
		if !slices.Contains(out, value) {
			out = append(out, value)
		}
	}
	return out, nil
}

// NormalizeAllowedIPs validates addresses and CIDR prefixes and returns their
// canonical form. An empty list means any source address.
func NormalizeAllowedIPs(values []string) ([]string, error) {
	if len(values) > MaxAllowedIPs {
		return nil, fmt.Errorf("allowed_ips supports at most %d entries", MaxAllowedIPs)
	}
	out := make([]string, 0, len(values))
	for _, raw := range values {
		value := strings.TrimSpace(raw)
		if value == "" {
			continue
		}
		canonical := ""
		if addr, err := netip.ParseAddr(value); err == nil {
			canonical = addr.Unmap().String()
		} else if prefix, err := netip.ParsePrefix(value); err == nil {
			canonical = netip.PrefixFrom(prefix.Addr().Unmap(), prefixBits(prefix)).Masked().String()
		} else {
			return nil, fmt.Errorf("allowed_ips contains an invalid IP or CIDR: %s", value)
		}
		if !slices.Contains(out, canonical) {
			out = append(out, canonical)
		}
	}
	return out, nil
}

func prefixBits(prefix netip.Prefix) int {
	if prefix.Addr().Is4In6() && prefix.Bits() >= 96 {
		return prefix.Bits() - 96
	}
	return prefix.Bits()
}

// IPAllowed reports whether the client address is inside the allowlist.
// An unparsable client address never matches a non-empty allowlist.
func IPAllowed(allowed []string, clientIP string) bool {
	if len(allowed) == 0 {
		return true
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(clientIP))
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	for _, entry := range allowed {
		if exact, err := netip.ParseAddr(entry); err == nil {
			if exact.Unmap() == addr {
				return true
			}
			continue
		}
		if prefix, err := netip.ParsePrefix(entry); err == nil && prefix.Contains(addr) {
			return true
		}
	}
	return false
}

type scopeContextKey struct{}

// WithPolicy attaches the active resource policy of the calling key.
func WithPolicy(ctx context.Context, policy *Policy) context.Context {
	if policy == nil {
		return ctx
	}
	return context.WithValue(ctx, scopeContextKey{}, policy)
}

// WithoutPolicy hides the policy from nested lookups that must see real ownership.
func WithoutPolicy(ctx context.Context) context.Context {
	if PolicyFromContext(ctx) == nil {
		return ctx
	}
	return context.WithValue(ctx, scopeContextKey{}, (*Policy)(nil))
}

// PolicyFromContext returns the active resource policy, or nil when the caller
// is not a resource-restricted key.
func PolicyFromContext(ctx context.Context) *Policy {
	if ctx == nil {
		return nil
	}
	policy, _ := ctx.Value(scopeContextKey{}).(*Policy)
	return policy
}
