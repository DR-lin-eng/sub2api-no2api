package usecase

import (
	"context"
	"database/sql"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"time"

	dbent "github.com/DR-lin-eng/sub2api-no2api/ent"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/leaderlock"
	"github.com/google/wire"
)

var ProviderSet = wire.NewSet(ProvidePaymentConfigService, ProvidePaymentService, ProvidePaymentOrderExpiryService)

// ProvidePaymentConfigService wraps NewPaymentConfigService to accept the named
// payment.EncryptionKey type instead of raw []byte, avoiding Wire ambiguity.
func ProvidePaymentConfigService(entClient *dbent.Client, settingRepo ports.SettingRepository, key payment.EncryptionKey) (*PaymentConfigService, error) {
	svc := NewPaymentConfigService(entClient, settingRepo, []byte(key))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := svc.EncryptLegacyProviderConfigs(ctx); err != nil {
		return nil, err
	}
	return svc, nil
}

// ProvidePaymentService creates PaymentService and attaches notification email delivery.
func ProvidePaymentService(entClient *dbent.Client, registry *payment.Registry, loadBalancer payment.LoadBalancer, redeemService PaymentRedemption, subscriptionSvc PaymentSubscriptions, configService *PaymentConfigService, userRepo ports.UserRepository, groupRepo ports.GroupRepository, affiliateService PaymentAffiliateRebates, notificationEmailService PaymentNotifications, cfg *config.Config) *PaymentService {
	svc := NewPaymentService(entClient, registry, loadBalancer, redeemService, subscriptionSvc, configService, userRepo, groupRepo, affiliateService)
	if cfg != nil {
		svc.allowLateSuccessRecovery = cfg.PaymentLateSuccessRecoveryEnabled
	}
	svc.SetNotificationEmailService(notificationEmailService)
	return svc
}

// ProvidePaymentOrderExpiryService creates and starts PaymentOrderExpiryService.
func ProvidePaymentOrderExpiryService(paymentSvc *PaymentService, lockCache leaderlock.LeaderLockCache, db *sql.DB) *PaymentOrderExpiryService {
	svc := NewPaymentOrderExpiryService(paymentSvc, 60*time.Second)
	svc.SetLeaderLock(lockCache, db)
	svc.Start()
	return svc
}
