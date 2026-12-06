package settings

import (
	"time"
)

const (
	// ChatGPT internal API for OAuth accounts
	ChatgptCodexURL = "https://chatgpt.com/backend-api/codex/responses"
	// OpenAI Platform API for API Key accounts (fallback)
	OpenaiPlatformAPIURL            = "https://api.openai.com/v1/responses"
	OpenaiPlatformAPIInputTokensURL = "https://api.openai.com/v1/responses/input_tokens"
	OpenaiStickySessionTTL          = time.Hour // 粘性会话TTL
	// Keep the fingerprint suffix in one place so a runtime version can rebuild
	// the canonical User-Agent without duplicating its wire shape.
	CodexCLIUserAgentSuffix = " (Ubuntu 22.4.0; x86_64) xterm-256color"
	CodexCLIUserAgent       = "codex_cli_rs/" + CodexCLIVersion + CodexCLIUserAgentSuffix
	// codex_cli_only 拒绝时单个请求头日志长度上限（字符）
	CodexCLIOnlyHeaderValueMaxBytes = 256

	// OpenAI WS Mode 失败后的重连次数上限（不含首次尝试）。
	// 与 Codex 客户端保持一致：失败后最多重连 5 次。
	OpenAIWSReconnectRetryLimit = 5
	// 上游错误体只需要提取错误 JSON/日志摘要，默认 512KiB 避免错误风暴叠加大请求体。
	OpenAIUpstreamErrorBodyReadLimit int64 = 512 << 10
	// OpenAI WS Mode 重连退避默认值（可由配置覆盖）。
	OpenAIWSRetryBackoffInitialDefault = 120 * time.Millisecond
	OpenAIWSRetryBackoffMaxDefault     = 2 * time.Second
	OpenAIWSRetryJitterRatioDefault    = 0.2
	OpenAICompactSessionSeedKey        = "openai_compact_session_seed"
	OpenAIUpstreamEndpointContextKey   = "openai_actual_upstream_endpoint"
	// Compile-time fallback. Runtime identity normally follows the latest stable
	// official Codex release through OpenAICodexVersionSyncService.
	CodexCLIVersion = "0.146.0"
	// Codex 限额快照仅用于后台展示/诊断，不需要每个成功请求都立即落库。
	OpenAICodexSnapshotPersistMinInterval = 30 * time.Second
	// 配额自动暂停时，超过该时长仍未刷新的 used% 快照视为陈旧，不再据此暂停账号。
	// 被暂停的账号收不到流量，其快照永远不会从上游响应头刷新；该兜底让账号在快照
	// 陈旧时放行一次请求，从而通过正常响应头自愈，而无需等待整个窗口（5h/7d）重置。
	OpenAICodexAutoPauseStaleAfter = 2 * time.Hour
)
