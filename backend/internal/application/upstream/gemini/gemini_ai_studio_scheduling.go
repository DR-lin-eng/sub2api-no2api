package gemini

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// SelectAccountForAIStudioEndpoints selects an account that is likely to
// succeed against generativelanguage.googleapis.com (for example, models GETs).
func (s *GeminiMessagesCompatService) SelectAccountForAIStudioEndpoints(ctx context.Context, groupID *int64) (*domain.Account, error) {
	return s.SelectAccountForAIStudioEndpointsWithExclusions(ctx, groupID, nil)
}

// SelectAccountForAIStudioEndpointsWithExclusions keeps metadata retries away
// from accounts whose scheduling state changed after a queued slot was granted.
func (s *GeminiMessagesCompatService) SelectAccountForAIStudioEndpointsWithExclusions(ctx context.Context, groupID *int64, excludedAccountIDs map[int64]struct{}) (*domain.Account, error) {
	candidates, routed := domain.ApiKeyGroupRoutingCandidates(ctx, groupID)
	if !routed {
		return s.selectAccountForAIStudioEndpointsWithExclusionsInGroup(ctx, groupID, excludedAccountIDs)
	}
	var lastErr = domain.ErrNoAvailableAccounts
	for i := range candidates {
		candidateID := candidates[i].GroupID
		account, err := s.selectAccountForAIStudioEndpointsWithExclusionsInGroup(
			domain.WithAPIKeyGroupRoutingAttempt(ctx, candidates[i]),
			&candidateID,
			excludedAccountIDs,
		)
		if err == nil && account != nil {
			domain.MarkAPIKeyGroupRoutingSelected(ctx, candidateID)
			return account, nil
		}
		if err != nil {
			lastErr = err
			if !errors.Is(err, domain.ErrNoAvailableAccounts) {
				return nil, err
			}
		}
	}
	return nil, lastErr
}

func (s *GeminiMessagesCompatService) selectAccountForAIStudioEndpointsWithExclusionsInGroup(ctx context.Context, groupID *int64, excludedAccountIDs map[int64]struct{}) (*domain.Account, error) {
	accounts, err := s.listSchedulableAccountsOnce(ctx, groupID, domain.PlatformGemini, true)
	if err != nil {
		return nil, fmt.Errorf("query accounts failed: %w", err)
	}

	var selected *domain.Account
	for i := range accounts {
		account := &accounts[i]
		if account.Platform != domain.PlatformGemini || len(account.GetModelMapping()) != 0 {
			continue
		}
		if _, excluded := excludedAccountIDs[account.ID]; excluded {
			continue
		}
		if selected == nil || preferAIStudioMetadataAccount(account, selected) {
			selected = account
		}
	}
	if selected == nil {
		return nil, fmt.Errorf("%w: no available Gemini accounts", domain.ErrNoAvailableAccounts)
	}
	return s.hydrateSelectedAccount(ctx, groupID, selected)
}

func preferAIStudioMetadataAccount(candidate, selected *domain.Account) bool {
	candidateRank := aiStudioMetadataAccountRank(candidate)
	selectedRank := aiStudioMetadataAccountRank(selected)
	if candidateRank != selectedRank {
		return candidateRank < selectedRank
	}
	if candidate.Priority != selected.Priority {
		return candidate.Priority < selected.Priority
	}
	switch {
	case candidate.LastUsedAt == nil && selected.LastUsedAt != nil:
		return true
	case candidate.LastUsedAt != nil && selected.LastUsedAt == nil:
		return false
	case candidate.LastUsedAt == nil && selected.LastUsedAt == nil:
		return candidate.Type == domain.AccountTypeOAuth && selected.Type != domain.AccountTypeOAuth
	default:
		return candidate.LastUsedAt.Before(*selected.LastUsedAt)
	}
}

func aiStudioMetadataAccountRank(account *domain.Account) int {
	if account == nil {
		return 999
	}
	switch account.Type {
	case domain.AccountTypeAPIKey:
		if strings.TrimSpace(account.GetCredential("api_key")) != "" {
			return 0
		}
		return 9
	case domain.AccountTypeOAuth:
		if strings.TrimSpace(account.GetCredential("project_id")) == "" {
			return 1
		}
		if strings.TrimSpace(account.GetCredential("oauth_type")) == "ai_studio" {
			return 2
		}
		return 3
	case domain.AccountTypeServiceAccount:
		return 999
	default:
		return 10
	}
}
