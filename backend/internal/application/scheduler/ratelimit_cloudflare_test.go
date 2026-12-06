package scheduler

import (
	"context"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestCloudflareBotBlockJSON(t *testing.T) {
	for _, body := range []string{`{"cloudflare_error":true,"code":1010}`, `{"error":{"error_name":"browser_signature_banned"}}`, `{"data":[{"cloudflare_error":true,"error_code":"1010"}]}`, `<html>Error code: 1010</html>`} {
		for _, platform := range []string{domain.PlatformOpenAI, domain.PlatformGemini, domain.PlatformAntigravity, domain.PlatformAnthropic} {
			require.False(t, (&RateLimitService{}).Handle403(context.Background(), &domain.Account{Platform: platform}, "", []byte(body)))
		}
	}
	for _, body := range []string{`{"code":1010}`, `{"cloudflare_error":false,"code":1010}`, `{"cloudflare_error":true,"code":1020}`, `{"error":{"message":"account banned"}}`} {
		require.False(t, isCloudflareBotBlockResponse([]byte(body)))
	}
}
