package gateway

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
)

type selectionFailureStats struct {
	Total            int
	Eligible         int
	Excluded         int
	Unschedulable    int
	PlatformFiltered int
	ModelUnsupported int
	ModelRateLimited int
	// ModelRateLimitedReasons breaks ModelRateLimited down by the persisted
	// model-level cooldown reason; unknown reasons are bucketed as "other".
	ModelRateLimitedReasons map[string]int
	SamplePlatformIDs       []int64
	SampleMappingIDs        []int64
	SampleRateLimitIDs      []string
}

type selectionFailureDiagnosis struct {
	Category string
	Detail   string
	// Reason is the diagnostics-only cooldown reason for model_rate_limited.
	Reason string
}

func (s *GatewayService) logDetailedSelectionFailure(
	ctx context.Context,
	groupID *int64,
	sessionHash string,
	requestedModel string,
	platform string,
	accounts []domain.Account,
	excludedIDs map[int64]struct{},
	allowMixedScheduling bool,
) selectionFailureStats {
	stats := s.collectSelectionFailureStats(ctx, accounts, requestedModel, platform, excludedIDs, allowMixedScheduling)
	reasonCounts := formatSelectionFailureReasonCounts(stats.ModelRateLimitedReasons)
	if reasonCounts == "" {
		reasonCounts = "-"
	}
	logger.LegacyPrintf(
		"service.gateway",
		"[SelectAccountDetailed] request_id=%s group_id=%v model=%s platform=%s session=%s total=%d eligible=%d excluded=%d unschedulable=%d platform_filtered=%d model_unsupported=%d model_rate_limited=%d model_rate_limited_reasons=%s sample_platform_filtered=%v sample_model_unsupported=%v sample_model_rate_limited=%v",
		selectionFailureRequestID(ctx),
		gatewayprotocol.DerefGroupID(groupID),
		requestedModel,
		platform,
		gatewayprotocol.ShortSessionHash(sessionHash),
		stats.Total,
		stats.Eligible,
		stats.Excluded,
		stats.Unschedulable,
		stats.PlatformFiltered,
		stats.ModelUnsupported,
		stats.ModelRateLimited,
		reasonCounts,
		stats.SamplePlatformIDs,
		stats.SampleMappingIDs,
		stats.SampleRateLimitIDs,
	)
	return stats
}

// selectionFailureRequestID lets the selection-failure log line be joined with
// the final error and upstream events of the same request.
func selectionFailureRequestID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	requestID, _ := ctx.Value(ctxkey.RequestID).(string)
	return strings.TrimSpace(requestID)
}

func (s *GatewayService) collectSelectionFailureStats(
	ctx context.Context,
	accounts []domain.Account,
	requestedModel string,
	platform string,
	excludedIDs map[int64]struct{},
	allowMixedScheduling bool,
) selectionFailureStats {
	stats := selectionFailureStats{
		Total: len(accounts),
	}

	for i := range accounts {
		acc := &accounts[i]
		diagnosis := s.diagnoseSelectionFailure(ctx, acc, requestedModel, platform, excludedIDs, allowMixedScheduling)
		switch diagnosis.Category {
		case "excluded":
			stats.Excluded++
		case "unschedulable":
			stats.Unschedulable++
		case "platform_filtered":
			stats.PlatformFiltered++
			stats.SamplePlatformIDs = appendSelectionFailureSampleID(stats.SamplePlatformIDs, acc.ID)
		case "model_unsupported":
			stats.ModelUnsupported++
			stats.SampleMappingIDs = appendSelectionFailureSampleID(stats.SampleMappingIDs, acc.ID)
		case "model_rate_limited":
			stats.ModelRateLimited++
			reason := strings.TrimSpace(diagnosis.Reason)
			if reason == "" {
				reason = domain.ModelRateLimitDiagnosticOtherReason
			}
			if stats.ModelRateLimitedReasons == nil {
				stats.ModelRateLimitedReasons = make(map[string]int, 4)
			}
			stats.ModelRateLimitedReasons[reason]++
			remaining := acc.GetRateLimitRemainingTimeWithContext(ctx, requestedModel).Truncate(time.Second)
			stats.SampleRateLimitIDs = appendSelectionFailureRateSample(stats.SampleRateLimitIDs, acc.ID, remaining)
		default:
			stats.Eligible++
		}
	}

	return stats
}

func (s *GatewayService) diagnoseSelectionFailure(
	ctx context.Context,
	acc *domain.Account,
	requestedModel string,
	platform string,
	excludedIDs map[int64]struct{},
	allowMixedScheduling bool,
) selectionFailureDiagnosis {
	if acc == nil {
		return selectionFailureDiagnosis{Category: "unschedulable", Detail: "account_nil"}
	}
	if _, excluded := excludedIDs[acc.ID]; excluded {
		return selectionFailureDiagnosis{Category: "excluded"}
	}
	if !s.isAccountSchedulableForSelection(ctx, acc) {
		return selectionFailureDiagnosis{Category: "unschedulable", Detail: "generic_unschedulable"}
	}
	if isPlatformFilteredForSelection(acc, platform, allowMixedScheduling) {
		return selectionFailureDiagnosis{
			Category: "platform_filtered",
			Detail:   fmt.Sprintf("account_platform=%s requested_platform=%s", acc.Platform, strings.TrimSpace(platform)),
		}
	}
	if requestedModel != "" && !s.isModelSupportedByAccountWithContext(ctx, acc, requestedModel) {
		return selectionFailureDiagnosis{
			Category: "model_unsupported",
			Detail:   fmt.Sprintf("model=%s", requestedModel),
		}
	}
	if !s.isAccountSchedulableForModelSelection(ctx, acc, requestedModel) {
		remaining := acc.GetRateLimitRemainingTimeWithContext(ctx, requestedModel).Truncate(time.Second)
		reason := domain.ModelRateLimitDiagnosticOtherReason
		if diagnostic, ok := acc.ActiveModelRateLimitDiagnostic(ctx, requestedModel); ok {
			remaining = diagnostic.Remaining.Truncate(time.Second)
			reason = diagnostic.Reason
		}
		return selectionFailureDiagnosis{
			Category: "model_rate_limited",
			Detail:   fmt.Sprintf("remaining=%s reason=%s", remaining, reason),
			Reason:   reason,
		}
	}
	return selectionFailureDiagnosis{Category: "eligible"}
}

func isPlatformFilteredForSelection(acc *domain.Account, platform string, allowMixedScheduling bool) bool {
	if acc == nil {
		return true
	}
	if allowMixedScheduling {
		if acc.Platform == domain.PlatformAntigravity {
			return !acc.IsMixedSchedulingEnabled()
		}
		return acc.Platform != platform
	}
	if strings.TrimSpace(platform) == "" {
		return false
	}
	return acc.Platform != platform
}

func appendSelectionFailureSampleID(samples []int64, id int64) []int64 {
	const limit = 5
	if len(samples) >= limit {
		return samples
	}
	return append(samples, id)
}

func appendSelectionFailureRateSample(samples []string, accountID int64, remaining time.Duration) []string {
	const limit = 5
	if len(samples) >= limit {
		return samples
	}
	return append(samples, fmt.Sprintf("%d(%s)", accountID, remaining))
}

func summarizeSelectionFailureStats(stats selectionFailureStats) string {
	summary := fmt.Sprintf(
		"total=%d eligible=%d excluded=%d unschedulable=%d platform_filtered=%d model_unsupported=%d model_rate_limited=%d",
		stats.Total,
		stats.Eligible,
		stats.Excluded,
		stats.Unschedulable,
		stats.PlatformFiltered,
		stats.ModelUnsupported,
		stats.ModelRateLimited,
	)
	// Handlers parse model_rate_limited=<n>; the breakdown is appended under a
	// distinct key so that prefix stays verbatim.
	if reasons := formatSelectionFailureReasonCounts(stats.ModelRateLimitedReasons); reasons != "" {
		summary += " model_rate_limited_reasons=" + reasons
	}
	return summary
}

// formatSelectionFailureReasonCounts renders reason counts sorted by reason.
func formatSelectionFailureReasonCounts(counts map[string]int) string {
	if len(counts) == 0 {
		return ""
	}
	reasons := make([]string, 0, len(counts))
	for reason := range counts {
		reasons = append(reasons, reason)
	}
	sort.Strings(reasons)
	var b strings.Builder
	for i, reason := range reasons {
		if i > 0 {
			_ = b.WriteByte(',')
		}
		_, _ = b.WriteString(reason)
		_ = b.WriteByte(':')
		_, _ = b.WriteString(strconv.Itoa(counts[reason]))
	}
	return b.String()
}
