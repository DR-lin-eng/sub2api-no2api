package domain

// TestEvent represents a SSE event for account testing
type TestEvent struct {
	Type            string `json:"type"`
	Text            string `json:"text,omitempty"`
	Model           string `json:"model,omitempty"`
	Status          string `json:"status,omitempty"`
	Code            string `json:"code,omitempty"`
	ImageURL        string `json:"image_url,omitempty"`
	MimeType        string `json:"mime_type,omitempty"`
	Data            any    `json:"data,omitempty"`
	Success         bool   `json:"success,omitempty"`
	Error           string `json:"error,omitempty"`
	ConversationID  string `json:"conversation_id,omitempty"`
	ResponseID      string `json:"response_id,omitempty"`
	ReasoningTokens *int64 `json:"reasoning_tokens,omitempty"`
}
