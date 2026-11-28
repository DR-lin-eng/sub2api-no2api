package payment

import (
	"math"
	"sort"
	"strings"
	"time"
)

// CommerceOrderInput is the projection of a payment order required to compute
// commerce overview metrics without coupling this module to Ent entities.
type CommerceOrderInput struct {
	ID           int64
	UserID       int64
	UserEmail    string
	OrderType    string
	PaymentType  string
	Status       string
	Currency     string
	Amount       float64 // Credited USD amount (for balance orders) or plan price
	PayAmount    float64 // Actual paid amount in Currency
	BonusAmount  float64 // Credited bonus USD (included in Amount)
	RefundAmount float64
	CreatedAt    time.Time
	PaidAt       *time.Time
	CompletedAt  *time.Time
}

// CommerceRedeemCodeInput is the projection of a redeem code row for pool stats.
type CommerceRedeemCodeInput struct {
	ID           int64
	Code         string
	Type         string
	Value        float64
	Status       string
	MaxUses      int
	UsedCount    int
	ValidityDays int
	UsedBy       *int64
	UsedAt       *time.Time
	CreatedAt    time.Time
	ExpiresAt    *time.Time
}

// CommerceRedeemUsageInput represents a single redemption event (either from
// redeem_code_usages or synthesized from a legacy single-use redeem_codes row).
type CommerceRedeemUsageInput struct {
	CodeID       int64
	Code         string
	Type         string
	Value        float64
	ValidityDays int
	UserID       int64
	UserEmail    string
	UsedAt       time.Time
}

// CommercePromoSnapshot holds lightweight promo-code pool and period usage inputs.
type CommercePromoSnapshot struct {
	TotalCodes     int
	ActiveCodes    int
	TotalUsages    int
	PeriodUsages   int
	PeriodBonusUSD float64
}

// CommerceAdminAdjustmentInput represents an admin_balance record in the window.
type CommerceAdminAdjustmentInput struct {
	Value     float64
	CreatedAt time.Time
}

// CommerceOverview aggregates recharge, order conversion, redeem-code activity,
// promo usage, and manual admin adjustments for the admin commerce dashboard.
type CommerceOverview struct {
	Days             int                          `json:"days"`
	Orders           CommerceOrderStats           `json:"orders"`
	RedeemCodes      CommerceRedeemStats          `json:"redeem_codes"`
	PromoCodes       CommercePromoStats           `json:"promo_codes"`
	AdminAdjustments CommerceAdminAdjustmentStats `json:"admin_adjustments"`
}

type CommerceOrderStats struct {
	TotalCreated              int                          `json:"total_created"`
	TodayCreated              int                          `json:"today_created"`
	CompletedCount            int                          `json:"completed_count"`
	TodayCompletedCount       int                          `json:"today_completed_count"`
	PaidCount                 int                          `json:"paid_count"`
	ProcessingCount           int                          `json:"processing_count"`
	PendingInWindow           int                          `json:"pending_in_window"`
	CurrentPendingOrders      int                          `json:"current_pending_orders"`
	CurrentRefundRequested    int                          `json:"current_refund_requested"`
	ExpiredCount              int                          `json:"expired_count"`
	CancelledCount            int                          `json:"cancelled_count"`
	FailedCount               int                          `json:"failed_count"`
	RefundedCount             int                          `json:"refunded_count"`
	CompletionRate            float64                      `json:"completion_rate"`
	PaidRate                  float64                      `json:"paid_rate"`
	RefundRate                float64                      `json:"refund_rate"`
	TodayPaidAmountByCurrency map[string]float64           `json:"today_paid_amount_by_currency"`
	TotalPaidAmountByCurrency map[string]float64           `json:"total_paid_amount_by_currency"`
	AvgPaidAmountByCurrency   map[string]float64           `json:"avg_paid_amount_by_currency"`
	RefundedAmountByCurrency  map[string]float64           `json:"refunded_amount_by_currency"`
	TodayCreditedUSD          float64                      `json:"today_credited_usd"`
	TotalCreditedUSD          float64                      `json:"total_credited_usd"`
	TotalBonusUSD             float64                      `json:"total_bonus_usd"`
	StatusBreakdown           []CommerceStatusBucket       `json:"status_breakdown"`
	OrderTypes                []CommerceOrderTypeStat      `json:"order_types"`
	PaymentMethods            []CommerceMethodStat         `json:"payment_methods"`
	DailySeries               []CommerceDailyOrderStat     `json:"daily_series"`
	TopUsersByCurrency        map[string][]CommerceTopUser `json:"top_users_by_currency"`
}

type CommerceStatusBucket struct {
	Status string  `json:"status"`
	Count  int     `json:"count"`
	Ratio  float64 `json:"ratio"`
}

type CommerceOrderTypeStat struct {
	OrderType            string             `json:"order_type"`
	CreatedCount         int                `json:"created_count"`
	CompletedCount       int                `json:"completed_count"`
	CompletionRate       float64            `json:"completion_rate"`
	PaidAmountByCurrency map[string]float64 `json:"paid_amount_by_currency"`
	CreditedUSD          float64            `json:"credited_usd"`
	BonusUSD             float64            `json:"bonus_usd"`
}

type CommerceMethodStat struct {
	Type                 string             `json:"type"`
	CreatedCount         int                `json:"created_count"`
	CompletedCount       int                `json:"completed_count"`
	CompletionRate       float64            `json:"completion_rate"`
	PaidAmountByCurrency map[string]float64 `json:"paid_amount_by_currency"`
}

type CommerceDailyOrderStat struct {
	Date                 string             `json:"date"`
	CreatedCount         int                `json:"created_count"`
	CompletedCount       int                `json:"completed_count"`
	UncompletedCount     int                `json:"uncompleted_count"`
	CompletionRate       float64            `json:"completion_rate"`
	PaidAmountByCurrency map[string]float64 `json:"paid_amount_by_currency"`
	CreditedUSD          float64            `json:"credited_usd"`
}

type CommerceTopUser struct {
	UserID     int64   `json:"user_id"`
	Email      string  `json:"email"`
	Amount     float64 `json:"amount"`
	OrderCount int     `json:"order_count"`
}

type CommerceRedeemStats struct {
	TotalCodes           int                        `json:"total_codes"`
	UsedCodes            int                        `json:"used_codes"`
	UnusedCodes          int                        `json:"unused_codes"`
	ExpiredCodes         int                        `json:"expired_codes"`
	DisabledCodes        int                        `json:"disabled_codes"`
	PoolRedemptionRate   float64                    `json:"pool_redemption_rate"`
	TodayRedemptions     int                        `json:"today_redemptions"`
	TodayBalanceUSD      float64                    `json:"today_balance_usd"`
	PeriodRedemptions    int                        `json:"period_redemptions"`
	PeriodBalanceUSD     float64                    `json:"period_balance_usd"`
	PeriodUniqueUsers    int                        `json:"period_unique_users"`
	PeriodGeneratedCodes int                        `json:"period_generated_codes"`
	ByType               []CommerceRedeemTypeStat   `json:"by_type"`
	DailySeries          []CommerceDailyRedeemStat  `json:"daily_series"`
	RecentRedemptions    []CommerceRecentRedemption `json:"recent_redemptions"`
}

type CommerceRedeemTypeStat struct {
	Type               string  `json:"type"`
	TotalCodes         int     `json:"total_codes"`
	UsedCodes          int     `json:"used_codes"`
	UnusedCodes        int     `json:"unused_codes"`
	ExpiredCodes       int     `json:"expired_codes"`
	RedemptionRate     float64 `json:"redemption_rate"`
	PeriodRedemptions  int     `json:"period_redemptions"`
	PeriodValue        float64 `json:"period_value"`
	TotalRedeemedValue float64 `json:"total_redeemed_value"`
}

type CommerceDailyRedeemStat struct {
	Date              string  `json:"date"`
	Redemptions       int     `json:"redemptions"`
	BalanceUSD        float64 `json:"balance_usd"`
	SubscriptionCount int     `json:"subscription_count"`
	ConcurrencyCount  int     `json:"concurrency_count"`
	InvitationCount   int     `json:"invitation_count"`
}

type CommerceRecentRedemption struct {
	CodeMasked   string    `json:"code_masked"`
	Type         string    `json:"type"`
	Value        float64   `json:"value"`
	ValidityDays int       `json:"validity_days,omitempty"`
	UserID       int64     `json:"user_id"`
	UserEmail    string    `json:"user_email"`
	UsedAt       time.Time `json:"used_at"`
}

type CommercePromoStats struct {
	TotalCodes     int     `json:"total_codes"`
	ActiveCodes    int     `json:"active_codes"`
	TotalUsages    int     `json:"total_usages"`
	PeriodUsages   int     `json:"period_usages"`
	PeriodBonusUSD float64 `json:"period_bonus_usd"`
}

type CommerceAdminAdjustmentStats struct {
	TodayCount       int     `json:"today_count"`
	TodayBalanceUSD  float64 `json:"today_balance_usd"`
	PeriodCount      int     `json:"period_count"`
	PeriodBalanceUSD float64 `json:"period_balance_usd"`
}

// CommerceBuildInput bundles all inputs for BuildCommerceOverview.
type CommerceBuildInput struct {
	Now                    time.Time
	Days                   int
	Orders                 []CommerceOrderInput
	CurrentPendingOrders   int
	CurrentRefundRequested int
	RedeemCodes            []CommerceRedeemCodeInput
	RedeemUsagesInWindow   []CommerceRedeemUsageInput
	Promo                  CommercePromoSnapshot
	AdminAdjustments       []CommerceAdminAdjustmentInput
	TopUsersLimit          int
	RecentRedemptionsLimit int
}

// BuildCommerceOverview computes the full commerce analytics snapshot.
func BuildCommerceOverview(in CommerceBuildInput) *CommerceOverview {
	days := in.Days
	if days <= 0 {
		days = 30
	}
	now := in.Now
	if now.IsZero() {
		now = time.Now()
	}
	loc := now.Location()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	windowStart := todayStart.AddDate(0, 0, -(days - 1))

	topLimit := in.TopUsersLimit
	if topLimit <= 0 {
		topLimit = 10
	}
	recentLimit := in.RecentRedemptionsLimit
	if recentLimit <= 0 {
		recentLimit = 15
	}

	return &CommerceOverview{
		Days:             days,
		Orders:           buildCommerceOrderStats(in.Orders, in.CurrentPendingOrders, in.CurrentRefundRequested, windowStart, todayStart, days, topLimit),
		RedeemCodes:      buildCommerceRedeemStats(in.RedeemCodes, in.RedeemUsagesInWindow, now, windowStart, todayStart, days, recentLimit),
		PromoCodes:       CommercePromoStats{TotalCodes: in.Promo.TotalCodes, ActiveCodes: in.Promo.ActiveCodes, TotalUsages: in.Promo.TotalUsages, PeriodUsages: in.Promo.PeriodUsages, PeriodBonusUSD: round2(in.Promo.PeriodBonusUSD)},
		AdminAdjustments: buildCommerceAdminAdjustments(in.AdminAdjustments, todayStart),
	}
}

func buildCommerceOrderStats(
	orders []CommerceOrderInput,
	currentPending int,
	currentRefundRequested int,
	windowStart time.Time,
	todayStart time.Time,
	days int,
	topUsersLimit int,
) CommerceOrderStats {
	st := CommerceOrderStats{
		CurrentPendingOrders:      currentPending,
		CurrentRefundRequested:    currentRefundRequested,
		TodayPaidAmountByCurrency: make(map[string]float64),
		TotalPaidAmountByCurrency: make(map[string]float64),
		AvgPaidAmountByCurrency:   make(map[string]float64),
		RefundedAmountByCurrency:  make(map[string]float64),
		TopUsersByCurrency:        make(map[string][]CommerceTopUser),
	}

	paidCountsByCurrency := make(map[string]int)
	typeMap := map[string]*CommerceOrderTypeStat{
		OrderTypeBalance:      {OrderType: OrderTypeBalance, PaidAmountByCurrency: make(map[string]float64)},
		OrderTypeSubscription: {OrderType: OrderTypeSubscription, PaidAmountByCurrency: make(map[string]float64)},
	}
	methodMap := make(map[string]*CommerceMethodStat)
	dailyMap := make(map[string]*CommerceDailyOrderStat, days)
	topUsersMap := make(map[string]map[int64]*CommerceTopUser)

	for _, o := range orders {
		st.TotalCreated++
		createdToday := !o.CreatedAt.Before(todayStart)
		if createdToday {
			st.TodayCreated++
		}

		currency, err := NormalizePaymentCurrency(o.Currency)
		if err != nil || currency == "" {
			currency = DefaultPaymentCurrency
		}
		orderType := strings.TrimSpace(o.OrderType)
		if orderType == "" {
			orderType = OrderTypeBalance
		}
		ts, ok := typeMap[orderType]
		if !ok {
			ts = &CommerceOrderTypeStat{OrderType: orderType, PaidAmountByCurrency: make(map[string]float64)}
			typeMap[orderType] = ts
		}
		ts.CreatedCount++

		methodKey := strings.TrimSpace(o.PaymentType)
		if methodKey == "" {
			methodKey = "unknown"
		}
		ms, ok := methodMap[methodKey]
		if !ok {
			ms = &CommerceMethodStat{Type: methodKey, PaidAmountByCurrency: make(map[string]float64)}
			methodMap[methodKey] = ms
		}
		ms.CreatedCount++

		createdDate := o.CreatedAt.In(todayStart.Location()).Format("2006-01-02")
		ds, ok := dailyMap[createdDate]
		if !ok {
			ds = &CommerceDailyOrderStat{Date: createdDate, PaidAmountByCurrency: make(map[string]float64)}
			dailyMap[createdDate] = ds
		}
		ds.CreatedCount++

		isPaid := o.PaidAt != nil || isPaidOrderStatus(o.Status)
		if isPaid {
			st.PaidCount++
		}

		switch o.Status {
		case OrderStatusCompleted:
			st.CompletedCount++
			ts.CompletedCount++
			ms.CompletedCount++
			ds.CompletedCount++
		case OrderStatusPaid, OrderStatusRecharging:
			st.ProcessingCount++
		case OrderStatusPending:
			st.PendingInWindow++
		case OrderStatusExpired:
			st.ExpiredCount++
		case OrderStatusCancelled:
			st.CancelledCount++
		case OrderStatusFailed:
			st.FailedCount++
		default:
			if isRefundOrderStatus(o.Status) {
				st.RefundedCount++
				refundVal := o.RefundAmount
				if refundVal <= 0 && o.Status == OrderStatusRefunded {
					refundVal = o.PayAmount
				}
				if refundVal > 0 {
					st.RefundedAmountByCurrency[currency] += refundVal
				}
			}
		}

		// Revenue & credited balance count orders currently settled/processing
		// (matches PaymentService.GetDashboardStats semantics).
		if isRevenueOrderStatus(o.Status) {
			st.TotalPaidAmountByCurrency[currency] += o.PayAmount
			paidCountsByCurrency[currency]++
			ts.PaidAmountByCurrency[currency] += o.PayAmount
			ms.PaidAmountByCurrency[currency] += o.PayAmount
			ds.PaidAmountByCurrency[currency] += o.PayAmount

			if orderType == OrderTypeBalance {
				st.TotalCreditedUSD += o.Amount
				st.TotalBonusUSD += o.BonusAmount
				ts.CreditedUSD += o.Amount
				ts.BonusUSD += o.BonusAmount
				ds.CreditedUSD += o.Amount
			}

			paidTime := o.CreatedAt
			if o.PaidAt != nil {
				paidTime = *o.PaidAt
			}
			if !paidTime.Before(todayStart) {
				st.TodayPaidAmountByCurrency[currency] += o.PayAmount
				if o.Status == OrderStatusCompleted {
					st.TodayCompletedCount++
				}
				if orderType == OrderTypeBalance {
					st.TodayCreditedUSD += o.Amount
				}
			}

			if o.UserID > 0 {
				users, ok := topUsersMap[currency]
				if !ok {
					users = make(map[int64]*CommerceTopUser)
					topUsersMap[currency] = users
				}
				tu, ok := users[o.UserID]
				if !ok {
					tu = &CommerceTopUser{UserID: o.UserID, Email: o.UserEmail}
					users[o.UserID] = tu
				}
				tu.Amount += o.PayAmount
				tu.OrderCount++
			}
		}
	}

	st.CompletionRate = pct(st.CompletedCount, st.TotalCreated)
	st.PaidRate = pct(st.PaidCount, st.TotalCreated)
	st.RefundRate = pct(st.RefundedCount, st.PaidCount)
	st.TodayCreditedUSD = round2(st.TodayCreditedUSD)
	st.TotalCreditedUSD = round2(st.TotalCreditedUSD)
	st.TotalBonusUSD = round2(st.TotalBonusUSD)

	for currency, total := range st.TotalPaidAmountByCurrency {
		st.TotalPaidAmountByCurrency[currency] = round2(total)
		if cnt := paidCountsByCurrency[currency]; cnt > 0 {
			st.AvgPaidAmountByCurrency[currency] = round2(total / float64(cnt))
		}
		if _, ok := st.TodayPaidAmountByCurrency[currency]; !ok {
			st.TodayPaidAmountByCurrency[currency] = 0
		}
	}
	roundMoneyMap(st.TodayPaidAmountByCurrency)
	roundMoneyMap(st.RefundedAmountByCurrency)

	// Ordered status breakdown for funnel display
	buckets := []struct {
		status string
		count  int
	}{
		{OrderStatusCompleted, st.CompletedCount},
		{"PROCESSING", st.ProcessingCount},
		{OrderStatusPending, st.PendingInWindow},
		{OrderStatusExpired, st.ExpiredCount},
		{OrderStatusCancelled, st.CancelledCount},
		{OrderStatusFailed, st.FailedCount},
		{OrderStatusRefunded, st.RefundedCount},
	}
	st.StatusBreakdown = make([]CommerceStatusBucket, 0, len(buckets))
	for _, b := range buckets {
		st.StatusBreakdown = append(st.StatusBreakdown, CommerceStatusBucket{
			Status: b.status,
			Count:  b.count,
			Ratio:  pct(b.count, st.TotalCreated),
		})
	}

	// Order types
	typeOrder := []string{OrderTypeBalance, OrderTypeSubscription}
	seenType := make(map[string]struct{}, len(typeOrder))
	st.OrderTypes = make([]CommerceOrderTypeStat, 0, len(typeMap))
	for _, key := range typeOrder {
		if ts, ok := typeMap[key]; ok {
			finalizeOrderTypeStat(ts)
			st.OrderTypes = append(st.OrderTypes, *ts)
			seenType[key] = struct{}{}
		}
	}
	extraTypes := make([]string, 0)
	for key := range typeMap {
		if _, ok := seenType[key]; !ok {
			extraTypes = append(extraTypes, key)
		}
	}
	sort.Strings(extraTypes)
	for _, key := range extraTypes {
		ts := typeMap[key]
		finalizeOrderTypeStat(ts)
		st.OrderTypes = append(st.OrderTypes, *ts)
	}

	// Payment methods sorted by created count desc, then name asc
	st.PaymentMethods = make([]CommerceMethodStat, 0, len(methodMap))
	for _, ms := range methodMap {
		ms.CompletionRate = pct(ms.CompletedCount, ms.CreatedCount)
		roundMoneyMap(ms.PaidAmountByCurrency)
		st.PaymentMethods = append(st.PaymentMethods, *ms)
	}
	sort.Slice(st.PaymentMethods, func(i, j int) bool {
		if st.PaymentMethods[i].CreatedCount != st.PaymentMethods[j].CreatedCount {
			return st.PaymentMethods[i].CreatedCount > st.PaymentMethods[j].CreatedCount
		}
		return st.PaymentMethods[i].Type < st.PaymentMethods[j].Type
	})

	// Daily series spanning [windowStart, today]
	st.DailySeries = make([]CommerceDailyOrderStat, 0, days)
	for i := 0; i < days; i++ {
		date := windowStart.AddDate(0, 0, i).Format("2006-01-02")
		if ds, ok := dailyMap[date]; ok {
			ds.UncompletedCount = max(0, ds.CreatedCount-ds.CompletedCount)
			ds.CompletionRate = pct(ds.CompletedCount, ds.CreatedCount)
			ds.CreditedUSD = round2(ds.CreditedUSD)
			roundMoneyMap(ds.PaidAmountByCurrency)
			st.DailySeries = append(st.DailySeries, *ds)
		} else {
			st.DailySeries = append(st.DailySeries, CommerceDailyOrderStat{
				Date:                 date,
				PaidAmountByCurrency: make(map[string]float64),
			})
		}
	}

	// Top users per currency
	for currency, users := range topUsersMap {
		list := make([]CommerceTopUser, 0, len(users))
		for _, u := range users {
			u.Amount = round2(u.Amount)
			list = append(list, *u)
		}
		sort.Slice(list, func(i, j int) bool {
			if list[i].Amount != list[j].Amount {
				return list[i].Amount > list[j].Amount
			}
			return list[i].UserID < list[j].UserID
		})
		if len(list) > topUsersLimit {
			list = list[:topUsersLimit]
		}
		st.TopUsersByCurrency[currency] = list
	}

	return st
}

func buildCommerceRedeemStats(
	codes []CommerceRedeemCodeInput,
	usages []CommerceRedeemUsageInput,
	now time.Time,
	windowStart time.Time,
	todayStart time.Time,
	days int,
	recentLimit int,
) CommerceRedeemStats {
	st := CommerceRedeemStats{}
	canonicalTypes := []string{"balance", "subscription", "concurrency", "invitation"}
	typeMap := make(map[string]*CommerceRedeemTypeStat, len(canonicalTypes))
	for _, t := range canonicalTypes {
		typeMap[t] = &CommerceRedeemTypeStat{Type: t}
	}

	for _, c := range codes {
		st.TotalCodes++
		if !c.CreatedAt.Before(windowStart) {
			st.PeriodGeneratedCodes++
		}

		tKey := strings.TrimSpace(c.Type)
		if tKey == "" {
			tKey = "balance"
		}
		ts, ok := typeMap[tKey]
		if !ok {
			ts = &CommerceRedeemTypeStat{Type: tKey}
			typeMap[tKey] = ts
		}
		ts.TotalCodes++

		isExhausted := c.Status == "used" || (c.MaxUses > 0 && c.UsedCount >= c.MaxUses)
		isExpired := c.Status == "expired" || (c.Status == "unused" && !isExhausted && c.ExpiresAt != nil && !c.ExpiresAt.After(now))
		isDisabled := c.Status == "disabled"

		switch {
		case isExhausted:
			st.UsedCodes++
			ts.UsedCodes++
		case isDisabled:
			st.DisabledCodes++
		case isExpired:
			st.ExpiredCodes++
			ts.ExpiredCodes++
		default:
			st.UnusedCodes++
			ts.UnusedCodes++
		}

		// Accumulate total redeemed value across all time for the code.
		effectiveUses := c.UsedCount
		if effectiveUses == 0 && c.Status == "used" {
			effectiveUses = 1
		}
		if effectiveUses > 0 {
			switch tKey {
			case "balance", "concurrency":
				ts.TotalRedeemedValue += c.Value * float64(effectiveUses)
			case "subscription":
				ts.TotalRedeemedValue += float64(c.ValidityDays * effectiveUses)
			default:
				ts.TotalRedeemedValue += float64(effectiveUses)
			}
		}
	}

	st.PoolRedemptionRate = pct(st.UsedCodes, st.TotalCodes)

	dailyMap := make(map[string]*CommerceDailyRedeemStat, days)
	uniqueUsers := make(map[int64]struct{})

	// Sort usages newest-first for RecentRedemptions while aggregating period metrics.
	sortedUsages := make([]CommerceRedeemUsageInput, len(usages))
	copy(sortedUsages, usages)
	sort.SliceStable(sortedUsages, func(i, j int) bool {
		return sortedUsages[i].UsedAt.After(sortedUsages[j].UsedAt)
	})

	for _, u := range sortedUsages {
		if u.UsedAt.Before(windowStart) {
			continue
		}
		st.PeriodRedemptions++
		if u.UserID > 0 {
			uniqueUsers[u.UserID] = struct{}{}
		}
		tKey := strings.TrimSpace(u.Type)
		if tKey == "" {
			tKey = "balance"
		}
		ts, ok := typeMap[tKey]
		if !ok {
			ts = &CommerceRedeemTypeStat{Type: tKey}
			typeMap[tKey] = ts
		}
		ts.PeriodRedemptions++

		date := u.UsedAt.In(todayStart.Location()).Format("2006-01-02")
		ds, ok := dailyMap[date]
		if !ok {
			ds = &CommerceDailyRedeemStat{Date: date}
			dailyMap[date] = ds
		}
		ds.Redemptions++

		isToday := !u.UsedAt.Before(todayStart)
		if isToday {
			st.TodayRedemptions++
		}

		switch tKey {
		case "balance":
			st.PeriodBalanceUSD += u.Value
			ts.PeriodValue += u.Value
			ds.BalanceUSD += u.Value
			if isToday {
				st.TodayBalanceUSD += u.Value
			}
		case "subscription":
			ts.PeriodValue += float64(u.ValidityDays)
			ds.SubscriptionCount++
		case "concurrency":
			ts.PeriodValue += u.Value
			ds.ConcurrencyCount++
		case "invitation":
			ts.PeriodValue += 1
			ds.InvitationCount++
		}
	}

	st.PeriodUniqueUsers = len(uniqueUsers)
	st.TodayBalanceUSD = round2(st.TodayBalanceUSD)
	st.PeriodBalanceUSD = round2(st.PeriodBalanceUSD)

	// Finalize by-type breakdown in canonical order
	seenType := make(map[string]struct{}, len(canonicalTypes))
	st.ByType = make([]CommerceRedeemTypeStat, 0, len(typeMap))
	for _, key := range canonicalTypes {
		if ts, ok := typeMap[key]; ok {
			ts.RedemptionRate = pct(ts.UsedCodes, ts.TotalCodes)
			ts.PeriodValue = round2(ts.PeriodValue)
			ts.TotalRedeemedValue = round2(ts.TotalRedeemedValue)
			st.ByType = append(st.ByType, *ts)
			seenType[key] = struct{}{}
		}
	}
	extraTypes := make([]string, 0)
	for key := range typeMap {
		if _, ok := seenType[key]; !ok {
			extraTypes = append(extraTypes, key)
		}
	}
	sort.Strings(extraTypes)
	for _, key := range extraTypes {
		ts := typeMap[key]
		ts.RedemptionRate = pct(ts.UsedCodes, ts.TotalCodes)
		ts.PeriodValue = round2(ts.PeriodValue)
		ts.TotalRedeemedValue = round2(ts.TotalRedeemedValue)
		st.ByType = append(st.ByType, *ts)
	}

	// Daily series spanning [windowStart, today]
	st.DailySeries = make([]CommerceDailyRedeemStat, 0, days)
	for i := 0; i < days; i++ {
		date := windowStart.AddDate(0, 0, i).Format("2006-01-02")
		if ds, ok := dailyMap[date]; ok {
			ds.BalanceUSD = round2(ds.BalanceUSD)
			st.DailySeries = append(st.DailySeries, *ds)
		} else {
			st.DailySeries = append(st.DailySeries, CommerceDailyRedeemStat{Date: date})
		}
	}

	// Recent redemptions (always masked here; handler may further redact)
	limit := min(recentLimit, len(sortedUsages))
	st.RecentRedemptions = make([]CommerceRecentRedemption, 0, limit)
	for i := 0; i < limit; i++ {
		u := sortedUsages[i]
		st.RecentRedemptions = append(st.RecentRedemptions, CommerceRecentRedemption{
			CodeMasked:   MaskRedeemCode(u.Code),
			Type:         u.Type,
			Value:        round2(u.Value),
			ValidityDays: u.ValidityDays,
			UserID:       u.UserID,
			UserEmail:    u.UserEmail,
			UsedAt:       u.UsedAt,
		})
	}

	return st
}

func buildCommerceAdminAdjustments(adjustments []CommerceAdminAdjustmentInput, todayStart time.Time) CommerceAdminAdjustmentStats {
	st := CommerceAdminAdjustmentStats{}
	for _, adj := range adjustments {
		st.PeriodCount++
		st.PeriodBalanceUSD += adj.Value
		if !adj.CreatedAt.Before(todayStart) {
			st.TodayCount++
			st.TodayBalanceUSD += adj.Value
		}
	}
	st.TodayBalanceUSD = round2(st.TodayBalanceUSD)
	st.PeriodBalanceUSD = round2(st.PeriodBalanceUSD)
	return st
}

// MaskRedeemCode hides the middle characters of a redeem code for safe display
// in overview feeds.
func MaskRedeemCode(code string) string {
	code = strings.TrimSpace(code)
	if code == "" {
		return "********"
	}
	runes := []rune(code)
	if len(runes) <= 6 {
		return "********"
	}
	return string(runes[:3]) + "****" + string(runes[len(runes)-3:])
}

func finalizeOrderTypeStat(ts *CommerceOrderTypeStat) {
	ts.CompletionRate = pct(ts.CompletedCount, ts.CreatedCount)
	ts.CreditedUSD = round2(ts.CreditedUSD)
	ts.BonusUSD = round2(ts.BonusUSD)
	roundMoneyMap(ts.PaidAmountByCurrency)
}

func isRevenueOrderStatus(status string) bool {
	return status == OrderStatusCompleted || status == OrderStatusPaid || status == OrderStatusRecharging
}

func isPaidOrderStatus(status string) bool {
	return isRevenueOrderStatus(status) || isRefundOrderStatus(status)
}

func isRefundOrderStatus(status string) bool {
	switch status {
	case OrderStatusRefundRequested, OrderStatusRefunding, OrderStatusRefundPending,
		OrderStatusPartiallyRefunded, OrderStatusRefunded, OrderStatusRefundFailed:
		return true
	default:
		return false
	}
}

func pct(part, total int) float64 {
	if total <= 0 || part <= 0 {
		return 0
	}
	v := (float64(part) / float64(total)) * 100
	if v > 100 {
		v = 100
	}
	return round2(v)
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func roundMoneyMap(m map[string]float64) {
	for k, v := range m {
		m[k] = round2(v)
	}
}
