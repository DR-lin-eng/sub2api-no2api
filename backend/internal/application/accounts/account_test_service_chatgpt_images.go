package accounts

import (
	context "context"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	gin "github.com/gin-gonic/gin"
)

// Configured admin probes follow the same protocol toggle and session adapter
// as gateway requests. The low-level tester without settings retains its legacy
// probe contract, as it cannot advertise a selected gateway protocol.
type accountAppImageTestRunner interface {
	RunChatGPTAppImageTest(*gin.Context, context.Context, *domain.Account, string, string, gatewaycore.ChatGPTAppImageTestDependencies, func(*gin.Context, domain.TestEvent), func(*gin.Context, string) error) error
}

func (s *AccountTestService) testChatGPTAppImage(c *gin.Context, ctx context.Context, account *domain.Account, model, prompt string) error {
	deps := gatewaycore.ChatGPTAppImageTestDependencies{
		Config: s.cfg, Upstream: s.httpUpstream, Accounts: s.accountRepo, Settings: s.settingService, TLSProfiles: s.tlsFPProfileService,
	}
	if runner, ok := s.oauthGatewayLimiter.(accountAppImageTestRunner); ok {
		return runner.RunChatGPTAppImageTest(c, ctx, account, model, prompt, deps, s.sendEvent, s.sendErrorAndEnd)
	}
	return gatewaycore.RunChatGPTAppImageTest(c, ctx, account, model, prompt, deps, s.sendEvent, s.sendErrorAndEnd)
}
