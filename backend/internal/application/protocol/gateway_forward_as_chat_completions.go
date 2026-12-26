package protocol

// Chat and Responses accept nested and flat reasoning fields.
func ExtractCCReasoningEffortFromBody(body []byte, modelCandidates ...string) *string {
	return ExtractResponsesReasoningEffortFromBody(body, modelCandidates...)
}
