//go:build unit

package service

import (
	"testing"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/stretchr/testify/require"
)

func TestShouldCoolOpenAIImagesToolForError(t *testing.T) {
	require.False(t, gatewaycore.ShouldCoolOpenAIImagesToolForError(nil))
	require.False(t, gatewaycore.ShouldCoolOpenAIImagesToolForError(&OpenAIImagesUpstreamError{
		Code:                     "image_generation_unavailable",
		SynthesizedFromModelText: true,
	}))
	require.True(t, gatewaycore.ShouldCoolOpenAIImagesToolForError(&OpenAIImagesUpstreamError{
		Code: "image_generation_unavailable",
	}))
}
