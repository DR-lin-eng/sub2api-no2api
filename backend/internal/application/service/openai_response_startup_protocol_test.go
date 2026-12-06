package service

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOpenAIResponsePreparationKeepaliveScope(t *testing.T) {
	svc := newOpenAIGatewayForComposition(OpenAIGatewayCompositionFixture{cfg: &config.Config{Gateway: config.GatewayConfig{StreamKeepaliveInterval: 1}}})
	for _, tc := range []struct {
		name    string
		ctx     context.Context
		account *Account
		stream  bool
	}{
		{"nonstream", context.Background(), &Account{Platform: PlatformOpenAI}, false},
		{"image", domain.WithOpenAIImageGenerationIntent(context.Background()), &Account{Platform: PlatformOpenAI}, true},
		{"other_provider", context.Background(), &Account{Platform: PlatformGrok}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			original := c.Writer
			stop := svc.StartOpenAIResponsePreparationKeepalive(tc.ctx, c, tc.account, tc.stream)
			defer stop()
			require.Same(t, original, c.Writer)
			require.False(t, c.Writer.Written())
		})
	}
}
