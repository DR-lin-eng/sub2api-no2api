//go:build unit

package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	middleware2 "github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type channelMonitorGroupListerStub struct {
	groups []service.Group
	calls  []int64
}

func (s *channelMonitorGroupListerStub) GetAvailableGroups(_ context.Context, userID int64) ([]service.Group, error) {
	s.calls = append(s.calls, userID)
	return s.groups, nil
}

func newScopeTestContext(t *testing.T, scopeOn bool, role string, userID int64) (*ChannelMonitorUserHandler, *channelMonitorGroupListerStub, *gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	values := map[string]string{service.SettingKeyChannelMonitorEnabled: "true"}
	if scopeOn {
		values[service.SettingKeyChannelMonitorUserGroupScope] = "true"
	}
	settingService := service.NewSettingService(&channelMonitorPublicSettingRepoStub{values: values}, &config.Config{})
	h := NewChannelMonitorUserHandler(nil, settingService)
	lister := &channelMonitorGroupListerStub{groups: []service.Group{{ID: 3}, {ID: 9}}}
	h.groupLister = lister
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/channel-monitors", nil)
	if userID > 0 {
		c.Set(string(middleware2.ContextKeyUser), middleware2.AuthSubject{UserID: userID})
	}
	if role != "" {
		c.Set(string(middleware2.ContextKeyUserRole), role)
	}
	return h, lister, c, recorder
}

func TestChannelMonitorViewerScopeDefaultsToUnrestricted(t *testing.T) {
	h, lister, c, _ := newScopeTestContext(t, false, service.RoleUser, 42)
	scope, ok := h.viewerScope(c)
	require.True(t, ok)
	require.Nil(t, scope)
	require.Empty(t, lister.calls)
}

func TestChannelMonitorViewerScopeUsesAvailableGroups(t *testing.T) {
	h, lister, c, _ := newScopeTestContext(t, true, service.RoleUser, 42)
	scope, ok := h.viewerScope(c)
	require.True(t, ok)
	require.NotNil(t, scope)
	require.Contains(t, scope.AllowedGroupIDs, int64(3))
	require.Contains(t, scope.AllowedGroupIDs, int64(9))
	require.Equal(t, []int64{42}, lister.calls)
}

func TestChannelMonitorViewerScopeAdminBypassesAndMissingUserFailsClosed(t *testing.T) {
	h, lister, c, _ := newScopeTestContext(t, true, service.RoleAdmin, 1)
	scope, ok := h.viewerScope(c)
	require.True(t, ok)
	require.Nil(t, scope)
	require.Empty(t, lister.calls)

	h, _, c, recorder := newScopeTestContext(t, true, service.RoleUser, 0)
	_, ok = h.viewerScope(c)
	require.False(t, ok)
	require.Equal(t, http.StatusUnauthorized, recorder.Code)
}
