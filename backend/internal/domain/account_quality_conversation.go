package domain

// Only final answers and provider identifiers are retained. Never copy request
// bodies, credentials, errors, or reasoning text into this public projection.
type AccountQualityStageDetail struct {
	CodeMatch            *AccountQualityCodeMatch `json:"code_match,omitempty"`
	PreviewStatus        string                   `json:"preview_status,omitempty"`
	PreviewHTML          string                   `json:"preview_html,omitempty"`
	PreviewHTMLTruncated bool                     `json:"preview_html_truncated,omitempty"`
	OutputInterrupted    bool                     `json:"output_interrupted,omitempty"`
	AnalysisWarning      string                   `json:"analysis_warning,omitempty"`
	Status               string                   `json:"status"`
	ConversationID       string                   `json:"conversation_id,omitempty"`
	ResponseID           string                   `json:"response_id,omitempty"`
	Answer               string                   `json:"answer"`
	AnswerTruncated      bool                     `json:"answer_truncated,omitempty"`
	ReasoningTokens      *int64                   `json:"reasoning_tokens,omitempty"`
}

type AccountQualityProbeDetails struct {
	Stage1  *AccountQualityStageDetail     `json:"stage1,omitempty"`
	Stage2  *AccountQualityStageDetail     `json:"stage2,omitempty"`
	Runtime *AccountQualityRuntimeSnapshot `json:"runtime,omitempty"`
}
