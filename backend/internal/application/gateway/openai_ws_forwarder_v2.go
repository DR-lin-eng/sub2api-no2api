package gateway

import (
	"context"
	"errors"
	"time"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/gin-gonic/gin"
)

func (s *OpenAIGatewayService) forwardOpenAIWSV2(
	ctx context.Context,
	c *gin.Context,
	account *domain.Account,
	reqBody map[string]any,
	token string,
	decision domain.OpenAIWSProtocolDecision,
	isCodexCLI bool,
	reqStream bool,
	originalModel string,
	mappedModel string,
	startTime time.Time,
	attempt int,
	lastFailureReason string,
	agentTaskRecoveryTried *bool,
	fingerprintIDs *codexFingerprintIDs,
	allowAuthRecovery bool,
) (*domain.OpenAIForwardResult, error) {
	if s == nil || account == nil {
		return nil, openaiws.WrapOpenAIWSFallback("invalid_state", errors.New("service or account is nil"))
	}

	attemptState := openAIWSForwardAttempt{
		service: s, ctx: ctx, c: c, account: account, decision: decision,
		stream: reqStream, isCodexCLI: isCodexCLI, originalModel: originalModel,
		mappedModel: mappedModel, startTime: startTime, fingerprintIDs: fingerprintIDs,
		allowAuthRecovery: allowAuthRecovery,
		visibleOutputTTFT: s.useOpenAIVisibleOutputTTFT(ctx),
	}
	if err := attemptState.prepare(reqBody, token, attempt, lastFailureReason); err != nil {
		return nil, err
	}

	acquireCtx, acquireCancel := context.WithTimeout(ctx, s.openAIWSAcquireTimeout())
	defer acquireCancel()
	lease, err := attemptState.acquire(acquireCtx, agentTaskRecoveryTried)
	if err != nil {
		return nil, err
	}
	relay := openAIWSResponseRelay{
		openAIWSForwardAttempt: &attemptState,
		lease:                  lease,
	}
	defer func() {
		if !relay.cleanExit {
			lease.MarkBroken()
		}
		lease.Release()
	}()

	attemptState.observeHandshake(lease)
	if err := attemptState.sendRequest(lease, reqBody); err != nil {
		return nil, err
	}
	return relay.run(reqBody)
}
