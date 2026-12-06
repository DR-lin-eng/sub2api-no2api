package settings

import (
	"time"
)

const (
	OpenAICodexDefaultTurnStateCharacters = 292
	OpenAICodexAutoTurnStateTTL           = time.Hour
	OpenAICodexAutoTurnStateMissTTL       = 5 * time.Second
	OpenAICodexAutoTurnStateMaxEntries    = 4096
	OpenAICodexAutoTurnStateStoreTimeout  = 100 * time.Millisecond

	OpenAICodexTurnStateModelContextKey = "openai_codex_turn_state_model"
)
