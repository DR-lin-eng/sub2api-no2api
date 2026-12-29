//go:build unit

package routing

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/stretchr/testify/require"
)

type pricingGroups struct {
	ports.GroupRepository
	groups map[int64]*domain.Group
}

func (r *pricingGroups) GetByIDLite(_ context.Context, id int64) (*domain.Group, error) {
	if group := r.groups[id]; group != nil {
		return group, nil
	}
	return nil, domain.ErrGroupNotFound
}

type pricingAccounts struct {
	ports.AccountRepository
	byGroup map[int64][]domain.Account
	calls   []int64
	fail    int64
}

func (r *pricingAccounts) ListModelAvailabilityCandidates(_ context.Context, id *int64, platforms []string, all bool) ([]domain.Account, error) {
	if id == nil || *id <= 0 || len(platforms) == 0 || all {
		return nil, errors.New("unscoped lookup")
	}
	r.calls = append(r.calls, *id)
	if *id == r.fail {
		return nil, errors.New("unavailable")
	}
	return r.byGroup[*id], nil
}

func pricingFixture() (*ChannelPricingCatalog, *pricingGroups, *pricingAccounts) {
	groups := &pricingGroups{groups: map[int64]*domain.Group{
		1: {ID: 1, Platform: domain.PlatformMultimodal, Status: domain.StatusActive, IsExclusive: true},
		2: {ID: 2, Platform: domain.PlatformComposite, Status: domain.StatusActive},
		3: {ID: 3, Platform: domain.PlatformOpenAI, Status: domain.StatusActive},
		4: {ID: 4, Platform: domain.PlatformMultimodal, Status: domain.StatusDisabled},
	}}
	accounts := &pricingAccounts{byGroup: map[int64][]domain.Account{}}
	resolver := NewCompositeRouteResolver(compositeRouteRepoStub{routes: []domain.CompositeModelRoute{
		{GroupID: 2, PublicModel: "route", UpstreamModel: "actual", TargetPlatform: domain.PlatformOpenAI, Enabled: true, Endpoint: "any"},
		{GroupID: 2, PublicModel: "off", UpstreamModel: "actual", TargetPlatform: domain.PlatformOpenAI, Enabled: false},
	}})
	return NewChannelPricingCatalog(NewChannelService(&mockChannelRepository{}, groups, nil, nil), accounts, resolver), groups, accounts
}

func TestChannelPricingPreviewScopesAndAliases(t *testing.T) {
	s, groups, accounts := pricingFixture()
	groups.groups[1].ModelAllowlist = domain.GroupRuntimeModelAllowlist{Enabled: true, Models: []string{"Movie", "public-*", "电影 2"}}
	accounts.byGroup[1] = []domain.Account{
		plazaMediaProvider(domain.ThirdPartyVideoProtocol, map[string]any{"Movie": "internal", "secret": "unlisted", "clip": "real", "电影 2": "other"}, map[string]any{"private": map[string]any{}}),
		{Platform: domain.PlatformOpenAI, Credentials: map[string]any{"model_mapping": map[string]any{"stray": "stray"}}},
	}
	accounts.byGroup[2] = []domain.Account{
		plazaMediaProvider("relay", nil, map[string]any{"movie": map[string]any{}, "汉字 4K": map[string]any{}}),
		{Platform: domain.PlatformOpenAI, Credentials: map[string]any{"model_mapping": map[string]any{"Movie": "shared", "actual": "target", "other-*": "private"}}},
	}
	accounts.byGroup[3] = []domain.Account{{Platform: domain.PlatformOpenAI, Credentials: map[string]any{"model_mapping": map[string]any{"outside": "ignore"}}}}
	draft := ChannelPricingDraft{ChannelID: 9, BillingModelSource: domain.BillingModelSourceChannelMapped, Sections: []PricingDraftSection{
		{Platform: domain.PlatformMultimodal, GroupIDs: []int64{2, 1, 1}, Mapping: map[string]string{"public-a": "clip", "public-b": "clip"}},
		{Platform: domain.PlatformOpenAI, GroupIDs: []int64{2}},
	}}
	got, err := s.Preview(t.Context(), draft)
	require.NoError(t, err)
	require.Equal(t, []int64{1, 2}, accounts.calls)
	require.Equal(t, []PricingCandidate{
		{Platform: "multimodal", Model: "Movie", GroupIDs: []int64{1, 2}},
		{Platform: "multimodal", Model: "clip", GroupIDs: []int64{1}, Aliases: []string{"public-a", "public-b"}},
		{Platform: "multimodal", Model: "汉字 4K", GroupIDs: []int64{2}},
		{Platform: "multimodal", Model: "电影 2", GroupIDs: []int64{1}},
		{Platform: "openai", Model: "Movie", GroupIDs: []int64{2}},
		{Platform: "openai", Model: "actual", GroupIDs: []int64{2}, Aliases: []string{"route"}},
	}, got)
}

func TestChannelPricingPreviewUsesDraftBillingSource(t *testing.T) {
	s, groups, accounts := pricingFixture()
	groups.groups[3].ModelAllowlist = domain.GroupRuntimeModelAllowlist{Enabled: true, Models: []string{"team-chat"}}
	for _, upstream := range []string{"vendor-a", "vendor-b"} {
		accounts.byGroup[3] = append(accounts.byGroup[3], domain.Account{Platform: "openai", Type: domain.AccountTypeAPIKey,
			Credentials: map[string]any{"model_mapping": map[string]any{"gpt-real": upstream}}})
	}
	for _, tc := range []struct {
		source string
		want   []string
	}{
		{"requested", []string{"team-chat"}}, {"channel_mapped", []string{"gpt-real"}},
		{"response_model", []string{"gpt-real"}}, {"upstream", []string{"vendor-a", "vendor-b"}},
	} {
		t.Run(tc.source, func(t *testing.T) {
			draft := ChannelPricingDraft{BillingModelSource: tc.source, Sections: []PricingDraftSection{
				{Platform: "openai", GroupIDs: []int64{3}, Mapping: map[string]string{"team-*": "gpt-real"}},
			}}
			got, err := s.Preview(t.Context(), draft)
			require.NoError(t, err)
			var ids []string
			for _, item := range got {
				ids = append(ids, item.Model)
			}
			require.Equal(t, tc.want, ids)
		})
	}
}

func TestChannelPricingPreviewDynamicCatalog(t *testing.T) {
	s, groups, accounts := pricingFixture()
	draft := ChannelPricingDraft{BillingModelSource: "requested", Sections: []PricingDraftSection{{Platform: "multimodal", GroupIDs: []int64{1}}}}
	accounts.byGroup[1] = []domain.Account{
		plazaMediaProvider("relay", nil, nil),
		plazaMediaProvider(domain.ThirdPartyVideoProtocol, nil, map[string]any{"video": map[string]any{}, "picture": map[string]any{"output_modalities": []string{"image"}}}),
		plazaMediaProvider("relay", map[string]any{"a-*": "x"}, nil),
	}
	got, err := s.Preview(t.Context(), draft)
	require.NoError(t, err)
	require.Equal(t, []PricingCandidate{{Platform: "multimodal", Model: "video", GroupIDs: []int64{1}}}, got)
	groups.groups[1].ModelsListConfig = domain.GroupModelsListConfig{Enabled: true, Models: []string{"a-one", "a-two", "not-there"}}
	got, err = s.Preview(t.Context(), draft)
	require.NoError(t, err)
	require.Equal(t, []PricingCandidate{{Platform: "multimodal", Model: "a-one", GroupIDs: []int64{1}}, {Platform: "multimodal", Model: "a-two", GroupIDs: []int64{1}}}, got)
	accounts.byGroup[1] = nil
	got, err = s.Preview(t.Context(), draft)
	require.NoError(t, err)
	require.NotNil(t, got)
	require.Empty(t, got)
	draft.Sections = []PricingDraftSection{{Platform: "openai", GroupIDs: []int64{3}}}
	accounts.byGroup[3] = []domain.Account{
		{Platform: "openai", Type: "oauth", Extra: map[string]any{domain.OAuthSupportedModelsExtraKey: []string{"gpt-5.5", "gpt-5.4"}}},
		{Platform: "openai", Type: "apikey", Extra: map[string]any{modelcatalog.ExtraKey: map[string]any{"version": 1, "models": map[string]any{"my-model": map[string]any{}}}}},
	}
	got, err = s.Preview(t.Context(), draft)
	require.NoError(t, err)
	require.Equal(t, []PricingCandidate{{Platform: "openai", Model: "gpt-5.4", GroupIDs: []int64{3}}, {Platform: "openai", Model: "my-model", GroupIDs: []int64{3}}}, got)
}

func TestChannelPricingPreviewNoPartialResult(t *testing.T) {
	s, _, accounts := pricingFixture()
	draft := ChannelPricingDraft{BillingModelSource: "channel_mapped", Sections: []PricingDraftSection{{Platform: "multimodal", GroupIDs: []int64{1, 2}}}}
	accounts.byGroup[1] = []domain.Account{plazaMediaProvider("relay", map[string]any{"movie": "target"}, nil)}
	accounts.fail = 2
	got, err := s.Preview(t.Context(), draft)
	require.Error(t, err)
	require.Nil(t, got)
	for _, id := range []int64{0, -1, 3, 4, 42} {
		draft.Sections[0].GroupIDs = []int64{id}
		got, err = s.Preview(t.Context(), draft)
		require.Error(t, err)
		require.Nil(t, got)
	}
	draft.Sections[0].GroupIDs = []int64{1}
	s.channels.repo = &mockChannelRepository{getGroupsInOtherChannelsFn: func(_ context.Context, id int64, ids []int64) ([]int64, error) {
		require.Zero(t, id)
		return ids, nil
	}}
	got, err = s.Preview(t.Context(), draft)
	require.ErrorIs(t, err, ErrGroupAlreadyInChannel)
	require.Nil(t, got)
}

func TestChannelPricingPreviewDoesNotTruncateOrSplitNames(t *testing.T) {
	s, _, accounts := pricingFixture()
	mapping := map[string]any{"Claude-Opus-4.6": "a", "claude-opus-4-6": "b"}
	for i := range 225 {
		mapping[fmt.Sprintf("model %03d", i)] = "x"
	}
	accounts.byGroup[1] = []domain.Account{plazaMediaProvider("relay", mapping, nil)}
	result, err := s.Preview(t.Context(), ChannelPricingDraft{BillingModelSource: "requested", Sections: []PricingDraftSection{{Platform: "multimodal", GroupIDs: []int64{1}}}})
	require.NoError(t, err)
	require.Len(t, result, 226)
	require.Equal(t, "model 224", result[225].Model)
}
