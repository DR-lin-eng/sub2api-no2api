package service

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func upstreamBillingGroupTestBody(name, description string) string {
	return `{"object":"sub2api.key_billing","schema_version":1,"billing_scope":"token",` +
		`"group_rate_multiplier":1,"resolved_rate_multiplier":1,"peak_rate_enabled":false,` +
		`"effective_rate_multiplier":1,"observed_at":"2026-07-13T01:00:00Z",` +
		`"group_name":` + name + `,"group_description":` + description + `}`
}

func TestUpstreamBillingProbeGroupSyncRequestsAndCarriesGroupText(t *testing.T) {
	for _, groupSync := range []bool{true, false} {
		account := &Account{
			ID: 31, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Concurrency: 1,
			Credentials: map[string]any{"api_key": "sk-x", "base_url": "https://upstream.example/v1"},
			Extra: map[string]any{
				UpstreamBillingProbeEnabledExtraKey:     true,
				UpstreamBillingGroupSyncEnabledExtraKey: groupSync,
			},
		}
		repo := &upstreamBillingProbeAccountRepo{accounts: map[int64]*Account{account.ID: account}}
		upstream := &httpUpstreamRecorder{resp: &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(upstreamBillingGroupTestBody(`"  Team A\n"`, `"line1\nline2"`))),
		}}
		svc := newUpstreamBillingProbeTestService(repo, upstream, &upstreamBillingProbeSettingRepo{})

		snapshot, err := svc.ProbeAccount(context.Background(), account.ID)
		require.NoError(t, err)
		require.Equal(t, UpstreamBillingProbeStatusOK, snapshot.Status)
		if groupSync {
			require.Equal(t, "group", upstream.lastReq.URL.Query().Get("include"))
			require.Equal(t, &BillingGroupInfo{Name: "Team A", Description: "line1\nline2"}, snapshot.GroupSync)
		} else {
			require.Empty(t, upstream.lastReq.URL.RawQuery)
			require.Nil(t, snapshot.GroupSync)
		}
		require.NotContains(t, decodeUpstreamBillingProbeSnapshot(account.Extra).Data, "group_name")
	}
}

func TestUpstreamBillingGroupInfoDropsUnstorableText(t *testing.T) {
	body := func(name, description string) []byte {
		return []byte(upstreamBillingGroupTestBody(name, description))
	}
	require.Equal(t, BillingGroupInfo{Name: "ok", Description: "a\tb"}, upstreamBillingGroupInfo(body(`"ok"`, `"a\tb"`)))
	require.Equal(t, BillingGroupInfo{Description: "kept"}, upstreamBillingGroupInfo(body(`"two\nlines"`, `"kept"`)))
	require.Equal(t, BillingGroupInfo{Name: "kept"}, upstreamBillingGroupInfo(body(`"kept"`, `"nul\u0000"`)))
	require.Equal(t, BillingGroupInfo{}, upstreamBillingGroupInfo(body(`"`+strings.Repeat("x", 101)+`"`, `12`)))
	require.Equal(t, BillingGroupInfo{Name: strings.Repeat("x", 100)}, upstreamBillingGroupInfo(body(`"`+strings.Repeat("x", 100)+`"`, `null`)))
}

func TestUpstreamBillingGroupSyncRequiresProbe(t *testing.T) {
	account := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Extra: map[string]any{
		UpstreamBillingGroupSyncEnabledExtraKey: true,
	}}
	require.False(t, upstreamBillingGroupSyncEnabled(account))
	account.Extra[UpstreamBillingProbeEnabledExtraKey] = true
	require.True(t, upstreamBillingGroupSyncEnabled(account))
}
