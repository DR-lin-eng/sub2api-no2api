package gateway

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func (s *OpenAIGatewayService) ImageProtocolForGroup(ctx context.Context, groupID int64, platform, protocol string) string {
	if protocol != "chatgpt_app" || platform != domain.PlatformOpenAI || s == nil || s.accountRepo == nil {
		return protocol
	}
	ctx = s.WithImageScheduling(WithOpenAIImagesEndpoint(ctx), "")
	accounts, err := s.accountRepo.ListSchedulableByGroupIDAndPlatform(ctx, groupID, domain.PlatformOpenAI)
	if err != nil || len(accounts) == 0 {
		return protocol
	}
	for index := range accounts {
		account := &accounts[index]
		if account.IsShadow() {
			return "chatgpt_app"
		}
		if account.IsOpenAIOAuth() && !account.IsOpenAISIWC() && !account.IsOpenAIPersonalAccessToken() && !account.IsOpenAIAgentIdentity() {
			return "chatgpt_app"
		}
	}
	return "legacy"

}
