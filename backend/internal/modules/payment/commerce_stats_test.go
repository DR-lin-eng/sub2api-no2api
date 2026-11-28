package payment

import (
	"testing"
	"time"
)

func TestBuildCommerceOverview_OrdersAndCompletionRates(t *testing.T) {
	loc := time.UTC
	now := time.Date(2026, 11, 28, 15, 0, 0, 0, loc)
	todayPaid := time.Date(2026, 11, 28, 10, 0, 0, 0, loc)
	yesterday := time.Date(2026, 11, 27, 12, 0, 0, 0, loc)
	yesterdayPaid := time.Date(2026, 11, 27, 12, 5, 0, 0, loc)

	overview := BuildCommerceOverview(CommerceBuildInput{
		Now:                    now,
		Days:                   7,
		CurrentPendingOrders:   2,
		CurrentRefundRequested: 1,
		Orders: []CommerceOrderInput{
			{
				ID: 1, UserID: 10, UserEmail: "alice@example.com",
				OrderType: OrderTypeBalance, PaymentType: "alipay", Status: OrderStatusCompleted,
				Currency: "CNY", Amount: 110, PayAmount: 100, BonusAmount: 10,
				CreatedAt: todayPaid, PaidAt: &todayPaid,
			},
			{
				ID: 2, UserID: 11, UserEmail: "bob@example.com",
				OrderType: OrderTypeSubscription, PaymentType: "stripe", Status: OrderStatusCompleted,
				Currency: "USD", Amount: 20, PayAmount: 20,
				CreatedAt: yesterday, PaidAt: &yesterdayPaid,
			},
			{
				ID: 3, UserID: 10, UserEmail: "alice@example.com",
				OrderType: OrderTypeBalance, PaymentType: "alipay", Status: OrderStatusExpired,
				Currency: "CNY", Amount: 50, PayAmount: 50,
				CreatedAt: yesterday,
			},
			{
				ID: 4, UserID: 12, UserEmail: "carol@example.com",
				OrderType: OrderTypeBalance, PaymentType: "wxpay", Status: OrderStatusRefunded,
				Currency: "CNY", Amount: 30, PayAmount: 30, RefundAmount: 30,
				CreatedAt: yesterday, PaidAt: &yesterdayPaid,
			},
		},
	})

	if overview.Orders.TotalCreated != 4 {
		t.Fatalf("expected 4 created orders, got %d", overview.Orders.TotalCreated)
	}
	if overview.Orders.CompletedCount != 2 {
		t.Fatalf("expected 2 completed orders, got %d", overview.Orders.CompletedCount)
	}
	if overview.Orders.PaidCount != 3 {
		t.Fatalf("expected 3 paid orders (2 completed + 1 refunded), got %d", overview.Orders.PaidCount)
	}
	if overview.Orders.CompletionRate != 50 {
		t.Fatalf("expected 50%% completion rate, got %.2f", overview.Orders.CompletionRate)
	}
	if overview.Orders.PaidRate != 75 {
		t.Fatalf("expected 75%% paid rate, got %.2f", overview.Orders.PaidRate)
	}
	if overview.Orders.RefundRate != 33.33 {
		t.Fatalf("expected 33.33%% refund rate, got %.2f", overview.Orders.RefundRate)
	}
	if overview.Orders.TotalPaidAmountByCurrency["CNY"] != 100 || overview.Orders.TotalPaidAmountByCurrency["USD"] != 20 {
		t.Fatalf("unexpected multi-currency paid totals: %+v", overview.Orders.TotalPaidAmountByCurrency)
	}
	if overview.Orders.TodayPaidAmountByCurrency["CNY"] != 100 || overview.Orders.TodayPaidAmountByCurrency["USD"] != 0 {
		t.Fatalf("unexpected today paid totals: %+v", overview.Orders.TodayPaidAmountByCurrency)
	}
	if overview.Orders.TotalCreditedUSD != 110 || overview.Orders.TotalBonusUSD != 10 {
		t.Fatalf("unexpected credited/bonus USD: credited=%.2f bonus=%.2f", overview.Orders.TotalCreditedUSD, overview.Orders.TotalBonusUSD)
	}
	if overview.Orders.RefundedAmountByCurrency["CNY"] != 30 {
		t.Fatalf("expected CNY refund amount 30, got %+v", overview.Orders.RefundedAmountByCurrency)
	}
	if len(overview.Orders.DailySeries) != 7 {
		t.Fatalf("expected 7 daily points, got %d", len(overview.Orders.DailySeries))
	}
	// Verify payment method completion rate (alipay: 1/2 = 50%)
	var alipayFound bool
	for _, m := range overview.Orders.PaymentMethods {
		if m.Type == "alipay" {
			alipayFound = true
			if m.CreatedCount != 2 || m.CompletedCount != 1 || m.CompletionRate != 50 {
				t.Fatalf("unexpected alipay method stats: %+v", m)
			}
		}
	}
	if !alipayFound {
		t.Fatal("expected alipay in PaymentMethods")
	}
}

func TestBuildCommerceOverview_RedeemCodesAndAdjustments(t *testing.T) {
	loc := time.UTC
	now := time.Date(2026, 11, 28, 15, 0, 0, 0, loc)
	today := time.Date(2026, 11, 28, 9, 0, 0, 0, loc)
	pastExpiry := now.Add(-time.Hour)
	userID := int64(42)

	overview := BuildCommerceOverview(CommerceBuildInput{
		Now:  now,
		Days: 7,
		RedeemCodes: []CommerceRedeemCodeInput{
			{ID: 1, Code: "BAL-1111-AAAA", Type: "balance", Value: 50, Status: "used", MaxUses: 1, UsedCount: 1, UsedBy: &userID, UsedAt: &today, CreatedAt: today},
			{ID: 2, Code: "BAL-2222-BBBB", Type: "balance", Value: 25, Status: "unused", MaxUses: 1, UsedCount: 0, CreatedAt: today},
			{ID: 3, Code: "SUB-3333-CCCC", Type: "subscription", Value: 0, ValidityDays: 30, Status: "unused", MaxUses: 1, UsedCount: 0, ExpiresAt: &pastExpiry, CreatedAt: now.AddDate(0, 0, -10)},
			{ID: 4, Code: "INV-4444-DDDD", Type: "invitation", Value: 0, Status: "disabled", MaxUses: 1, UsedCount: 0, CreatedAt: now.AddDate(0, 0, -2)},
		},
		RedeemUsagesInWindow: []CommerceRedeemUsageInput{
			{CodeID: 1, Code: "BAL-1111-AAAA", Type: "balance", Value: 50, UserID: 42, UserEmail: "user@example.com", UsedAt: today},
		},
		Promo: CommercePromoSnapshot{
			TotalCodes: 3, ActiveCodes: 2, TotalUsages: 12, PeriodUsages: 4, PeriodBonusUSD: 18.5,
		},
		AdminAdjustments: []CommerceAdminAdjustmentInput{
			{Value: 100, CreatedAt: today},
			{Value: -20, CreatedAt: now.AddDate(0, 0, -2)},
		},
	})

	rc := overview.RedeemCodes
	if rc.TotalCodes != 4 || rc.UsedCodes != 1 || rc.UnusedCodes != 1 || rc.ExpiredCodes != 1 || rc.DisabledCodes != 1 {
		t.Fatalf("unexpected redeem pool counts: %+v", rc)
	}
	if rc.PoolRedemptionRate != 25 {
		t.Fatalf("expected 25%% pool redemption rate, got %.2f", rc.PoolRedemptionRate)
	}
	if rc.TodayRedemptions != 1 || rc.TodayBalanceUSD != 50 || rc.PeriodUniqueUsers != 1 {
		t.Fatalf("unexpected period redeem stats: %+v", rc)
	}
	if len(rc.RecentRedemptions) != 1 || rc.RecentRedemptions[0].CodeMasked != "BAL****AAA" {
		t.Fatalf("unexpected masked recent redemptions: %+v", rc.RecentRedemptions)
	}
	if overview.PromoCodes.PeriodBonusUSD != 18.5 || overview.PromoCodes.ActiveCodes != 2 {
		t.Fatalf("unexpected promo stats: %+v", overview.PromoCodes)
	}
	if overview.AdminAdjustments.TodayBalanceUSD != 100 || overview.AdminAdjustments.PeriodBalanceUSD != 80 {
		t.Fatalf("unexpected admin adjustments: %+v", overview.AdminAdjustments)
	}
}
