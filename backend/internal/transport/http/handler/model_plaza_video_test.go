//go:build unit

package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/identity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type plazaVideoGroupRepo struct{ ports.GroupRepository }

func (plazaVideoGroupRepo) ListActive(context.Context) ([]domain.Group, error) {
	return []domain.Group{
		{ID: 7, Name: "VIP studio", Platform: domain.PlatformMultimodal, IsExclusive: true, RateMultiplier: 1},
		{ID: 8, Name: "Other studio", Platform: domain.PlatformMultimodal, IsExclusive: true, RateMultiplier: 1},
	}, nil
}

type plazaVideoUserRepo struct{ ports.UserRepository }

func (plazaVideoUserRepo) GetByID(_ context.Context, id int64) (*domain.User, error) {
	user := &domain.User{ID: id}
	if id == 1 {
		user.AllowedGroups = []int64{7}
	}
	return user, nil
}

type plazaVideoSubscriptions struct {
	ports.UserSubscriptionRepository
}

func (plazaVideoSubscriptions) ListActiveByUserID(_ context.Context, id int64) ([]domain.UserSubscription, error) {
	if id == 3 {
		return []domain.UserSubscription{{GroupID: 8}}, nil
	}
	return nil, nil
}

func TestModelPlazaExclusiveVideoVisibility(t *testing.T) {
	account := func(public string) domain.Account {
		return domain.Account{Platform: domain.PlatformMultimodal, Type: domain.AccountTypeAPIKey,
			Credentials: map[string]any{"media_protocol": domain.ThirdPartyVideoProtocol,
				"model_mapping": map[string]any{public: "private-upstream"}, "api_key": "private-key"}}
	}
	repo := &gatewayModelsAccountRepoStub{byGroup: map[int64][]domain.Account{
		7: {account("movie")}, 8: {account("other-clip")},
	}}
	cfg := &config.Config{}
	h := NewModelPlazaHandler(
		routing.NewChannelService(&poolAttemptFakeChannelRepo{}, plazaVideoGroupRepo{}, nil, nil),
		newGatewayModelsHandlerForTest(repo).gatewayService,
		identity.NewAPIKeyService(nil, plazaVideoUserRepo{}, nil, plazaVideoSubscriptions{}, nil, nil, cfg),
		settings.NewSettingService(&settingHandlerPublicRepoStub{values: map[string]string{domain.SettingKeyModelPlazaEnabled: "true"}}, cfg),
		nil,
	)
	for _, query := range []string{"?compact=1", ""} {
		// Reuse a single snapshot across anonymous, explicitly granted, ungranted
		// and subscribed viewers, including another anonymous visit after login.
		for _, id := range []int64{0, 1, 2, 3, 0} {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/model-plaza"+query, nil)
			if id != 0 {
				c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: id})
			}
			h.Get(c)
			require.Equal(t, http.StatusOK, w.Code)
			body := w.Body.String()
			require.NotContains(t, body, "private-")
			if id == 0 {
				require.Contains(t, w.Header().Get("Cache-Control"), "public")
				require.NotEmpty(t, w.Header().Get("ETag"))
			} else {
				require.Equal(t, "private, no-store", w.Header().Get("Cache-Control"))
				require.Empty(t, w.Header().Get("ETag"))
			}
			if id != 1 {
				require.NotContains(t, body, "movie")
				require.NotContains(t, body, "VIP studio")
			}
			if id != 3 {
				require.NotContains(t, body, "other-clip")
				require.NotContains(t, body, "Other studio")
			}
			groups := gjson.Get(body, "data.groups").Array()
			want := map[int64]string{1: "movie", 3: "other-clip"}[id]
			if want == "" {
				require.Empty(t, groups)
				continue
			}
			require.Len(t, groups, 1, "viewer %d, %s", id, query)
			require.Equal(t, want, groups[0].Get("models.0.name").String())
			require.True(t, groups[0].Get("models.0.supports_video").Bool())
		}
	}
	require.Equal(t, 2, repo.queries, "one schedulable account snapshot per group")
}
