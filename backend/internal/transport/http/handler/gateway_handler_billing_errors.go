package handler

import (
	"errors"
	"math"
	"net/http"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	pkgerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"

	"go.uber.org/zap"
)

// extractQuotaResetSeconds 从 quota 错误的 metadata 中提取 window_resets_at 并计算
// 距重置剩余秒数。fallback 路径必须返回 ≥1 秒，避免客户端立即重试无限循环。
func extractQuotaResetSeconds(err error) int {
	const fallback = 60
	appErr := pkgerrors.FromError(err)
	if appErr == nil {
		return fallback
	}
	raw, ok := appErr.Metadata["window_resets_at"]
	if !ok || raw == "" {
		return fallback
	}
	resetAt, parseErr := time.Parse(time.RFC3339, raw)
	if parseErr != nil {
		logger.L().With(
			zap.String("component", "handler.gateway.billing"),
			zap.String("raw", raw),
			zap.Error(parseErr),
		).Warn("quota.invalid_window_resets_at_format")
		return fallback
	}
	secs := time.Until(resetAt).Seconds()
	if secs <= 0 {
		// reset 时间已过：cache 与 DB 应该正在自愈，返回 fallback 让客户端按常规节奏退避，
		// 避免返回 1 秒导致客户端立即重试仍触发限额的退避循环。
		return fallback
	}
	return int(math.Ceil(secs))
}

func billingErrorDetails(err error) (status int, code, message string, retryAfter int) {
	if errors.Is(err, appbilling.ErrBillingServiceUnavailable) {
		msg := pkgerrors.Message(err)
		if msg == "" {
			msg = "Billing service temporarily unavailable. Please retry later."
		}
		return http.StatusServiceUnavailable, "billing_service_error", msg, 0
	}
	// 视频两段式计费的冻结失败：余额不足以覆盖预估金额时拒绝本次生成。
	if errors.Is(err, appbilling.ErrBalanceHoldInsufficientBalance) {
		msg := pkgerrors.Message(err)
		if msg == "" {
			msg = "Insufficient balance to reserve funds for this request"
		}
		return http.StatusPaymentRequired, "insufficient_balance", msg, 0
	}
	// 视频单价缺失：分组未配置视频价且模型没有内置每秒价。直接拒绝，不猜测价格。
	if errors.Is(err, appbilling.ErrVideoPriceNotConfigured) {
		msg := pkgerrors.Message(err)
		if msg == "" {
			msg = "Video price is not configured for this model and resolution"
		}
		return http.StatusServiceUnavailable, "video_price_not_configured", msg, 0
	}
	// 图片单价缺失：逐模型定价分组未给该模型配置图片价。直接拒绝，不猜测价格。
	if errors.Is(err, appbilling.ErrImagePriceNotConfigured) {
		msg := pkgerrors.Message(err)
		if msg == "" {
			msg = "Image price is not configured for this model and size"
		}
		return http.StatusServiceUnavailable, "image_price_not_configured", msg, 0
	}
	if errors.Is(err, appbilling.ErrInflightReservationLimit) {
		return http.StatusTooManyRequests, "rate_limit_exceeded", pkgerrors.Message(err), 1
	}
	if errors.Is(err, appbilling.ErrBalanceHoldFailed) {
		msg := pkgerrors.Message(err)
		if msg == "" {
			msg = "Failed to reserve balance for this request"
		}
		return http.StatusBadGateway, "billing_service_error", msg, 0
	}
	if errors.Is(err, domain.ErrAPIKeyRateLimit5hExceeded) {
		msg := pkgerrors.Message(err)
		return http.StatusTooManyRequests, "rate_limit_exceeded", msg, 0
	}
	if errors.Is(err, domain.ErrAPIKeyRateLimit1dExceeded) {
		msg := pkgerrors.Message(err)
		return http.StatusTooManyRequests, "rate_limit_exceeded", msg, 0
	}
	if errors.Is(err, domain.ErrAPIKeyRateLimit7dExceeded) {
		msg := pkgerrors.Message(err)
		return http.StatusTooManyRequests, "rate_limit_exceeded", msg, 0
	}
	// 用户/分组 RPM 超限统一映射为 HTTP 429；保留与其它 rate_limit 一致的错误码便于客户端分类。
	// 返回 Retry-After 秒数（当前分钟剩余秒数），让 SDK 自动退避。
	if errors.Is(err, appbilling.ErrGroupRPMExceeded) || errors.Is(err, appbilling.ErrUserRPMExceeded) {
		msg := pkgerrors.Message(err)
		retrySeconds := 60 - int(time.Now().Unix()%60)
		return http.StatusTooManyRequests, "rate_limit_exceeded", msg, retrySeconds
	}
	if errors.Is(err, appbilling.ErrUserPlatformDailyQuotaExhausted) ||
		errors.Is(err, appbilling.ErrUserPlatformWeeklyQuotaExhausted) ||
		errors.Is(err, appbilling.ErrUserPlatformMonthlyQuotaExhausted) {
		// 与 RPM 超限一致映射 429 + Retry-After，让 SDK 自动退避（而非 403 直接失败）。
		// 错误码用 rate_limit_exceeded 与 OpenAI 兼容客户端一致；细分类型由 ErrCode + window_resets_at metadata 区分。
		msg := pkgerrors.Message(err)
		return http.StatusTooManyRequests, "rate_limit_exceeded", msg, extractQuotaResetSeconds(err)
	}
	msg := pkgerrors.Message(err)
	if msg == "" {
		logger.L().With(
			zap.String("component", "handler.gateway.billing"),
			zap.Error(err),
		).Warn("gateway.billing_error_missing_message")
		msg = "Billing error"
	}
	return http.StatusForbidden, "billing_error", msg, 0
}
