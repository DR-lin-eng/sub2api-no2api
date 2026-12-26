package gateway

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
	"github.com/gin-gonic/gin"
)

// Inspect the original spellings before a compatibility bridge can coerce them.
func validateGPT63Effort(body []byte, model string) error {
	root := jsonview.ParseRaw(body)
	invalid := func(effort string) error {
		return fmt.Errorf("gpt-6.3-astra does not support reasoning effort %q; use low, medium, high, xhigh or max", effort)
	}
	for _, path := range []string{"reasoning.effort", "reasoning_effort", "output_config.effort"} {
		switch value := strings.ToLower(strings.TrimSpace(root.Get(path).Str)); value {
		case "none", "minimal":
			return invalid(value)
		}
	}
	if root.Get("thinking.type").Str == "disabled" {
		return invalid("none")
	}
	for _, candidate := range []string{root.Get("model").Str, model} {
		canonical := domain.CanonicalizeOpenAIModelAliasSpelling(candidate)
		if strings.HasSuffix(canonical, "-none") {
			return invalid("none")
		}
		if strings.HasSuffix(canonical, "-minimal") {
			return invalid("minimal")
		}
	}
	if _, effort := activeEffortUpdate(body, true); strings.EqualFold(effort, "none") || strings.EqualFold(effort, "minimal") {
		return invalid(effort)
	}
	return nil
}

func (s *OpenAIGatewayService) prepareGPT63(body []byte, model, ceiling, overLimit string, sampling bool) ([]byte, error) {
	if s != nil && s.cfg != nil && s.cfg.Gateway.OpenAIGPT63StrictReasoning {
		if err := validateGPT63Effort(body, model); err != nil {
			return body, err
		}
	}
	if ceiling != "" {
		capped, _, err := applyResolvedEffortPolicy(body, model, ceiling, nil, overLimit, true, nil)
		if err != nil {
			return body, err
		}
		body = capped
	}
	if !sampling {
		return body, nil
	}
	view := openAIRequestView{body: body}
	patchGPT62ResponsesParameters(body, model, view.MarkPatchSet, view.MarkPatchDelete)
	if !view.HasPatches() {
		return body, nil
	}
	return view.ApplyPatches()
}

func resolvedGPT63Ceiling(ctx context.Context, c *gin.Context) (string, string) {
	if ctx != nil {
		if policy, ok := ctx.Value(openAIReasoningEffortPolicyContextKey{}).(openAIReasoningEffortPolicy); ok {
			return policy.maxEffort, policy.overLimit
		}
		if group, _ := ctx.Value(ctxkey.Group).(*domain.Group); domain.IsGroupContextValid(group) {
			return group.MaxReasoningEffort, group.MaxReasoningEffortOverLimit
		}
	}
	if c != nil {
		if group := gatewayprotocol.ApiKeyGroup(gatewayprotocol.GetAPIKeyFromContext(c)); group != nil {
			return group.MaxReasoningEffort, group.MaxReasoningEffortOverLimit
		}
	}
	return "", ""
}

type effortErrorWriter func(*gin.Context, int, string, string)

type gpt63HTTPMode uint8

const (
	gpt63Compat gpt63HTTPMode = iota
	gpt63Responses
	gpt63Passthrough
	gpt63ChatOnly
)

// The resolved-model check must run before building a typed request. Do not
// reapply group mappings that were already evaluated against the public name.
func (s *OpenAIGatewayService) prepareGPT63HTTP(ctx context.Context, c *gin.Context, account *domain.Account, body []byte, model string, mode gpt63HTTPMode, writeError effortErrorWriter) ([]byte, error) {
	if account == nil || !account.IsOpenAI() || !openai.IsGPT63AstraModelSpelling(model) {
		return body, nil
	}
	ceiling, overLimit := resolvedGPT63Ceiling(ctx, c)
	out, err := s.prepareGPT63(body, model, ceiling, overLimit, mode == gpt63Passthrough)
	if err == nil && account.IsOpenAIApiKey() && !gatewayprotocol.InternalIsOpenAIResponsesCompactPath(c) {
		switch mode {
		case gpt63Responses, gpt63Passthrough:
			out, err = normalizeGPT63PersistentResponses(out, false)
		case gpt63ChatOnly:
			if usesGPT63PersistentReasoning(out, model) {
				err = fmt.Errorf("GPT-6.3 persistent reasoning requires Responses, this account only supports Chat Completions")
			}
		}
	}
	if err == nil || c == nil || c.Writer == nil {
		return out, err
	}
	code, kind := http.StatusBadRequest, "invalid_request_error"
	if IsReasoningEffortPolicyDenied(err) {
		code, kind = http.StatusForbidden, "permission_error"
		ops.MarkOpsClientBusinessLimited(c, domain.OpsClientBusinessLimitedReasonLocalPolicyDenied)
	}
	ops.MarkResponseCommitted(c)
	if writeError == nil {
		if StopOpenAICompactSSEKeepaliveCommitted(c) || (c.Writer.Written() && strings.HasPrefix(c.Writer.Header().Get("Content-Type"), "text/event-stream")) {
			writeOpenAICompactSSEFailureMessage(c, code, kind, err.Error())
			return body, err
		}
		writeError = writeOpenAIResponsesFallbackError
	}
	writeError(c, code, kind, err.Error())
	return body, err
}

func (s *OpenAIGatewayService) prepareGPT63WS(account *domain.Account, payload []byte, model string, hooks *openaiws.OpenAIWSIngressHooks) ([]byte, error) {
	if !openai.IsGPT63AstraModelSpelling(model) {
		return payload, nil
	}
	var ceiling, overLimit string
	if hooks != nil {
		ceiling, overLimit = hooks.MaxReasoningEffort, hooks.MaxReasoningEffortOverLimit
	}
	out, err := s.prepareGPT63(payload, model, ceiling, overLimit, true)
	if err != nil || account == nil || !account.IsOpenAIApiKey() {
		return out, err
	}
	return normalizeGPT63PersistentResponses(out, true)
}
