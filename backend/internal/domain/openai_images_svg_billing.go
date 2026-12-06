package domain

// SVG authoring is a separate model invocation. Keep its usage separate from
// raster rendering until each model has been priced, including durable retries.
type OpenAIImagesSVGUsage struct {
	Model           string `json:"model"`
	InputTokens     int    `json:"input_tokens"`
	OutputTokens    int    `json:"output_tokens"`
	ReasoningTokens *int   `json:"reasoning_tokens,omitempty"`
}
