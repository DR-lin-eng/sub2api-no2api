package usecase

import (
	"context"
	"time"

	dbent "github.com/DR-lin-eng/sub2api-no2api/ent"
	"github.com/DR-lin-eng/sub2api-no2api/ent/paymentorder"
	"github.com/DR-lin-eng/sub2api-no2api/ent/promocode"
	"github.com/DR-lin-eng/sub2api-no2api/ent/promocodeusage"
	"github.com/DR-lin-eng/sub2api-no2api/ent/redeemcode"
	"github.com/DR-lin-eng/sub2api-no2api/ent/redeemcodeusage"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment"
)

// GetCommerceOverview aggregates payment orders, completion rates, redeem-code
// pool & redemption trends, promo usage, and manual balance adjustments.
func (s *PaymentService) GetCommerceOverview(ctx context.Context, days int) (*payment.CommerceOverview, error) {
	if days <= 0 {
		days = 30
	}
	if days > MaxPaymentDashboardDays {
		days = MaxPaymentDashboardDays
	}

	now := time.Now()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	windowStart := todayStart.AddDate(0, 0, -(days - 1))

	// 1. Orders created in the window + real-time pending/refund-requested counts.
	orders, err := s.entClient.PaymentOrder.Query().
		Where(paymentorder.CreatedAtGTE(windowStart)).
		All(ctx)
	if err != nil {
		return nil, err
	}

	currentPending, err := s.entClient.PaymentOrder.Query().
		Where(paymentorder.StatusEQ(payment.OrderStatusPending)).
		Count(ctx)
	if err != nil {
		return nil, err
	}

	currentRefundRequested, err := s.entClient.PaymentOrder.Query().
		Where(paymentorder.StatusEQ(payment.OrderStatusRefundRequested)).
		Count(ctx)
	if err != nil {
		return nil, err
	}

	orderInputs := make([]payment.CommerceOrderInput, 0, len(orders))
	for _, o := range orders {
		orderInputs = append(orderInputs, payment.CommerceOrderInput{
			ID:           o.ID,
			UserID:       o.UserID,
			UserEmail:    o.UserEmail,
			OrderType:    o.OrderType,
			PaymentType:  o.PaymentType,
			Status:       o.Status,
			Currency:     PaymentOrderCurrency(o),
			Amount:       o.Amount,
			PayAmount:    o.PayAmount,
			BonusAmount:  o.BonusAmount,
			RefundAmount: o.RefundAmount,
			CreatedAt:    o.CreatedAt,
			PaidAt:       o.PaidAt,
			CompletedAt:  o.CompletedAt,
		})
	}

	// Collect payment-generated internal voucher codes so online top-ups are not
	// double-counted as manual redeem cards.
	paymentVoucherCodes, err := s.entClient.PaymentOrder.Query().
		Where(paymentorder.RechargeCodeNEQ("")).
		Select(paymentorder.FieldRechargeCode).
		Strings(ctx)
	if err != nil {
		return nil, err
	}
	paymentVoucherSet := make(map[string]struct{}, len(paymentVoucherCodes))
	for _, code := range paymentVoucherCodes {
		if code != "" {
			paymentVoucherSet[code] = struct{}{}
		}
	}

	// 2. Redeem code pool (excluding admin manual adjustments and internal payment vouchers).
	cardTypes := []string{domain.RedeemTypeBalance, domain.RedeemTypeSubscription, domain.RedeemTypeConcurrency, domain.RedeemTypeInvitation}
	allRedeemCodes, err := s.entClient.RedeemCode.Query().
		Where(redeemcode.TypeIn(cardTypes...)).
		All(ctx)
	if err != nil {
		return nil, err
	}

	redeemCodeInputs := make([]payment.CommerceRedeemCodeInput, 0, len(allRedeemCodes))
	cardCodeByID := make(map[int64]*dbent.RedeemCode, len(allRedeemCodes))
	for _, c := range allRedeemCodes {
		if _, isPaymentVoucher := paymentVoucherSet[c.Code]; isPaymentVoucher {
			continue
		}
		cardCodeByID[c.ID] = c
		redeemCodeInputs = append(redeemCodeInputs, payment.CommerceRedeemCodeInput{
			ID:           c.ID,
			Code:         c.Code,
			Type:         c.Type,
			Value:        c.Value,
			Status:       c.Status,
			MaxUses:      c.MaxUses,
			UsedCount:    c.UsedCount,
			ValidityDays: c.ValidityDays,
			UsedBy:       c.UsedBy,
			UsedAt:       c.UsedAt,
			CreatedAt:    c.CreatedAt,
			ExpiresAt:    c.ExpiresAt,
		})
	}

	// 3. Redemption events in window (merge redeem_code_usages + legacy single-use codes).
	usageRows, err := s.entClient.RedeemCodeUsage.Query().
		Where(redeemcodeusage.UsedAtGTE(windowStart)).
		WithRedeemCode().
		WithUser().
		Order(dbent.Desc(redeemcodeusage.FieldUsedAt)).
		All(ctx)
	if err != nil {
		return nil, err
	}

	usageInputs := make([]payment.CommerceRedeemUsageInput, 0, len(usageRows))
	codesWithUsageRows := make(map[int64]struct{}, len(usageRows))
	for _, u := range usageRows {
		rc := u.Edges.RedeemCode
		if rc == nil {
			rc = cardCodeByID[u.RedeemCodeID]
		}
		if rc == nil {
			continue
		}
		if _, ok := cardCodeByID[rc.ID]; !ok {
			continue
		}
		codesWithUsageRows[rc.ID] = struct{}{}
		email := ""
		if u.Edges.User != nil {
			email = u.Edges.User.Email
		}
		usageInputs = append(usageInputs, payment.CommerceRedeemUsageInput{
			CodeID:       rc.ID,
			Code:         rc.Code,
			Type:         rc.Type,
			Value:        u.Value,
			ValidityDays: rc.ValidityDays,
			UserID:       u.UserID,
			UserEmail:    email,
			UsedAt:       u.UsedAt,
		})
	}

	// Legacy single-use rows redeemed in window that predate redeem_code_usages.
	legacyRedeemed, err := s.entClient.RedeemCode.Query().
		Where(
			redeemcode.TypeIn(cardTypes...),
			redeemcode.UsedAtNotNil(),
			redeemcode.UsedAtGTE(windowStart),
		).
		WithUser().
		All(ctx)
	if err != nil {
		return nil, err
	}
	for _, c := range legacyRedeemed {
		if _, ok := cardCodeByID[c.ID]; !ok {
			continue
		}
		if _, alreadyCounted := codesWithUsageRows[c.ID]; alreadyCounted {
			continue
		}
		if c.UsedAt == nil {
			continue
		}
		var uid int64
		if c.UsedBy != nil {
			uid = *c.UsedBy
		}
		email := ""
		if c.Edges.User != nil {
			email = c.Edges.User.Email
		}
		usageInputs = append(usageInputs, payment.CommerceRedeemUsageInput{
			CodeID:       c.ID,
			Code:         c.Code,
			Type:         c.Type,
			Value:        c.Value,
			ValidityDays: c.ValidityDays,
			UserID:       uid,
			UserEmail:    email,
			UsedAt:       *c.UsedAt,
		})
	}

	// 4. Admin manual balance adjustments in window.
	adminAdjRows, err := s.entClient.RedeemCode.Query().
		Where(
			redeemcode.TypeEQ(domain.AdjustmentTypeAdminBalance),
			redeemcode.CreatedAtGTE(windowStart),
		).
		All(ctx)
	if err != nil {
		return nil, err
	}
	adminAdjInputs := make([]payment.CommerceAdminAdjustmentInput, 0, len(adminAdjRows))
	for _, row := range adminAdjRows {
		adminAdjInputs = append(adminAdjInputs, payment.CommerceAdminAdjustmentInput{
			Value:     row.Value,
			CreatedAt: row.CreatedAt,
		})
	}

	// 5. Promo code summary.
	promoTotal, err := s.entClient.PromoCode.Query().Count(ctx)
	if err != nil {
		return nil, err
	}
	promoActive, err := s.entClient.PromoCode.Query().
		Where(promocode.StatusEQ(domain.PromoCodeStatusActive)).
		Count(ctx)
	if err != nil {
		return nil, err
	}
	promoTotalUsages, err := s.entClient.PromoCodeUsage.Query().Count(ctx)
	if err != nil {
		return nil, err
	}
	promoPeriodUsages, err := s.entClient.PromoCodeUsage.Query().
		Where(promocodeusage.UsedAtGTE(windowStart)).
		All(ctx)
	if err != nil {
		return nil, err
	}
	var promoBonusUSD float64
	for _, u := range promoPeriodUsages {
		promoBonusUSD += u.BonusAmount
	}

	return payment.BuildCommerceOverview(payment.CommerceBuildInput{
		Now:                    now,
		Days:                   days,
		Orders:                 orderInputs,
		CurrentPendingOrders:   currentPending,
		CurrentRefundRequested: currentRefundRequested,
		RedeemCodes:            redeemCodeInputs,
		RedeemUsagesInWindow:   usageInputs,
		Promo: payment.CommercePromoSnapshot{
			TotalCodes:     promoTotal,
			ActiveCodes:    promoActive,
			TotalUsages:    promoTotalUsages,
			PeriodUsages:   len(promoPeriodUsages),
			PeriodBonusUSD: promoBonusUSD,
		},
		AdminAdjustments:       adminAdjInputs,
		TopUsersLimit:          topUsersLimit,
		RecentRedemptionsLimit: 15,
	}), nil
}
