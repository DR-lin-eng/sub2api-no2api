package domain

// Bedrock 错误文案（小写，与 extractUpstreamErrorMessage 的结果比对）。
// 400 ValidationException 会把请求里的非法字段名回显进消息，账号级判定只认整句或固定开头，
// 不按子串匹配，避免请求内容触发停号。
const (
	// 400 ValidationException：AWS 封禁账号后所有调用返回的完整消息。
	BedrockAccountBlockedMessage = "operation not allowed"
	// 404 ResourceNotFoundException：账号未提交 Anthropic 模型用例表单时消息的开头。
	BedrockUseCaseMissingPrefix = "model use case details have not been submitted"
	// 5xx：Bedrock 内容过滤拦截了请求或输出。
	BedrockContentFilterMarker = "blocked by content filtering policy"

	BedrockThrottlingReason = "bedrock_throttling"
)
