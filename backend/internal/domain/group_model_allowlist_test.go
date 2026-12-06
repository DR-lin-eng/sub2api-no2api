package domain

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNormalizeGroupModelAllowlist(t *testing.T) {
	got, err := NormalizeGroupModelAllowlist(GroupRuntimeModelAllowlist{
		Enabled: true,
		Models:  []string{" gpt-5.4 ", "GPT-5.4", "gpt-5-*", ""},
	})
	require.NoError(t, err)
	require.Equal(t, []string{"gpt-5.4", "gpt-5-*"}, got.Models)

	_, err = NormalizeGroupModelAllowlist(GroupRuntimeModelAllowlist{Enabled: true})
	require.Error(t, err)
	got, err = NormalizeGroupModelAllowlist(GroupRuntimeModelAllowlist{Enabled: true, Models: []string{"gpt-*-5.4", "*codex", "gpt-*-codex-*"}})
	require.NoError(t, err)
	require.Equal(t, []string{"gpt-*-5.4", "*codex", "gpt-*-codex-*"}, got.Models)
}

func TestGroupModelAllowlistAllowsWildcardsAtAnyPosition(t *testing.T) {
	allowlist := GroupRuntimeModelAllowlist{Enabled: true, Models: []string{"gpt-*-codex-*", "*sonnet*", "gemini-?.*-pro"}}
	for _, model := range []string{"gpt-5-codex-high", "CLAUDE-SONNET-4.5", "models/claude-sonnet-4.5"} {
		require.True(t, allowlist.Allows(model), model)
	}
	for _, model := range []string{"xgpt-5-codex-high", "gpt-5-codex", "gemini-2.5-pro"} {
		require.False(t, allowlist.Allows(model), model)
	}
	require.True(t, AllowlistGlobMatch("a*a", "aa"))
	require.False(t, AllowlistGlobMatch("ab*ba", "aba"))
	require.True(t, AllowlistGlobMatch("*", ""))
}

func TestGroupModelAllowlistFilterForListingWildcardIntersections(t *testing.T) {
	source := []string{"gpt-5.5-codex", "gpt-5-mini", "claude-sonnet-4.5"}
	allowlist := GroupRuntimeModelAllowlist{Enabled: true, Models: []string{"gpt-*-codex", "*sonnet*"}}
	require.Equal(t, []string{"gpt-5.5-codex", "claude-sonnet-4.5"}, allowlist.FilterForListing(source))

	aliased := GroupRuntimeModelAllowlist{Enabled: true, Models: []string{"gpt-*-codex"}}
	require.True(t, aliased.Allows("gpt-5.3-codex-high"))
	require.Equal(t, []string{"gpt-5.3-codex-high"}, aliased.FilterForListing([]string{"gpt-5.3-codex-high"}))

	interior := GroupRuntimeModelAllowlist{Enabled: true, Models: []string{"gpt-*-codex"}}
	require.Equal(t, []string{"gpt-*-codex"}, interior.FilterForListing([]string{"gpt-*"}))
	for _, unsafe := range [][]string{{"gpt-5*"}, {"*-codex"}} {
		require.Empty(t, interior.FilterForListing(unsafe), unsafe)
	}
	leading := GroupRuntimeModelAllowlist{Enabled: true, Models: []string{"*codex"}}
	require.Empty(t, leading.FilterForListing([]string{"gpt-*"}))
}

func BenchmarkGroupModelAllowlistAllowsGlob(b *testing.B) {
	allowlist := GroupRuntimeModelAllowlist{Enabled: true, Models: []string{"claude-*", "gemini-2.5-*", "gpt-*-codex-*", "*sonnet*", "gpt-5.4"}}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = allowlist.Allows("gpt-5-codex-high")
	}
}

func TestGroupModelAllowlistAllowsAliasesAndWildcards(t *testing.T) {
	allowlist := GroupRuntimeModelAllowlist{Enabled: true, Models: []string{"claude-sonnet-4-6", "gpt-5-*", "gemini-2.5-*"}}
	for _, model := range []string{"claude-sonnet-4-6-thinking", "gpt-5-4", "models/gemini-2.5-pro"} {
		require.True(t, allowlist.Allows(model), model)
	}
	require.False(t, allowlist.Allows("gpt-4.1"))
}

func TestGroupModelAllowlistFilterForListing(t *testing.T) {
	allowlist := GroupRuntimeModelAllowlist{Enabled: true, Models: []string{"gpt-5-mini", "gpt-5-*"}}
	got := allowlist.FilterForListing([]string{"gpt-5-4", "gpt-5-mini", "gpt-4.1"})
	require.Equal(t, []string{"gpt-5-mini", "gpt-5-4"}, got)
}
