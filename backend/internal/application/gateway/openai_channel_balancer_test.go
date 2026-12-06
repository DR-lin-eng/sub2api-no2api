package gateway

import (
	"fmt"
	"testing"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func openAIChannelTestCandidate(id int64, baseURL string, score float64) gatewayprotocol.OpenAIAccountCandidateScore {
	return gatewayprotocol.OpenAIAccountCandidateScore{
		Account: &domain.Account{
			ID:          id,
			Platform:    domain.PlatformOpenAI,
			Type:        domain.AccountTypeAPIKey,
			Concurrency: 4,
			Credentials: map[string]any{"base_url": baseURL},
		},
		LoadInfo: &domain.AccountLoadInfo{AccountID: id, LoadRate: 10},
		Score:    score,
	}
}

func TestOpenAIUpstreamChannelKeyNormalizesAPIKeyEndpoint(t *testing.T) {
	left := openAIChannelTestCandidate(1, " HTTPS://Relay.Example.com:443/v1/?token=ignored ", 1).Account
	right := openAIChannelTestCandidate(2, "https://relay.example.com", 1).Account

	require.Equal(t, appscheduler.OpenAIUpstreamChannelKey(left), appscheduler.OpenAIUpstreamChannelKey(right))

	oauthLeft := &domain.Account{ID: 3, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
	oauthRight := &domain.Account{ID: 4, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
	require.NotEqual(t, appscheduler.OpenAIUpstreamChannelKey(oauthLeft), appscheduler.OpenAIUpstreamChannelKey(oauthRight))
}

func TestNormalizeOpenAIUpstreamEndpointFastPathMatchesURLSemantics(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{name: "https default port and v1", raw: " HTTPS://Relay.Example.com:443/v1/?token=ignored ", want: "https://relay.example.com"},
		{name: "http default port", raw: "http://Relay.Example.com:80/", want: "http://relay.example.com"},
		{name: "non default port and path", raw: "https://Relay.Example.com:8443/proxy/v1", want: "https://relay.example.com:8443/proxy"},
		{name: "query without path", raw: "https://Relay.Example.com?token=ignored", want: "https://relay.example.com"},
		{name: "ipv6 fallback", raw: "https://[2001:db8::1]:443/v1", want: "https://[2001:db8::1]"},
		{name: "userinfo fallback", raw: "https://user:pass@Relay.Example.com:443/v1", want: "https://relay.example.com"},
		{name: "escaped path fallback", raw: "https://Relay.Example.com/proxy%20path/v1", want: "https://relay.example.com/proxy%20path"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, appscheduler.NormalizeOpenAIUpstreamEndpoint(tt.raw))
		})
	}
}

func TestSelectTopKOpenAICandidatesByChannelPreservesChannelDiversity(t *testing.T) {
	candidates := []gatewayprotocol.OpenAIAccountCandidateScore{
		openAIChannelTestCandidate(11, "https://channel-a.example/v1", 10),
		openAIChannelTestCandidate(12, "https://channel-a.example/v1/", 9),
		openAIChannelTestCandidate(13, "https://channel-a.example/v1", 8),
		openAIChannelTestCandidate(21, "https://channel-b.example/v1", 7),
	}

	top2 := appscheduler.SelectTopKOpenAICandidatesByChannel(candidates, 2)
	require.Len(t, top2, 2)
	require.Equal(t, int64(11), top2[0].Account.ID)
	require.Equal(t, int64(21), top2[1].Account.ID)
}

func TestSelectTopKOpenAICandidatesByChannelPreservesPriorityBeforeChannelDiversity(t *testing.T) {
	highPriorityFirst := openAIChannelTestCandidate(31, "https://channel-a.example/v1", 10)
	highPrioritySecond := openAIChannelTestCandidate(32, "https://channel-a.example/v1", 9)
	lowPriorityOtherChannel := openAIChannelTestCandidate(41, "https://channel-b.example/v1", 100)
	highPriorityFirst.Account.Priority = 0
	highPrioritySecond.Account.Priority = 0
	lowPriorityOtherChannel.Account.Priority = 100

	top2 := appscheduler.SelectTopKOpenAICandidatesByChannel([]gatewayprotocol.OpenAIAccountCandidateScore{
		highPriorityFirst,
		highPrioritySecond,
		lowPriorityOtherChannel,
	}, 2)

	require.Len(t, top2, 2)
	require.Equal(t, []int64{31, 32}, []int64{top2[0].Account.ID, top2[1].Account.ID})
}

func TestBuildOpenAIWeightedSelectionOrderCrossesChannelsBeforeSameChannelRetry(t *testing.T) {
	candidates := []gatewayprotocol.OpenAIAccountCandidateScore{
		openAIChannelTestCandidate(101, "https://channel-a.example/v1", 5),
		openAIChannelTestCandidate(102, "https://channel-a.example/v1", 5),
		openAIChannelTestCandidate(201, "https://channel-b.example/v1", 5),
		openAIChannelTestCandidate(202, "https://channel-b.example/v1", 5),
	}
	req := domain.OpenAIAccountScheduleRequest{GroupID: testutil.Int64PtrForTest(9), SessionHash: "channel-retry-order"}

	order := appscheduler.BuildOpenAIWeightedSelectionOrder(candidates, req)
	require.Len(t, order, len(candidates))
	require.NotEqual(t, appscheduler.OpenAIUpstreamChannelKey(order[0].Account), appscheduler.OpenAIUpstreamChannelKey(order[1].Account))
	require.NotEqual(t, appscheduler.OpenAIUpstreamChannelKey(order[2].Account), appscheduler.OpenAIUpstreamChannelKey(order[3].Account))
}

func TestBuildOpenAIWeightedSelectionOrderModeratesChannelCardinalityBias(t *testing.T) {
	candidates := make([]gatewayprotocol.OpenAIAccountCandidateScore, 0, 6)
	for i := int64(1); i <= 5; i++ {
		candidates = append(candidates, openAIChannelTestCandidate(i, "https://large-channel.example/v1", 5))
	}
	candidates = append(candidates, openAIChannelTestCandidate(100, "https://small-channel.example/v1", 5))

	const samples = 600
	smallChannelSelections := 0
	for i := 0; i < samples; i++ {
		req := domain.OpenAIAccountScheduleRequest{
			GroupID:     testutil.Int64PtrForTest(9),
			SessionHash: fmt.Sprintf("channel-distribution-%d", i),
		}
		order := appscheduler.BuildOpenAIWeightedSelectionOrder(candidates, req)
		if order[0].Account.ID == 100 {
			smallChannelSelections++
		}
	}

	// Linear per-account weighting would give the small channel about 1/6 of
	// traffic. Channel-aware square-root capacity keeps it materially above 20%.
	require.Greater(t, smallChannelSelections, samples/5)
	require.Less(t, smallChannelSelections, samples/2)
}

func TestBuildOpenAIWeightedSelectionOrderUsesLoadFactorWithinOneChannel(t *testing.T) {
	highShare := openAIChannelTestCandidate(110, "https://same-channel.example/v1", 5)
	lowShare := openAIChannelTestCandidate(120, "https://same-channel.example/v1", 5)
	highLoadFactor := 16
	lowLoadFactor := 1
	highShare.Account.LoadFactor = &highLoadFactor
	lowShare.Account.LoadFactor = &lowLoadFactor
	highShare.LoadInfo.CurrentConcurrency = 0
	lowShare.LoadInfo.CurrentConcurrency = 0

	const samples = 4000
	highSelections := 0
	for i := 0; i < samples; i++ {
		order := appscheduler.BuildOpenAIWeightedSelectionOrder(
			[]gatewayprotocol.OpenAIAccountCandidateScore{highShare, lowShare},
			domain.OpenAIAccountScheduleRequest{SessionHash: fmt.Sprintf("load-factor-one-channel-%d", i)},
		)
		if order[0].Account.ID == highShare.Account.ID {
			highSelections++
		}
	}

	share := float64(highSelections) / samples
	require.InDelta(t, 16.0/17.0, share, 0.03)
}

func TestInterleaveOpenAIAPIKeyChannelsByLoad(t *testing.T) {
	items := []AccountWithLoad{
		{
			account:  openAIChannelTestCandidate(301, "https://channel-a.example/v1", 1).Account,
			loadInfo: &domain.AccountLoadInfo{AccountID: 301, LoadRate: 5},
		},
		{
			account:  openAIChannelTestCandidate(302, "https://channel-a.example/v1", 1).Account,
			loadInfo: &domain.AccountLoadInfo{AccountID: 302, LoadRate: 5},
		},
		{
			account:  openAIChannelTestCandidate(401, "https://channel-b.example/v1", 1).Account,
			loadInfo: &domain.AccountLoadInfo{AccountID: 401, LoadRate: 5},
		},
	}

	ordered := interleaveOpenAIAPIKeyChannelsByLoad(items)
	require.Len(t, ordered, len(items))
	require.NotEqual(t, appscheduler.OpenAIUpstreamChannelKey(ordered[0].account), appscheduler.OpenAIUpstreamChannelKey(ordered[1].account))
}

func TestInterleaveOpenAIAPIKeyChannelsByLoadPreservesPriorityAndLoad(t *testing.T) {
	highPriorityFirst := openAIChannelTestCandidate(411, "https://channel-a.example/v1", 1).Account
	highPrioritySecond := openAIChannelTestCandidate(412, "https://channel-a.example/v1", 1).Account
	lowPriority := openAIChannelTestCandidate(421, "https://channel-b.example/v1", 1).Account
	lowPriority.Priority = 1
	items := []AccountWithLoad{
		{account: highPriorityFirst, loadInfo: &domain.AccountLoadInfo{AccountID: 411, LoadRate: 5}},
		{account: highPrioritySecond, loadInfo: &domain.AccountLoadInfo{AccountID: 412, LoadRate: 5}},
		{account: lowPriority, loadInfo: &domain.AccountLoadInfo{AccountID: 421, LoadRate: 5}},
	}

	ordered := interleaveOpenAIAPIKeyChannelsByLoad(items)
	require.Equal(t, []int64{411, 412, 421}, []int64{ordered[0].account.ID, ordered[1].account.ID, ordered[2].account.ID})
}

func TestInterleaveOpenAIAPIKeyChannelsPreservesCompactTiering(t *testing.T) {
	channelAFirst := openAIChannelTestCandidate(501, "https://channel-a.example/v1", 1).Account
	channelAFirst.Extra = map[string]any{"openai_compact_supported": true}
	channelASecond := openAIChannelTestCandidate(502, "https://channel-a.example/v1", 1).Account
	channelASecond.Extra = map[string]any{"openai_compact_supported": true}
	channelBUnknown := openAIChannelTestCandidate(601, "https://channel-b.example/v1", 1).Account

	interleaved := interleaveOpenAIAPIKeyChannels([]*domain.Account{channelAFirst, channelASecond, channelBUnknown})
	require.NotEqual(t, appscheduler.OpenAIUpstreamChannelKey(interleaved[0]), appscheduler.OpenAIUpstreamChannelKey(interleaved[1]))

	prioritized := prioritizeOpenAICompactAccounts(interleaved)
	require.Equal(t, int64(501), prioritized[0].ID)
	require.Equal(t, int64(502), prioritized[1].ID)
	require.Equal(t, int64(601), prioritized[2].ID)
}

func TestInterleaveOpenAIAPIKeyChannelsPreservesPriority(t *testing.T) {
	highPriorityFirst := openAIChannelTestCandidate(611, "https://channel-a.example/v1", 1).Account
	highPrioritySecond := openAIChannelTestCandidate(612, "https://channel-a.example/v1", 1).Account
	lowPriority := openAIChannelTestCandidate(621, "https://channel-b.example/v1", 1).Account
	lowPriority.Priority = 1

	ordered := interleaveOpenAIAPIKeyChannels([]*domain.Account{highPriorityFirst, highPrioritySecond, lowPriority})
	require.Equal(t, []int64{611, 612, 621}, []int64{ordered[0].ID, ordered[1].ID, ordered[2].ID})
}

func TestSelectOpenAIAccountByChannelLRUUsesChannelLastUseBeforeAccountCount(t *testing.T) {
	recent := time.Now().Add(-time.Minute)
	older := time.Now().Add(-time.Hour)
	channelAUsed := openAIChannelTestCandidate(701, "https://channel-a.example/v1", 1).Account
	channelAUsed.LastUsedAt = &recent
	channelANeverUsed := openAIChannelTestCandidate(702, "https://channel-a.example/v1", 1).Account
	channelBOlder := openAIChannelTestCandidate(801, "https://channel-b.example/v1", 1).Account
	channelBOlder.LastUsedAt = &older

	selected := selectOpenAIAccountByChannelLRU([]*domain.Account{channelAUsed, channelANeverUsed, channelBOlder})
	require.Equal(t, int64(801), selected.ID)
}
