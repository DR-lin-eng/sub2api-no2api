package gateway

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// CyberPolicyLogOnly reports whether cyber-policy hits for this key's owner are
// recorded without session blocks, ban counting or notifications.
func (s *OpenAIGatewayService) CyberPolicyLogOnly(ctx context.Context, apiKey *domain.APIKey) bool {
	if s == nil || s.settingService == nil || apiKey == nil {
		return false
	}
	userID := apiKey.UserID
	if userID <= 0 && apiKey.User != nil {
		userID = apiKey.User.ID
	}
	return gatewaySettings(s.settingService).IsCyberPolicyUserAllowlisted(ctx, userID)
}
