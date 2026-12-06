package settings

import (
	"context"
	"errors"
	"testing"
	"time"

	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestOpenAIRequestTimezoneRejectsInvalidNameBeforeWriting(t *testing.T) {
	repo := &gatewayTTLSettingRepo{data: map[string]string{}}
	svc := NewSettingService(repo, &config.Config{})
	for _, name := range []string{"Invalid/Timezone", "Local", "<timezone>UTC</timezone>"} {
		settings := svc.ParseSettings(repo.data)
		settings.OpenAIRequestTimezone = name
		require.ErrorContains(t, svc.UpdateSettings(context.Background(), settings), "IANA")
		require.Empty(t, repo.data)
	}
}

type timezoneReadRepo struct {
	*gatewayTTLSettingRepo
	reads int
	err   error
}

func (r *timezoneReadRepo) GetMultiple(ctx context.Context, keys []string) (map[string]string, error) {
	r.reads++
	if r.err != nil {
		return nil, r.err
	}
	return r.gatewayTTLSettingRepo.GetMultiple(ctx, keys)
}

func TestOpenAIRequestTimezoneCacheRetainsLastKnownStateOnReadFailure(t *testing.T) {
	repo := &timezoneReadRepo{gatewayTTLSettingRepo: &gatewayTTLSettingRepo{data: map[string]string{
		domain.SettingKeyOpenAIRequestTimezoneEnabled: "false",
		domain.SettingKeyOpenAIRequestTimezone:        "Asia/Tokyo",
	}}}
	svc := NewSettingService(repo, &config.Config{})
	for i := 0; i < 3; i++ {
		enabled, name := svc.GetOpenAIRequestTimezoneSettings(context.Background())
		require.False(t, enabled)
		require.Equal(t, "Asia/Tokyo", name)
	}
	require.Equal(t, 1, repo.reads)
	svc.openAIRequestTimezoneCache.Store(&CachedOpenAIRequestTimezoneSettings{
		enabled: false, timezone: "Asia/Tokyo", expiresAt: time.Now().Add(-time.Second),
	})
	repo.err = errors.New("database unavailable")
	enabled, name := svc.GetOpenAIRequestTimezoneSettings(context.Background())
	require.False(t, enabled)
	require.Equal(t, "Asia/Tokyo", name)
	require.Equal(t, 2, repo.reads)
}
