package domain

import (
	"strings"
)

type OpenAIResponsesImageAPIBridgeItem struct {
	ID            string `json:"id"`
	Type          string `json:"type"`
	Status        string `json:"status"`
	Result        string `json:"result,omitempty"`
	RevisedPrompt string `json:"revised_prompt,omitempty"`
	OutputFormat  string `json:"output_format,omitempty"`
	Size          string `json:"size,omitempty"`
	Quality       string `json:"quality,omitempty"`
	Background    string `json:"background,omitempty"`
}

type OpenAIResponsesImageOutputItem = OpenAIResponsesImageAPIBridgeItem

func (a *Account) ForcedOpenAIResponsesImageModel(requestModel string) (string, bool) {
	if !a.ForceOpenAIImageAPI() {
		return "", false
	}
	mapped := strings.TrimSpace(a.GetMappedModel(requestModel))
	return mapped, IsGPTImageGenerationModel(mapped)
}
