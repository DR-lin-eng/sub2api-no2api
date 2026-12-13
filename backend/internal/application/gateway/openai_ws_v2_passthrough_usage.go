package gateway

import (
	"net/http"
	"strings"
	"sync/atomic"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	openaiwsv2 "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws/v2"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/tidwall/gjson"
)

type openAIWSPassthroughUsageMeta struct {
	serviceTier     atomic.Pointer[string]
	reasoningEffort atomic.Pointer[string]
	// requestedReasoningEffort is the client effort when group policy rewrote it.
	requestedReasoningEffort atomic.Pointer[string]
	requestModel             atomic.Pointer[string]
	upstreamModel            atomic.Pointer[string]

	// 仅在 client->upstream filter goroutine 中读写；Load 侧通过上方原子指针同步。
	sessionRequestModel string
}

func newOpenAIWSPassthroughUsageMeta(initialRequestModel string, firstFrame []byte) *openAIWSPassthroughUsageMeta {
	meta := &openAIWSPassthroughUsageMeta{
		sessionRequestModel: strings.TrimSpace(initialRequestModel),
	}
	if meta.sessionRequestModel == "" {
		meta.sessionRequestModel = openAIWSPassthroughRequestModelForFrame(firstFrame)
	}
	return meta
}

func (m *openAIWSPassthroughUsageMeta) initFromFirstFrame(policyOutput []byte, mappedModel string, requestedReasoningEffort *string) {
	if m == nil {
		return
	}
	m.requestedReasoningEffort.Store(requestedReasoningEffort)
	m.serviceTier.Store(extractOpenAIServiceTierFromBody(policyOutput))
	m.reasoningEffort.Store(extractOpenAIReasoningEffortFromBody(policyOutput, mappedModel, m.sessionRequestModel))
	m.storeTurnModels(m.sessionRequestModel, policyOutput)
}

func (m *openAIWSPassthroughUsageMeta) updateSessionRequestModel(payload []byte) {
	if m == nil {
		return
	}
	if model := openAIWSPassthroughRequestModelFromSessionFrame(payload); model != "" {
		m.sessionRequestModel = model
	}
}

func (m *openAIWSPassthroughUsageMeta) requestModelForFrame(payload []byte) string {
	if m == nil {
		return openAIWSPassthroughRequestModelForFrame(payload)
	}
	if model := openAIWSPassthroughRequestModelForFrame(payload); model != "" {
		return model
	}
	return m.sessionRequestModel
}

func (m *openAIWSPassthroughUsageMeta) updateFromResponseCreate(policyOutput []byte, mappedModel string, requestModelForFrame string, requestedReasoningEffort *string) {
	if m == nil {
		return
	}
	m.requestedReasoningEffort.Store(requestedReasoningEffort)
	m.serviceTier.Store(extractOpenAIServiceTierFromBody(policyOutput))
	m.reasoningEffort.Store(extractOpenAIReasoningEffortFromBody(policyOutput, mappedModel, requestModelForFrame))
	m.storeTurnModels(requestModelForFrame, policyOutput)
}

func (m *openAIWSPassthroughUsageMeta) storeTurnModels(requestModel string, upstreamPayload []byte) {
	if m == nil {
		return
	}
	requestModel = strings.TrimSpace(requestModel)
	upstreamModel := strings.TrimSpace(gjson.GetBytes(upstreamPayload, "model").String())
	if upstreamModel == "" {
		upstreamModel = requestModel
	}
	m.requestModel.Store(openAIWSTrimmedStringPtr(requestModel))
	m.upstreamModel.Store(openAIWSTrimmedStringPtr(upstreamModel))
}

func (m *openAIWSPassthroughUsageMeta) turnModels(fallback string) (string, string) {
	requestModel := strings.TrimSpace(fallback)
	upstreamModel := requestModel
	if m == nil {
		return requestModel, upstreamModel
	}
	if current := m.requestModel.Load(); current != nil && strings.TrimSpace(*current) != "" {
		requestModel = strings.TrimSpace(*current)
	}
	if current := m.upstreamModel.Load(); current != nil && strings.TrimSpace(*current) != "" {
		upstreamModel = strings.TrimSpace(*current)
	}
	return requestModel, upstreamModel
}

func openAIWSTrimmedStringPtr(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return &value
}

func openAIWSDifferentModel(requestModel, upstreamModel string) string {
	upstreamModel = strings.TrimSpace(upstreamModel)
	if upstreamModel == "" || upstreamModel == strings.TrimSpace(requestModel) {
		return ""
	}
	return upstreamModel
}

func openAIWSPassthroughRequestModelForFrame(payload []byte) string {
	if len(payload) == 0 || strings.TrimSpace(gjson.GetBytes(payload, "type").String()) != "response.create" {
		return ""
	}
	return strings.TrimSpace(gjson.GetBytes(payload, "model").String())
}

func openAIWSPassthroughRequestModelFromSessionFrame(payload []byte) string {
	if len(payload) == 0 || strings.TrimSpace(gjson.GetBytes(payload, "type").String()) != "session.update" {
		return ""
	}
	return strings.TrimSpace(gjson.GetBytes(payload, "session.model").String())
}

func (m *openAIWSPassthroughUsageMeta) finalResult(relayResult *openaiwsv2.RelayResult, handshakeHeaders http.Header) *domain.OpenAIForwardResult {
	resultRequestModel, resultUpstreamModel := m.turnModels(relayResult.RequestModel)
	return &domain.OpenAIForwardResult{
		RequestID: relayResult.RequestID,
		Usage: domain.OpenAIUsage{
			InputTokens:                 relayResult.Usage.InputTokens,
			ImageInputTokens:            relayResult.Usage.ImageInputTokens,
			OutputTokens:                relayResult.Usage.OutputTokens,
			ReasoningTokens:             relayResult.Usage.ReasoningTokens,
			CacheCreationInputTokens:    relayResult.Usage.CacheCreationInputTokens,
			CacheCreation30mInputTokens: relayResult.Usage.CacheCreation30mTokens,
			CacheCreation12hInputTokens: relayResult.Usage.CacheCreation12hTokens,
			CacheReadInputTokens:        relayResult.Usage.CacheReadInputTokens,
			ImageOutputTokens:           relayResult.Usage.ImageOutputTokens,
		},
		Model:                         resultRequestModel,
		UpstreamModel:                 openAIWSDifferentModel(resultRequestModel, resultUpstreamModel),
		UpstreamResponseModel:         relayResult.ResponseModel,
		UpstreamResponseModelConflict: relayResult.ResponseModelConflict,
		ServiceTier:                   m.serviceTier.Load(),
		ReasoningEffort:               m.reasoningEffort.Load(),
		RequestedReasoningEffort:      m.requestedReasoningEffort.Load(),
		Stream:                        true,
		OpenAIWSMode:                  true,
		UpstreamTerminalEvent:         openaiws.NormalizeOpenAIWSTerminalEvent(relayResult.TerminalEventType),
		ResponseHeaders:               openaiws.CloneHeader(handshakeHeaders),
		Duration:                      relayResult.Duration,
		FirstTokenMs:                  relayResult.FirstTokenMs,
		OpenAITiming:                  relayResult.OpenAITiming,
	}
}
