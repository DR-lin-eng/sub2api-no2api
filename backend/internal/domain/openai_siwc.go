package domain

import (
	"strings"
)

const OpenAIAuthModeSIWC = "siwc"

func (a *Account) IsOpenAISIWC() bool {
	return a != nil && a.IsOpenAIOAuth() && strings.EqualFold(strings.TrimSpace(a.GetCredential("auth_mode")), OpenAIAuthModeSIWC)
}
