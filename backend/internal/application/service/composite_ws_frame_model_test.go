package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCompositeWSFrameModelMapsOnlyThePublicAlias(t *testing.T) {
	require.Equal(t, "alias", CompositeWSFrameModel(context.Background(), "alias"))

	ctx := WithCompositeRouteDecision(context.Background(), CompositeRouteDecision{
		Matched: true, PublicModel: "alias", UpstreamModel: "gpt-5.5", TargetPlatform: PlatformOpenAI,
	})
	require.Equal(t, "gpt-5.5", CompositeWSFrameModel(ctx, "alias"))
	require.Equal(t, "gpt-5.5", CompositeWSFrameModel(ctx, "gpt-5.5"))
	require.Equal(t, "other", CompositeWSFrameModel(ctx, "other"))
	require.Equal(t, "", CompositeWSFrameModel(ctx, ""))
}
