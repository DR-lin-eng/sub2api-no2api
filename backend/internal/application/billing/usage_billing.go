package billing

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"

	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
)

var ErrUsageBillingRequestIDRequired = errors.New("usage billing request_id is required")

// 通用余额冻结（reserve/capture/release）错误，供非 BatchImage 的异步任务复用。
var (
	ErrBalanceHoldInsufficientBalance = infraerrors.New(http.StatusPaymentRequired, "BALANCE_HOLD_INSUFFICIENT_BALANCE", "insufficient balance for balance hold")
	ErrBalanceHoldCostExceedsHold     = infraerrors.New(http.StatusConflict, "BALANCE_HOLD_COST_EXCEEDS_HOLD", "settlement cost exceeds held balance")
	ErrBalanceHoldFailed              = infraerrors.New(http.StatusBadGateway, "BALANCE_HOLD_FAILED", "balance hold failed")
	ErrBalanceHoldNotFound            = infraerrors.New(http.StatusNotFound, "BALANCE_HOLD_NOT_FOUND", "balance hold not found")
	// 视频单价既没有分组配置价、模型也没有内置每秒价时拒绝计费，不做任何价格猜测。
	ErrVideoPriceNotConfigured = infraerrors.New(http.StatusServiceUnavailable, "VIDEO_PRICE_NOT_CONFIGURED", "video price is not configured for this model and resolution")
	// 图片单价既没有分组配置价、模型也没有显式定价时拒绝计费，不做任何价格猜测。
	ErrImagePriceNotConfigured = infraerrors.New(http.StatusServiceUnavailable, "IMAGE_PRICE_NOT_CONFIGURED", "image price is not configured for this model and size")
)

const (
	balanceHoldRequestPrefix    = "balance_hold:"
	balanceCaptureRequestPrefix = "balance_capture:"
	balanceReleaseRequestPrefix = "balance_release:"
)

func BalanceHoldRequestID(holdKey string) string {
	return balanceHoldRequestPrefix + strings.TrimSpace(holdKey)
}

func BalanceCaptureRequestID(holdKey string) string {
	return balanceCaptureRequestPrefix + strings.TrimSpace(holdKey)
}

func BalanceReleaseRequestID(holdKey string) string {
	return balanceReleaseRequestPrefix + strings.TrimSpace(holdKey)
}

func HashUsageRequestPayload(payload []byte) string {
	if len(payload) == 0 {
		return ""
	}
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}

func HashAPIKeyAuthCacheKey(apiKey string) string {
	if apiKey == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(apiKey))
	return hex.EncodeToString(sum[:])
}

// 余额冻结记录状态。pending 表示金额仍在 frozen_balance 中等待结算或释放。
const (
	BalanceHoldStatusPending  = "pending"
	BalanceHoldStatusSettled  = "settled"
	BalanceHoldStatusReleased = "released"
)
