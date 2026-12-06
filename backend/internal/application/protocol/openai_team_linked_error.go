package protocol

import (
	"context"
	"time"
)

const (
	OpenAITeamLinkedErrorDedupTTL      = 60 * time.Second
	OpenAITeamLinkedErrorFanoutTimeout = 30 * time.Second
	OpenAITeamLinkedErrorBlockReason   = "team_linked_error"
)

type OpenAIWorkspaceRevocationRepository interface {
	RevokeOpenAIWorkspaceAccounts(context.Context, string, string) ([]int64, error)
}
