package crssync

import (
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestBuildSelectedSet(t *testing.T) {
	tests := []struct {
		name     string
		ids      []string
		wantNil  bool
		wantSize int
	}{
		{
			name:    "nil input returns nil (backward compatible: create all)",
			ids:     nil,
			wantNil: true,
		},
		{
			name:     "empty slice returns empty map (create none)",
			ids:      []string{},
			wantNil:  false,
			wantSize: 0,
		},
		{
			name:     "single ID",
			ids:      []string{"abc-123"},
			wantNil:  false,
			wantSize: 1,
		},
		{
			name:     "multiple IDs",
			ids:      []string{"a", "b", "c"},
			wantNil:  false,
			wantSize: 3,
		},
		{
			name:     "duplicate IDs are deduplicated",
			ids:      []string{"a", "a", "b"},
			wantNil:  false,
			wantSize: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := buildSelectedSet(tt.ids)
			if tt.wantNil {
				if got != nil {
					t.Errorf("buildSelectedSet(%v) = %v, want nil", tt.ids, got)
				}
				return
			}
			if got == nil {
				t.Fatalf("buildSelectedSet(%v) = nil, want non-nil map", tt.ids)
			}
			if len(got) != tt.wantSize {
				t.Errorf("buildSelectedSet(%v) has %d entries, want %d", tt.ids, len(got), tt.wantSize)
			}
			// Verify all unique IDs are present
			for _, id := range tt.ids {
				if _, ok := got[id]; !ok {
					t.Errorf("buildSelectedSet(%v) missing key %q", tt.ids, id)
				}
			}
		})
	}
}

func TestShouldCreateAccount(t *testing.T) {
	tests := []struct {
		name        string
		crsID       string
		selectedSet map[string]struct{}
		want        bool
	}{
		{
			name:        "nil set allows all (backward compatible)",
			crsID:       "any-id",
			selectedSet: nil,
			want:        true,
		},
		{
			name:        "empty set blocks all",
			crsID:       "any-id",
			selectedSet: map[string]struct{}{},
			want:        false,
		},
		{
			name:        "ID in set is allowed",
			crsID:       "abc-123",
			selectedSet: map[string]struct{}{"abc-123": {}, "def-456": {}},
			want:        true,
		},
		{
			name:        "ID not in set is blocked",
			crsID:       "xyz-789",
			selectedSet: map[string]struct{}{"abc-123": {}, "def-456": {}},
			want:        false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := shouldCreateAccount(tt.crsID, tt.selectedSet)
			if got != tt.want {
				t.Errorf("shouldCreateAccount(%q, %v) = %v, want %v",
					tt.crsID, tt.selectedSet, got, tt.want)
			}
		})
	}
}

func TestReconcileCRSUpstreamBillingProbeExtra(t *testing.T) {
	remote := map[string]any{
		"crs_account_id": "remote-1",
		domain.UpstreamBillingProbeEnabledExtraKey: true,
		domain.UpstreamBillingProbeExtraKey:        map[string]any{"status": "remote"},
	}

	t.Run("create drops remote managed fields", func(t *testing.T) {
		extra := MergeMap(nil, remote)
		ReconcileCRSUpstreamBillingProbeExtra(nil, domain.PlatformOpenAI, domain.AccountTypeAPIKey, map[string]any{"api_key": "new"}, extra)
		require.NotContains(t, extra, domain.UpstreamBillingProbeEnabledExtraKey)
		require.NotContains(t, extra, domain.UpstreamBillingProbeExtraKey)
	})

	existing := &domain.Account{
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeAPIKey,
		Credentials: map[string]any{"api_key": "local", "base_url": "http://127.0.0.1:8080"},
		Extra: map[string]any{
			domain.UpstreamBillingProbeEnabledExtraKey:    false,
			domain.UpstreamBillingRateSyncEnabledExtraKey: true,
			domain.UpstreamBillingProbeExtraKey:           map[string]any{"status": "local"},
		},
	}

	t.Run("same identity keeps local state", func(t *testing.T) {
		extra := MergeMap(existing.Extra, remote)
		ReconcileCRSUpstreamBillingProbeExtra(existing, existing.Platform, existing.Type, MergeMap(existing.Credentials, nil), extra)
		require.Equal(t, false, extra[domain.UpstreamBillingProbeEnabledExtraKey])
		require.Equal(t, true, extra[domain.UpstreamBillingRateSyncEnabledExtraKey])
		require.Equal(t, map[string]any{"status": "local"}, extra[domain.UpstreamBillingProbeExtraKey])
	})

	t.Run("identity change keeps enabled and clears snapshot", func(t *testing.T) {
		extra := MergeMap(existing.Extra, remote)
		ReconcileCRSUpstreamBillingProbeExtra(existing, domain.PlatformOpenAI, domain.AccountTypeAPIKey, map[string]any{"api_key": "changed"}, extra)
		require.Equal(t, false, extra[domain.UpstreamBillingProbeEnabledExtraKey])
		require.Equal(t, true, extra[domain.UpstreamBillingRateSyncEnabledExtraKey])
		require.NotContains(t, extra, domain.UpstreamBillingProbeExtraKey)
	})

	for _, target := range []struct {
		name     string
		platform string
		typeName string
	}{
		{name: "anthropic oauth", platform: domain.PlatformAnthropic, typeName: domain.AccountTypeOAuth},
		{name: "openai oauth", platform: domain.PlatformOpenAI, typeName: domain.AccountTypeOAuth},
		{name: "gemini oauth", platform: domain.PlatformGemini, typeName: domain.AccountTypeOAuth},
	} {
		t.Run(target.name+" removes inapplicable state", func(t *testing.T) {
			extra := MergeMap(existing.Extra, remote)
			ReconcileCRSUpstreamBillingProbeExtra(existing, target.platform, target.typeName, existing.Credentials, extra)
			require.NotContains(t, extra, domain.UpstreamBillingProbeEnabledExtraKey)
			require.NotContains(t, extra, domain.UpstreamBillingProbeExtraKey)
		})
	}

	for _, target := range []struct {
		name     string
		platform string
	}{
		{name: "anthropic api key", platform: domain.PlatformAnthropic},
		{name: "gemini api key", platform: domain.PlatformGemini},
	} {
		t.Run(target.name+" keeps switches and clears stale snapshot", func(t *testing.T) {
			extra := MergeMap(existing.Extra, remote)
			ReconcileCRSUpstreamBillingProbeExtra(existing, target.platform, domain.AccountTypeAPIKey, existing.Credentials, extra)
			require.Equal(t, false, extra[domain.UpstreamBillingProbeEnabledExtraKey])
			require.Equal(t, true, extra[domain.UpstreamBillingRateSyncEnabledExtraKey])
			require.NotContains(t, extra, domain.UpstreamBillingProbeExtraKey)
		})
	}
}
