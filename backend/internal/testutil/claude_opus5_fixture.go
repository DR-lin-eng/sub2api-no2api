package testutil

// Claude Opus 5 官方定价（USD per token）：$5 输入 / $25 输出 per MTok。
const (
	Opus5InputPricePerToken         = 5e-6
	Opus5OutputPricePerToken        = 25e-6
	Opus5CacheCreationPricePerToken = 6.25e-6
	Opus5CacheReadPricePerToken     = 0.5e-6
)
