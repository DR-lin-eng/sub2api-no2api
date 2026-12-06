package settings

import (
	"context"
	"testing"

	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestCyberPolicySettingsKeepLastValidListOnParseError(t *testing.T) {
	repo := &fakeSettingRepo{vals: map[string]string{domain.SettingKeyCyberPolicyUserAllowlist: "7,bad"}}
	settings := NewSettingService(repo, nil)
	settings.cyberSessionBlockRuntimeCache.Store(&CachedCyberSessionBlockRuntime{
		allowlistedUsers: map[int64]struct{}{7: {}},
	})
	require.True(t, settings.IsCyberPolicyUserAllowlisted(context.Background(), 7),
		"a malformed save must not silently re-enable penalties for trusted users")
}
