package identity

import (
	dbent "github.com/DR-lin-eng/sub2api-no2api/ent"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

func ProvideMCPAwareAuthService(
	entClient *dbent.Client,
	userRepo ports.UserRepository,
	redeemRepo ports.RedeemCodeRepository,
	refreshTokenCache ports.RefreshTokenCache,
	cfg *config.Config,
	settingService AuthSettingsReader,
	emailService AuthEmailSender,
	turnstileService *TurnstileService,
	emailQueueService AuthEmailQueue,
	promoService *PromoService,
	defaultSubAssigner DefaultSubscriptionAssigner,
	affiliateService AuthAffiliateAccrual,
	userPlatformQuotaRepo ports.UserPlatformQuotaRepository,
	mcp *MCPOAuthService,
) *AuthService {
	svc := NewAuthService(entClient, userRepo, redeemRepo, refreshTokenCache, cfg, settingService, emailService, turnstileService, emailQueueService, promoService, defaultSubAssigner, affiliateService, userPlatformQuotaRepo)
	svc.SetMCPGrantRevoker(mcp)
	return svc
}
