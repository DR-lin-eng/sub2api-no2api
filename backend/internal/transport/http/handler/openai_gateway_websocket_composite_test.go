package handler

import (
	"context"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/stretchr/testify/require"
)

type wsCompositeRouteRepoStub struct{ routes []service.CompositeModelRoute }

func (r *wsCompositeRouteRepoStub) ListByGroup(context.Context, int64, bool) ([]service.CompositeModelRoute, error) {
	return r.routes, nil
}
func (*wsCompositeRouteRepoStub) Create(context.Context, *service.CompositeModelRoute) error {
	return nil
}
func (*wsCompositeRouteRepoStub) Update(context.Context, *service.CompositeModelRoute) error {
	return nil
}
func (*wsCompositeRouteRepoStub) Delete(context.Context, int64) error        { return nil }
func (*wsCompositeRouteRepoStub) DeleteByGroup(context.Context, int64) error { return nil }

func TestCompositeWSModelSwitchAllowed(t *testing.T) {
	resolver := service.NewCompositeRouteResolver(&wsCompositeRouteRepoStub{routes: []service.CompositeModelRoute{{
		ID: 1, GroupID: 7, PublicModel: "team-fast", MatchType: "exact", TargetPlatform: service.PlatformOpenAI,
		UpstreamModel: "gpt-5.4-mini", Endpoint: "any", Enabled: true,
	}}})
	h := &OpenAIGatewayHandler{compositeResolver: resolver}
	composite := &service.APIKey{Group: &service.Group{ID: 7, Platform: service.PlatformComposite}}
	openAIConn := service.WithResolvedTargetPlatform(context.Background(), service.PlatformOpenAI)

	require.True(t, h.compositeWSModelSwitchAllowed(openAIConn, composite, "gpt-5.5"), "same platform without rewrite keeps the connection")
	require.False(t, h.compositeWSModelSwitchAllowed(openAIConn, composite, "team-fast"), "a rewriting route needs a reconnect")
	require.False(t, h.compositeWSModelSwitchAllowed(openAIConn, composite, "claude-sonnet-4-5"), "another platform needs a reconnect")
	require.False(t, h.compositeWSModelSwitchAllowed(context.Background(), composite, "gpt-5.5"))
	require.True(t, h.compositeWSModelSwitchAllowed(context.Background(), &service.APIKey{Group: &service.Group{Platform: service.PlatformOpenAI}}, "anything"))
}
