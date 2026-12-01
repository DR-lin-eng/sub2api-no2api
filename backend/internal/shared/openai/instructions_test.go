package openai

import (
	"strings"
	"testing"
)

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// CodexBaseInstructionsForModel 应按模型返回对应的真实 Codex base prompt。
func TestCodexBaseInstructionsForModel(t *testing.T) {
	cases := []struct {
		model    string
		wantHead string
	}{
		{"gpt-5-codex", "You are Codex, based on GPT-5"},
		{"gpt-5.3-codex", "You are Codex, based on GPT-5"},
		{"gpt-5.3-codex-spark", "You are Codex, based on GPT-5"},
		{"gpt-5.1-codex-max", "You are Codex, based on GPT-5"},
		{"gpt-5.2-codex", "You are Codex, based on GPT-5"},
		{"gpt-5.5", "You are Codex, a coding agent based on GPT-5"},
		{"gpt-6-astra", "You are Codex, an agent based on GPT-6"},
		{"gpt-6.2-astra", "You are Codex, an agent based on GPT-6"},
		{"openai/GPT6.2_SOL-max", "You are Codex, an agent based on GPT-6"},
		{"gpt-6.1-sol", "You are Codex, an agent based on GPT-6"},
		{"gpt-6-sol", "You are Codex, an agent based on GPT-6"},
		{"openai/gpt-6-luna-2026-09-23", "You are Codex, an agent based on GPT-6"},
		{"openai/GPT6_ASTRA", "You are Codex, an agent based on GPT-6"},
		{"openai/gpt-6-astra-2026-09-01", "You are Codex, an agent based on GPT-6"},
		{"gpt-6", "You are Codex, an agent based on GPT-6"},
		{"gpt-6.1-terra", "You are Codex, an agent based on GPT-6"},
		{" GPT-5.5 ", "You are Codex, a coding agent based on GPT-5"},
		{"gpt-5.2", "You are GPT-5.2 running in the Codex CLI"},
		{"gpt-5.1", "You are GPT-5.1 running in the Codex CLI"},
		{"gpt-5", "You are Codex, a coding agent based on GPT-5"},   // 回退到最新（GPT-5.5）
		{"gpt-5.4", "You are Codex, a coding agent based on GPT-5"}, // 未单独维护 → 最新
		{"gpt-5.3", "You are Codex, a coding agent based on GPT-5"}, // 未单独维护 → 最新
		{"some-unknown-model", "You are Codex, a coding agent based on GPT-5"},
		{"", "You are Codex, a coding agent based on GPT-5"}, // 回退到最新
	}
	for _, c := range cases {
		got := strings.TrimSpace(CodexBaseInstructionsForModel(c.model))
		if got == "" {
			t.Errorf("model %q: got empty instructions", c.model)
			continue
		}
		if !strings.HasPrefix(got, c.wantHead) {
			t.Errorf("model %q: got prefix %q, want %q", c.model, firstLine(got), c.wantHead)
		}
	}
}

func TestModelSpecificCodexInstructionsAreOptIn(t *testing.T) {
	models := []string{"gpt-5.6", "gpt-6-sol", "openai/gpt-6-luna-2026-09-23"}
	before := make(map[string]string, len(models))
	for _, model := range models {
		before[model] = CodexBaseInstructionsForModel(model)
	}

	SetModelSpecificCodexInstructions(true)
	t.Cleanup(func() { SetModelSpecificCodexInstructions(false) })
	if got := CodexBaseInstructionsForModel("gpt-5.6"); got != instructionsGPT56 {
		t.Fatalf("gpt-5.6 should use its dedicated prompt when enabled")
	}
	if got := CodexBaseInstructionsForModel("gpt-6-sol"); got != instructionsGPT6Sol {
		t.Fatalf("gpt-6-sol should use its dedicated prompt when enabled")
	}
	if got := CodexBaseInstructionsForModel("openai/gpt-6-luna-2026-09-23"); got != instructionsGPT6Luna {
		t.Fatalf("gpt-6-luna should use its dedicated prompt when enabled")
	}
	if got := CodexBaseInstructionsForModel("gpt-5.6-codex"); got != DefaultInstructions {
		t.Fatalf("codex models keep the codex prompt")
	}
	if got := CodexBaseInstructionsForModel("gpt-6.1-sol"); got == instructionsGPT6Sol {
		t.Fatalf("gpt-6.1-sol must not be redirected")
	}

	SetModelSpecificCodexInstructions(false)
	for _, model := range models {
		if got := CodexBaseInstructionsForModel(model); got != before[model] {
			t.Fatalf("%s prompt changed while disabled", model)
		}
	}
}
