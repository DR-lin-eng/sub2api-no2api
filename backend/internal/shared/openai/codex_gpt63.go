package openai

import (
	_ "embed"
	"encoding/json"
	"strings"
)

// Source descriptor from openai/codex rust-v0.177.3, models-manager/models.json.
//
//go:embed codex_gpt63_astra.json
var CodexGPT63AstraMetadata []byte

func IsGPT63AstraModelSpelling(model string) bool {
	model = strings.ToLower(strings.TrimSpace(model))
	if slash := strings.LastIndexByte(model, '/'); slash >= 0 {
		model = model[slash+1:]
	}
	model = strings.ReplaceAll(model, "_", "-")
	if strings.ContainsAny(model, " \t\n\r") {
		model = strings.Join(strings.Fields(model), "-")
	}
	for strings.Contains(model, "--") {
		model = strings.ReplaceAll(model, "--", "-")
	}
	if strings.HasPrefix(model, "gpt6.") {
		model = "gpt-6." + strings.TrimPrefix(model, "gpt6.")
	}
	if model == "gpt-6.3-astra" {
		return true
	}
	suffix, ok := strings.CutPrefix(model, "gpt-6.3-astra-")
	if !ok {
		return false
	}
	switch suffix {
	case "none", "minimal", "low", "medium", "high", "xhigh", "max", "openai-compact":
		return true
	}
	return isGPT63DateSuffix(suffix)
}

func isGPT63DateSuffix(value string) bool {
	if len(value) != 10 || value[4] != '-' || value[7] != '-' {
		return false
	}
	for i, r := range value {
		if i == 4 || i == 7 {
			continue
		}
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

var instructionsGPT63Astra = func() string {
	var envelope struct {
		ModelMessages struct {
			Instructions string `json:"instructions_template"`
		} `json:"model_messages"`
	}
	if err := json.Unmarshal(CodexGPT63AstraMetadata, &envelope); err != nil || envelope.ModelMessages.Instructions == "" {
		panic("invalid embedded GPT-6.3 Astra Codex metadata")
	}
	return envelope.ModelMessages.Instructions
}()
