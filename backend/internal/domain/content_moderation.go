package domain

import (
	"net/http"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
)

const (
	ContentModerationModeOff      = "off"
	ContentModerationModeObserve  = "observe"
	ContentModerationModePreBlock = "pre_block"

	// ContentModerationEngineOpenAI is the default OpenAI-compatible /v1/moderations engine.
	ContentModerationEngineOpenAI   = "openai"
	ContentModerationEngineTypeSafe = "typesafe"

	ContentModerationAPIKeysModeAppend  = "append"
	ContentModerationAPIKeysModeReplace = "replace"

	ContentModerationActionOpenAISafety    = "openai_safety"
	ContentModerationInvalidPromptCategory = ContentModerationActionOpenAISafety + ":invalid_prompt"
	ContentModerationActionClaudeSafeguard = "claude_safeguard"
	MaxFlaggedModerationExcerptRunes       = 4000
	MaxModerationCategoryRunes             = 64
	ContentModerationActionAllow           = "allow"
	ContentModerationActionBlock           = "block"
	ContentModerationActionHashBlock       = "hash_block"
	ContentModerationActionKeywordBlock    = "keyword_block"
	ContentModerationActionError           = "error"
	ContentModerationActionImageSafety     = "image_safety"
	ContentModerationActionCyberPolicy     = "cyber_policy" // cyber_policy 硬阻断的风控日志 action（封号计数排除按此值过滤）

	ContentModerationKeywordCategory = "keyword"

	ContentModerationKeywordModeKeywordOnly   = "keyword_only"
	ContentModerationKeywordModeKeywordAndAPI = "keyword_and_api"
	ContentModerationKeywordModeAPIOnly       = "api_only"

	ContentModerationModelFilterAll     = "all"
	ContentModerationModelFilterInclude = "include"
	ContentModerationModelFilterExclude = "exclude"

	ContentModerationProtocolAnthropicMessages = "anthropic_messages"
	ContentModerationProtocolOpenAIResponses   = "openai_responses"
	ContentModerationProtocolOpenAIChat        = "openai_chat_completions"
	ContentModerationProtocolGemini            = "gemini"
	ContentModerationProtocolOpenAIImages      = "openai_images"
	ContentModerationProtocolTypeSafeSystemOne = "typesafe_systemone"

	DefaultContentModerationBaseURL   = "https://api.openai.com"
	DefaultContentModerationModel     = "omni-moderation-latest"
	DefaultContentModerationTimeoutMS = 3000
	MaxContentModerationTimeoutMS     = 30000
	MaxModerationInputRunes           = 12000
	MaxModerationExcerptRunes         = 240

	DefaultContentModerationWorkerCount          = 4
	MaxContentModerationWorkerCount              = 32
	DefaultContentModerationQueueSize            = 32768
	MaxContentModerationQueueSize                = 100000
	DefaultContentModerationBanThreshold         = 10
	DefaultContentModerationViolationWindowHours = 720
	DefaultContentModerationBlockHTTPStatus      = http.StatusForbidden
	DefaultContentModerationBlockMessage         = "内容审计命中风险规则，请调整输入后重试"
	DefaultContentModerationRetryCount           = 2
	MaxContentModerationRetryCount               = 5
	DefaultContentModerationHitRetentionDays     = 180
	DefaultContentModerationNonHitRetentionDays  = 3
	MaxContentModerationRetentionDays            = 3650
	MaxContentModerationNonHitRetentionDays      = 3
	ContentModerationKeyRateLimitFreezeDuration  = time.Minute
	ContentModerationKeyAuthFreezeDuration       = 10 * time.Minute
	ContentModerationKeyHTTPErrorFreezeDuration  = 10 * time.Second
	MaxContentModerationInputImages              = 1
	MaxContentModerationTestImages               = MaxContentModerationInputImages
	MaxContentModerationTestImageBytes           = 8 * 1024 * 1024
	MaxContentModerationTestImageDataURLBytes    = 12 * 1024 * 1024
	MaxContentModerationBlockedKeywords          = 10000
	MaxContentModerationBlockedKeywordRunes      = 200
	MaxContentModerationModelFilterModels        = 1000
	MaxContentModerationModelFilterRunes         = 200

	ContentModerationCleanupInterval = 24 * time.Hour
	ContentModerationCleanupTimeout  = 30 * time.Minute
	ContentModerationCleanupDelay    = 5 * time.Minute

	ContentModerationRuntimeCacheTTL       = time.Second
	ContentModerationRuntimeRefreshTimeout = 5 * time.Second
)

type ContentModerationLog struct {
	ID                int64                        `json:"id"`
	RequestID         string                       `json:"request_id"`
	UserID            *int64                       `json:"user_id,omitempty"`
	UserEmail         string                       `json:"user_email"`
	APIKeyID          *int64                       `json:"api_key_id,omitempty"`
	APIKeyName        string                       `json:"api_key_name"`
	GroupID           *int64                       `json:"group_id,omitempty"`
	GroupName         string                       `json:"group_name"`
	Endpoint          string                       `json:"endpoint"`
	Provider          string                       `json:"provider"`
	Model             string                       `json:"model"`
	Mode              string                       `json:"mode"`
	Action            string                       `json:"action"`
	Flagged           bool                         `json:"flagged"`
	HighestCategory   string                       `json:"highest_category"`
	HighestScore      float64                      `json:"highest_score"`
	MatchedKeyword    string                       `json:"matched_keyword"`
	CategoryScores    map[string]float64           `json:"category_scores"`
	ThresholdSnapshot map[string]float64           `json:"threshold_snapshot"`
	InputExcerpt      string                       `json:"input_excerpt"`
	UpstreamLatencyMS *int                         `json:"upstream_latency_ms,omitempty"`
	Error             string                       `json:"error"`
	ViolationCount    int                          `json:"violation_count"`
	AutoBanned        bool                         `json:"auto_banned"`
	EmailSent         bool                         `json:"email_sent"`
	UserStatus        string                       `json:"user_status"`
	QueueDelayMS      *int                         `json:"queue_delay_ms,omitempty"`
	EngineMeta        *ContentModerationEngineMeta `json:"engine_meta,omitempty"`
	CreatedAt         time.Time                    `json:"created_at"`
}

type ContentModerationLogFilter struct {
	Pagination pagination.PaginationParams
	Result     string
	GroupID    *int64
	Endpoint   string
	Search     string
	From       *time.Time
	To         *time.Time
}

type ContentModerationCleanupResult struct {
	DeletedHit    int64     `json:"deleted_hit"`
	DeletedNonHit int64     `json:"deleted_non_hit"`
	FinishedAt    time.Time `json:"finished_at"`
}
