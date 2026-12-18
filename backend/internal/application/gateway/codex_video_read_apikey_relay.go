package gateway

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openaivideo"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/responseheaders"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// Some compatible relays advertise "none" as a catalog placeholder but reject
// it on the wire. Only remove that placeholder on mapped, custom relays.
func filterVideoRelayEffort(body []byte) ([]byte, error) {
	var err error
	for _, path := range []string{"reasoning.effort", "reasoning_effort"} {
		if strings.EqualFold(strings.TrimSpace(gjson.GetBytes(body, path).Str), "none") {
			body, err = sjson.DeleteBytes(body, path)
			if err != nil {
				return nil, err
			}
		}
	}
	if reasoning := jsonview.ParseRaw(body).Get("reasoning"); reasoning.IsObject() {
		empty := true
		reasoning.ForEach(func(_, _ gjson.Result) bool { empty = false; return false })
		if empty {
			return sjson.DeleteBytes(body, "reasoning")
		}
	}
	return body, nil
}

func (s *OpenAIGatewayService) prepareVideoRelayBody(ctx context.Context, c *gin.Context, a *domain.Account, body []byte, model string) ([]byte, error) {
	var err error
	if !a.IsOpenAIPassthroughEnabled() && gjson.GetBytes(body, "model").Str != model {
		body, err = sjson.SetBytes(body, "model", model)
		if err != nil {
			return nil, err
		}
	}
	// Keep the hosted tool intact. Apply the same resolved-model, sampling and
	// persistent reasoning checks as an API key Responses request.
	body, err = s.prepareGPT63HTTP(ctx, c, a, body, model, gpt63Passthrough, nil)
	if err != nil {
		return nil, err
	}
	if !a.IsOpenAIPassthroughEnabled() && !isOfficialOpenAIModelsBaseURL(a.GetOpenAIBaseURL()) {
		body, err = filterVideoRelayEffort(body)
		if err != nil {
			return nil, err
		}
	}
	return s.ApplyOpenAIFastPolicyToBody(ctx, a, model, body)
}

func (s *OpenAIGatewayService) forwardOpenAIAPIKeyVideoRead(ctx context.Context, c *gin.Context, account *domain.Account, body []byte, startTime time.Time) (*domain.OpenAIForwardResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	lease := openaivideo.WorkingLeaseFromContext(ctx)
	defer func() {
		_ = lease.SetTransformBytes(0)
		_ = lease.SetInferResponseBytes(0)
		_ = lease.SetTurnPayloadBytes(0)
	}()
	if err := lease.SetTransformBytes(3*int64(len(body)) + 64<<10); err != nil {
		return nil, s.writeOpenAIVideoPostUploadFailure(c, err)
	}
	requested := strings.TrimSpace(gjson.GetBytes(body, "model").Str)
	clientModel := resolveOpenAIVideoClientModel(ctx, requested)
	upstream := domain.ResolveOpenAIAccountUpstreamModelForRequest(account, requested, false)
	if isCodexSparkModel(upstream) {
		msg := fmt.Sprintf("model %s does not support video_read", upstream)
		ops.MarkOpsClientBusinessLimited(c, domain.OpsClientBusinessLimitedReasonLocalPolicyDenied)
		return nil, s.writeOpenAIVideoLocalError(c, http.StatusBadRequest, "invalid_request_error", msg, openaivideo.NewTurnError(msg))
	}
	prepared, err := s.prepareVideoRelayBody(ctx, c, account, body, upstream)
	if err != nil {
		if blocked, ok := errors.AsType[*OpenAIFastBlockedError](err); ok {
			WriteOpenAIFastPolicyBlockedResponse(c, blocked)
			ops.MarkResponseCommitted(c)
			return nil, err
		}
		if c.Writer.Written() {
			return nil, err
		}
		return nil, s.writeOpenAIVideoLocalError(c, http.StatusBadRequest, "invalid_request_error", err.Error(), openaivideo.NewTurnError(err.Error()))
	}
	localID := openaivideo.FileID(ctx)
	if id, matched, refErr := openaivideo.Reference(prepared); !matched || refErr != nil || id != localID || len(openaivideo.File(ctx)) == 0 || upstream == "" || gatewayprotocol.OpenAIResponsesRequestPathSuffix(c) != "" {
		invalid := openaivideo.NewTurnError("invalid hosted video request")
		return nil, s.writeOpenAIVideoLocalError(c, http.StatusUnprocessableEntity, "invalid_request_error", invalid.Error(), invalid)
	}
	relay, err := s.newVideoRelay(ctx, account)
	if err != nil {
		return nil, s.writeOpenAIVideoLocalError(c, http.StatusBadGateway, "upstream_error", "Invalid video upstream configuration", err)
	}
	if err := lease.SetTransformBytes(2*int64(len(prepared)) + maxOpenAIAPIKeyFilesResponseBytes*3); err != nil {
		return nil, s.writeOpenAIVideoPostUploadFailure(c, err)
	}
	id, err := s.uploadVideoRelayFile(ctx, c, relay, upstream)
	if err != nil {
		return nil, err
	}
	defer s.deleteVideoRelayFile(ctx, relay, id)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rewritten, err := openaivideo.RewriteReferenceFileID(prepared, localID, id)
	if err != nil {
		return nil, s.writeOpenAIVideoPostUploadFailure(c, err)
	}
	syncOpenAIResponsesInstructionsEcho(c, rewritten)
	billing := requested
	var req *http.Request
	if account.IsOpenAIPassthroughEnabled() {
		req, err = s.buildUpstreamRequestOpenAIPassthrough(ctx, c, account, rewritten, relay.token)
	} else {
		billing = account.GetMappedModel(requested)
		cli := s.cfg.Gateway.ForceCodexCLI || openai.IsCodexOfficialClientByHeaders(c.GetHeader("User-Agent"), c.GetHeader("originator"))
		req, err = s.buildUpstreamRequest(ctx, c, account, rewritten, relay.token, false, gjson.GetBytes(rewritten, "prompt_cache_key").Str, cli)
	}
	if err != nil {
		return nil, s.writeOpenAIVideoPostUploadFailure(c, err)
	}
	if req.URL == nil || req.URL.String() != relay.responsesURL {
		return nil, s.writeOpenAIVideoPostUploadFailure(c, openaivideo.ErrUnsupported)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Del(gatewayprotocol.ResponsesLiteHeader)
	req.Header.Del("X-Codex-Turn-State")
	result := &domain.OpenAIForwardResult{
		Model: requested, BillingModel: billing, UpstreamModel: upstream,
		ServiceTier:     extractOpenAIServiceTierFromBody(rewritten),
		ReasoningEffort: extractOpenAIReasoningEffortFromBody(rewritten, upstream, billing, requested),
	}
	StampOpenAIResponsesUpstreamEndpoint(c, result)
	if err := lease.SetTransformBytes(int64(len(rewritten))); err != nil {
		return nil, s.writeOpenAIVideoPostUploadFailure(c, err)
	}
	return s.sendVideoRelayRequest(ctx, c, relay, req, result, clientModel, startTime)
}

// The remote server runs all sampling turns. Its final aggregate represents
// one billable request here, including reported usage on a failed terminal.
func (s *OpenAIGatewayService) sendVideoRelayRequest(ctx context.Context, c *gin.Context, relay *videoRelay, req *http.Request, result *domain.OpenAIForwardResult, clientModel string, startTime time.Time) (*domain.OpenAIForwardResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	idle := resolveOpenAIVideoStreamIdleTimeout(s.cfg)
	drainCtx, drain := gatewayprotocol.WithNonStreamDisconnectDrain(req.Context(), resolveOpenAIVideoDrainTimeout(s.cfg))
	defer drain.Stop()
	attempt, cancel := context.WithCancelCause(gatewayprotocol.DetachNonStreamUpstreamContext(drainCtx))
	defer cancel(nil)
	var timer *time.Timer
	if idle > 0 {
		timer = time.AfterFunc(idle*openaivideo.MaxInferenceTurns, func() { cancel(openaivideo.ErrIdleTimeout) })
	}
	started := time.Now()
	resp, err := s.doOpenAIVideoDirectHTTP(req.WithContext(attempt), relay.proxyURL, relay.account, true)
	if timer != nil {
		timer.Stop()
	}
	ops.SetOpsLatencyMs(c, domain.OpsUpstreamLatencyMsKey, time.Since(started).Milliseconds())
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(context.Cause(attempt), openaivideo.ErrIdleTimeout) {
			err = openaivideo.ErrIdleTimeout
		}
		return nil, s.writeOpenAIVideoPostUploadFailure(c, err)
	}
	resp.Body = openaivideo.NewIdleTimeoutReader(resp.Body, idle, func() { cancel(openaivideo.ErrIdleTimeout) })
	defer func() { _ = resp.Body.Close() }()
	result.RequestID = resp.Header.Get("x-request-id")
	result.ResponseHeaders = resp.Header.Clone()
	lease := openaivideo.WorkingLeaseFromContext(ctx)
	finish := func(payload []byte, usage domain.OpenAIUsage, tier string) {
		if usage.ServiceTier == nil {
			usage.ServiceTier = gatewayprotocol.NormalizeOpenAIServiceTier(tier)
		}
		result.Usage = usage
		result.ResponseID = strings.TrimSpace(extractOpenAIResponseIDFromJSONBytes(payload))
		result.UpstreamResponseModel = gatewayprotocol.ObservedUpstreamResponseModel(c)
		result.UpstreamResponseModelConflict = gatewayprotocol.ObservedUpstreamResponseModelConflict(c)
		result.Duration = time.Since(startTime)
		result.ClientDisconnect = ctx.Err() != nil
		if openAIUsageHasBillableTokens(usage) {
			usage.ServiceTier = s.openAISettlementTier(relay.account, result)
			result.TurnUsages = []domain.OpenAITurnUsage{{OpenAIUsage: usage, RequestedTier: result.ServiceTier}}
		}
	}
	fail := func(cause error) (*domain.OpenAIForwardResult, error) {
		var partial *domain.OpenAIForwardResult
		if len(result.TurnUsages) > 0 {
			partial = result
		}
		if ctx.Err() != nil {
			result.ClientDisconnect = true
			return partial, ctx.Err()
		}
		if !c.Writer.Written() {
			cause = s.writeOpenAIVideoPostUploadFailure(c, cause)
		}
		return partial, cause
	}
	if resp.StatusCode >= http.StatusBadRequest {
		raw := s.readUpstreamErrorBody(resp)
		usage, tier, _ := s.extractPartialOpenAIVideoTurnUsage(c, raw, true)
		finish(nil, usage, tier)
		return fail(s.videoRelayHTTPError(ctx, c, relay, resp, raw, result.UpstreamModel, false, &usage))
	}
	raw, readErr := readOpenAIVideoTurnResponseBody(resp.Body, isEventStreamResponse(resp.Header), resolveOpenAIVideoTurnResponseReadLimit(s.cfg), lease)
	if readErr == nil {
		readErr = lease.SetInferResponseBytes(int64(cap(raw) + len(raw)))
	}
	if readErr != nil {
		usage, tier, _ := s.extractPartialOpenAIVideoTurnUsage(c, raw, true)
		finish(nil, usage, tier)
		return fail(readErr)
	}
	payload, usage, _, tier, parseErr := s.extractOpenAIVideoTurnResponseJSON(c, resp, relay.account, raw, result.UpstreamModel, nil, true)
	finish(payload, usage, tier)
	if parseErr != nil {
		return fail(parseErr)
	}
	incompleteWithUsage := strings.EqualFold(gjson.GetBytes(payload, "status").Str, "incomplete") &&
		!gjson.GetBytes(payload, "error").IsObject() && openAIUsageHasBillableTokens(usage)
	if !incompleteWithUsage && !openAIVideoTurnPayloadIsUsable(payload) {
		if _, policy := openAIUpstreamPolicyErrorDetails(payload); policy {
			return fail(s.videoRelayHTTPError(ctx, c, relay, resp, payload, result.UpstreamModel, false, &usage))
		}
		return fail(openaivideo.NewPostUploadStatusError(http.StatusBadGateway))
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	if err := lease.SetTurnPayloadBytes(int64(len(payload)) + int64(len(clientModel)) + 128); err != nil {
		return fail(err)
	}
	if from := gjson.GetBytes(payload, "model").Str; clientModel != "" && from != "" && from != clientModel {
		payload = s.replaceModelInResponseBody(payload, from, clientModel)
	}
	payload = restoreOpenAIResponsesInstructionsEchoInResponse(c, payload)
	payload = ensureOpenAIResponseObjectCreatedAt(payload)
	if err := lease.SetTurnPayloadBytes(int64(len(payload))); err != nil {
		return fail(err)
	}
	if !c.Writer.Written() {
		responseheaders.WriteFilteredHeaders(c.Writer.Header(), resp.Header, s.responseHeaderFilter)
		c.Writer.Header().Set("Content-Type", "application/json")
		c.Data(http.StatusOK, "application/json", payload)
	}
	return result, nil
}
