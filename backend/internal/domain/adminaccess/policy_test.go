package adminaccess

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPolicyRulesAreNotCombinedAcrossRules(t *testing.T) {
	p := &Policy{Rules: []Rule{
		{GroupIDs: []int64{1}, AccountTypes: []string{"oauth"}, Platforms: []string{"openai"}},
		{GroupIDs: []int64{2}, AccountTypes: []string{"apikey"}},
	}}
	require.NoError(t, p.Normalize())
	require.True(t, p.AllowsAccount(Account{GroupIDs: []int64{1, 9}, Type: "oauth", Platform: "openai"}))
	require.False(t, p.AllowsAccount(Account{GroupIDs: []int64{2}, Type: "oauth", Platform: "openai"}))
	require.False(t, p.AllowsAccount(Account{GroupIDs: []int64{1}, Type: "apikey", Platform: "openai"}))
	require.False(t, p.AllowsAccount(Account{GroupIDs: []int64{1}, Type: "oauth", Platform: "gemini"}))
	require.True(t, p.AllowsAccount(Account{GroupIDs: []int64{2}, Type: "apikey", Platform: "gemini"}))
}

func TestPolicyUngroupedAndAllGroups(t *testing.T) {
	all := &Policy{Rules: []Rule{{AllGroups: true}}}
	require.NoError(t, all.Normalize())
	require.True(t, all.AllowsAccount(Account{GroupIDs: []int64{77}}))
	require.False(t, all.AllowsAccount(Account{}))
	require.True(t, all.AllowsGroup(77, "openai"))
	require.False(t, all.AllowsGroup(0, "openai"))

	ungrouped := &Policy{Rules: []Rule{{IncludeUngrouped: true}}}
	require.NoError(t, ungrouped.Normalize())
	require.True(t, ungrouped.AllowsAccount(Account{}))
	require.False(t, ungrouped.AllowsAccount(Account{GroupIDs: []int64{1}}))
	require.False(t, ungrouped.AllowsGroup(1, "openai"))
}

func TestPolicyPlacementRequiresEveryTargetGroupInOneRule(t *testing.T) {
	p := &Policy{Rules: []Rule{{GroupIDs: []int64{1, 2}, Platforms: []string{"openai"}}, {GroupIDs: []int64{3}}}}
	require.NoError(t, p.Normalize())
	require.True(t, p.AllowsPlacement("oauth", "openai", []int64{1, 2}))
	require.False(t, p.AllowsPlacement("oauth", "openai", []int64{1, 3}))
	require.False(t, p.AllowsPlacement("oauth", "gemini", []int64{1}))
	require.False(t, p.AllowsPlacement("oauth", "openai", nil))
	require.True(t, p.AllowsGroup(1, "openai"))
	require.False(t, p.AllowsGroup(1, "gemini"))
	require.True(t, p.AllowsGroup(3, "gemini"))
}

func TestEmptyPolicyMatchesNothingAndNilMatchesEverything(t *testing.T) {
	empty := &Policy{}
	require.NoError(t, empty.Normalize())
	require.False(t, empty.AllowsAccount(Account{GroupIDs: []int64{1}}))
	require.False(t, empty.AllowsGroup(1, "openai"))
	require.False(t, empty.AllowsPlacement("oauth", "openai", []int64{1}))
	var none *Policy
	require.True(t, none.AllowsAccount(Account{}))
	require.Nil(t, PolicyFromContext(WithPolicy(context.Background(), nil)))
	require.Same(t, empty, PolicyFromContext(WithPolicy(context.Background(), empty)))
}

func TestPolicyNormalizeRejectsInvalidRules(t *testing.T) {
	for _, p := range []*Policy{
		{Rules: []Rule{{}}},
		{Rules: []Rule{{GroupIDs: []int64{0}}}},
		{Rules: []Rule{{AllGroups: true, Platforms: []string{"*"}}}},
		{Rules: []Rule{{AllGroups: true, AccountTypes: []string{" "}}}},
		{Rules: make([]Rule, MaxRules+1)},
	} {
		require.Error(t, p.Normalize())
	}
	p := &Policy{Rules: []Rule{{GroupIDs: []int64{3, 1, 3}, Platforms: []string{" openai ", "openai"}}}}
	require.NoError(t, p.Normalize())
	require.Equal(t, []int64{1, 3}, p.Rules[0].GroupIDs)
	require.Equal(t, []string{"openai"}, p.Rules[0].Platforms)
	clone := p.Clone()
	clone.Rules[0].GroupIDs[0] = 99
	require.Equal(t, int64(1), p.Rules[0].GroupIDs[0])
}

func TestAllowedIPs(t *testing.T) {
	ips, err := NormalizeAllowedIPs([]string{" 192.0.2.10 ", "::ffff:192.0.2.11", "198.51.100.7/24", "2001:db8::/32", ""})
	require.NoError(t, err)
	require.Equal(t, []string{"192.0.2.10", "192.0.2.11", "198.51.100.0/24", "2001:db8::/32"}, ips)
	require.True(t, IPAllowed(ips, "192.0.2.10"))
	require.True(t, IPAllowed(ips, "::ffff:192.0.2.11"))
	require.True(t, IPAllowed(ips, "198.51.100.200"))
	require.True(t, IPAllowed(ips, "2001:db8::1"))
	require.False(t, IPAllowed(ips, "203.0.113.1"))
	require.False(t, IPAllowed(ips, "not-an-ip"))
	require.True(t, IPAllowed(nil, "not-an-ip"))
	_, err = NormalizeAllowedIPs([]string{"example.com"})
	require.Error(t, err)
}
