package protocol

import (
	"time"
)

// tokenRefreshTempUnschedDuration token 刷新重试耗尽后临时不可调度的持续时间
const TokenRefreshTempUnschedDuration = 10 * time.Minute

const (
	DefaultTokenRefreshCandidatePageSize        = 200
	MaxTokenRefreshCandidatePageSize            = 1000
	DefaultTokenRefreshProviderConcurrency      = 4
	MaxTokenRefreshProviderConcurrency          = 32
	DefaultTokenRefreshProviderQPS              = 2
	MaxTokenRefreshProviderQPS                  = 100
	DefaultTokenRefreshProviderFailureThreshold = 3
	MaxTokenRefreshProviderFailureThreshold     = 100
	DefaultTokenRefreshMaxRetries               = 1
	MaxTokenRefreshMaxRetries                   = 10
	MaxTokenRefreshRetryBackoff                 = 30 * time.Second
	DefaultTokenRefreshAttemptTimeout           = 15 * time.Second
	MaxTokenRefreshAttemptTimeout               = 5 * time.Minute
	MaxTokenRefreshLockSafetyMargin             = 5 * time.Second
	DefaultTokenRefreshCycleTimeout             = 4 * time.Minute
	MaxTokenRefreshCycleTimeout                 = time.Hour
	DefaultTokenRefreshCleanupTimeout           = 2 * time.Second
)
