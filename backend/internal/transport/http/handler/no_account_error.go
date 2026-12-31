package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/errorpolicy"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// noAccountErrorClassification describes the HTTP response to emit when
// account selection failed with ErrNoAvailableAccounts. Handlers obtain it
// via classifyNoAccountError and choose between:
//
//   - 404 model_not_found — the group has accounts, but none of them are
//     configured to serve the requested model (config / typo / unsupported
//     model). Returning 503 here misleads operators and trips reverse-proxy
//     health checks; 404 lets the client surface the real problem.
//
//   - 503 api_error — accounts that could serve the model exist but are
//     temporarily exhausted (rate limit, quota auto-pause, runtime block) OR
//     the group has no accounts at all. Both stay on 503 because retrying
//     after a backoff can plausibly succeed (or, in the empty-pool case, the
//     operator may be in the middle of adding accounts).
type noAccountErrorClassification struct {
	Status        int
	ErrType       string
	Message       string
	ModelNotFound bool // true when this is a 404 model_not_found classification
	retryAt       time.Time
}

// classifyNoAccountError decides between 404 model_not_found and 503
// api_error for "no available accounts" failures.
//
// The classifier intentionally does not consume the original error: the
// selection layer never tells us *why* the pool came up empty (rate-limited
// vs. unsupported model are both wrapped as ErrNoAvailableAccounts). Instead
// we re-check pool composition through DiagnoseModelAvailabilityForPlatform.
// Its dedicated database query considers only persistent eligibility
// (active status + schedulable setting) and model_mapping, bypassing scheduler
// snapshots and transient filters. That guarantees a 404 is only returned
// when persistent account/group/model configuration must change before the
// request can succeed.
//
// routingModel is the model name that account selection actually compared
// against (i.e. after group-level dispatch mapping). displayModel is the
// raw model the caller asked for; it is used only in the user-facing error
// message so that internal mapping details don't leak. Most callers pass
// the same value for both.
//
// platform is the platform the request was routed to (use
// domain.PlatformOpenAI / PlatformAnthropic / PlatformGemini). It is
// required because Anthropic/Gemini routes additionally surface
// mixed-scheduled Antigravity accounts; passing the wrong platform would
// flip a legitimate 503 to a misleading 404 (or vice versa).
func classifyNoAccountError(
	ctx context.Context,
	diag gatewaycore.ModelAvailabilityDiagnoser,
	apiKey *domain.APIKey,
	routingModel string,
	displayModel string,
	platform string,
) noAccountErrorClassification {
	fallback := noAccountErrorClassification{
		Status:  http.StatusServiceUnavailable,
		ErrType: "api_error",
		Message: "Service temporarily unavailable",
	}

	routingModel = strings.TrimSpace(routingModel)
	displayModel = strings.TrimSpace(displayModel)
	if displayModel == "" {
		displayModel = routingModel
	}
	if diag == nil || apiKey == nil || apiKey.GroupID == nil || routingModel == "" {
		return fallback
	}

	result := diag.DiagnoseModelAvailabilityForPlatform(ctx, apiKey.GroupID, routingModel, platform)
	if result.HasAccountsInPool && !result.HasModelSupport {
		message := fmt.Sprintf("Model %q is not supported by any configured account in this group", displayModel)
		if result.HasRetiredSubscriptionModel {
			message += "; GPT-5.5 is retired on ChatGPT-backed Codex accounts. Choose an available replacement or configure an API-key upstream that supports this model."
		}
		return noAccountErrorClassification{
			Status:        http.StatusNotFound,
			ErrType:       "model_not_found",
			Message:       message,
			ModelNotFound: true,
		}
	}
	if result.HasModelSupport && result.AllModelSupportingAccountsRateLimited && result.RateLimitResetAt != nil {
		return noAccountErrorClassification{
			Status:  http.StatusTooManyRequests,
			ErrType: "rate_limit_error",
			Message: fmt.Sprintf("All configured accounts that support %q are rate-limited until %s", displayModel, result.RateLimitResetAt.Format(time.RFC3339)),
			retryAt: *result.RateLimitResetAt,
		}
	}
	if result.HasModelSupport && result.RecoveryRetryAt != nil {
		fallback.retryAt = *result.RecoveryRetryAt
	}
	return fallback
}

// classifyNoAccountErrorFromGin is a thin wrapper that forwards the gin
// context's underlying request context. Most call sites already have a
// *gin.Context handy, so this keeps the call sites uncluttered.
func classifyNoAccountErrorFromGin(
	c *gin.Context,
	diag gatewaycore.ModelAvailabilityDiagnoser,
	apiKey *domain.APIKey,
	routingModel string,
	displayModel string,
	platform string,
) noAccountErrorClassification {
	ctx := context.Background()
	if c != nil && c.Request != nil {
		ctx = c.Request.Context()
	}
	return classifySelectionError(c, ctx, diag, apiKey, routingModel, displayModel, platform, nil)
}

func classifyChannelRestriction(c *gin.Context, displayModel string) noAccountErrorClassification {
	message := "Requested model is not enabled in this channel (channel pricing restriction)"
	if displayModel = strings.TrimSpace(displayModel); displayModel != "" {
		message = fmt.Sprintf("Model %q is not enabled in this channel (channel pricing restriction)", displayModel)
	}
	ops.MarkOpsClientBusinessLimited(c, ops.OpsClientBusinessLimitedReasonLocalModelConfiguration)
	clearLocalModelConfigurationUpstreamContext(c)
	if c != nil && c.Writer != nil && !c.Writer.Written() {
		c.Writer.Header().Del("Retry-After")
	}
	return noAccountErrorClassification{Status: http.StatusNotFound, ErrType: "model_not_found", Message: message, ModelNotFound: true}
}

func classifySelectionError(c *gin.Context, ctx context.Context, diag gatewaycore.ModelAvailabilityDiagnoser, apiKey *domain.APIKey, routingModel, displayModel, platform string, selectionErr error) noAccountErrorClassification {
	if errors.Is(selectionErr, domain.ErrChannelModelRestricted) {
		if strings.TrimSpace(displayModel) == "" {
			displayModel = routingModel
		}
		return classifyChannelRestriction(c, displayModel)
	}
	classification := classifyNoAccountError(ctx, diag, apiKey, routingModel, displayModel, platform)
	if c != nil && !c.Writer.Written() {
		if wait := time.Until(classification.retryAt); wait > 0 {
			const maxHint = 5 * time.Minute
			seconds := (min(wait, maxHint) + time.Second - 1) / time.Second
			c.Header("Retry-After", strconv.FormatInt(int64(seconds), 10))
		}
	}
	if classification.ModelNotFound {
		ops.MarkOpsClientBusinessLimited(c, ops.OpsClientBusinessLimitedReasonLocalModelConfiguration)
		clearLocalModelConfigurationUpstreamContext(c)
	}
	return classification
}

// A local model_not_found decision must not inherit an account/endpoint/error
// marker left by an earlier scheduling attempt in the same request context.
func clearLocalModelConfigurationUpstreamContext(c *gin.Context) {
	if c == nil {
		return
	}
	if c.Keys == nil {
		return
	}
	for _, key := range []string{
		opsAccountIDKey,
		opsUpstreamModelKey,
		ctxKeyActualUpstreamEndpoint,
		ops.OpsUpstreamStatusCodeKey,
		ops.OpsUpstreamErrorMessageKey,
		ops.OpsUpstreamErrorDetailKey,
		ops.OpsUpstreamErrorsKey,
	} {
		delete(c.Keys, key)
	}
}

func classifyOpenAICompatibleNoAccountErrorFromGin(
	c *gin.Context,
	diag gatewaycore.ModelAvailabilityDiagnoser,
	apiKey *domain.APIKey,
	routingModel string,
	displayModel string,
) noAccountErrorClassification {
	ctx := context.Background()
	if c != nil && c.Request != nil {
		ctx = c.Request.Context()
	}
	return classifyNoAccountErrorFromGin(
		c,
		diag,
		apiKey,
		routingModel,
		displayModel,
		openAICompatibleRequestPlatform(ctx, apiKey),
	)
}

func openAICompatibleSelectionErrorForLog(err error, platform string) error {
	if err == nil || platform != domain.PlatformGrok {
		return err
	}
	message := strings.ReplaceAll(err.Error(), "OpenAI accounts", "Grok accounts")
	if message == err.Error() {
		return err
	}
	return fmt.Errorf("%s", message)
}

func customizeCompositeNoAccountResponse(c *gin.Context, key *domain.APIKey, selectionErr error, cls noAccountErrorClassification) noAccountErrorClassification {
	if c == nil || c.Request == nil || key == nil || key.Group == nil || key.Group.Platform != domain.PlatformComposite ||
		cls.Status != http.StatusServiceUnavailable || (selectionErr != nil && !errors.Is(selectionErr, domain.ErrNoAvailableAccounts)) {
		return cls
	}
	ctx := c.Request.Context()
	var platforms []string
	if target, ok := routing.ResolvedTargetPlatformFromContext(ctx); ok {
		platforms = []string{target}
	} else {
		platforms = routing.CompositeCandidatePlatformsFromContext(ctx)
	}
	cls.Status, cls.Message = errorpolicy.ApplyCompositeAccountSelectionErrorRule(c, platforms, cls.Status, cls.Message)
	if !cls.retryAt.IsZero() && c.Writer != nil && !c.Writer.Written() && cls.Status != http.StatusServiceUnavailable && cls.Status != http.StatusTooManyRequests && cls.Status != 529 {
		c.Writer.Header().Del("Retry-After")
	}
	return cls
}
