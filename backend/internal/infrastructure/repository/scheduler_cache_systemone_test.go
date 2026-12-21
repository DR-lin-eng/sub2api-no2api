//go:build unit

package repository

import (
	"encoding/json"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/stretchr/testify/require"
)

func TestSystemOneSchedulerSnapshotPreservesExactAllowlist(t *testing.T) {
	for _, platform := range []string{service.PlatformOllamaCloud, service.PlatformTypeSafe, service.PlatformOpenAI} {
		src := service.Account{Platform: platform, Type: service.AccountTypeAPIKey, Extra: map[string]any{"allowed_models": []any{" clef-2 ", "clef-2"}, "other": "secret"}}
		_, raw, err := marshalSchedulerCacheAccount(src)
		require.NoError(t, err)
		var decoded service.Account
		require.NoError(t, json.Unmarshal(raw, &decoded))
		require.NotContains(t, decoded.Extra, "other")
		if platform == service.PlatformOpenAI {
			require.NotContains(t, decoded.Extra, "allowed_models")
			continue
		}
		require.True(t, decoded.IsModelSupported("clef-2"))
		require.False(t, decoded.IsModelSupported("jev-latest"))
		require.False(t, decoded.IsModelSupported("unpriced"))
	}
}

func TestSystemOneLegacySchedulerMetadataRollingUpgrade(t *testing.T) {
	cache, mr := newSchedulerCacheUnitWithRedis(t)
	cache.mgetChunkSize = 1
	for _, platform := range []string{service.PlatformOllamaCloud, service.PlatformTypeSafe} {
		a := service.Account{ID: 118, Platform: platform, Type: service.AccountTypeAPIKey, Extra: map[string]any{"allowed_models": []string{"clef-2"}, "unrelated": "private"}}
		full, meta, err := marshalSchedulerCacheAccount(a)
		require.NoError(t, err)
		legacy := buildSchedulerMetadataAccount(a)
		legacy.Extra = nil
		old, err := json.Marshal(legacy)
		require.NoError(t, err)
		key := schedulerAccountKey("118")
		require.NoError(t, mr.Set(key, string(full)))
		decode := func(raw []byte) ([]*service.Account, bool, error) {
			return cache.decodeSchedulerAccounts(t.Context(), []string{"118"}, []any{string(raw)}, []any{nil})
		}
		accounts, hit, err := decode(old)
		require.NoError(t, err)
		require.True(t, hit)
		require.NotContains(t, accounts[0].Extra, "unrelated")
		require.True(t, accounts[0].IsModelSupported("clef-2"))
		require.False(t, accounts[0].IsModelSupported("jev-latest"))
		mr.Del(key)
		_, hit, err = decode(old)
		require.NoError(t, err)
		require.False(t, hit)
		_, hit, err = decode(meta)
		require.NoError(t, err)
		require.True(t, hit, "new metadata must not require the full cache")
		a.Extra = nil
		_, meta, err = marshalSchedulerCacheAccount(a)
		require.NoError(t, err)
		accounts, hit, err = decode(meta)
		require.NoError(t, err)
		require.True(t, hit)
		require.Equal(t, platform == service.PlatformTypeSafe, accounts[0].IsModelSupported("jev-latest"))
	}
}
