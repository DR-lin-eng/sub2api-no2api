package gateway

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func (s *OpenAIGatewayService) ReportOpenAIAccountScheduleResult(accountID int64, model string, success bool, firstTokenMs *int) {
	if success {
		s.clearOpenAIAccountModelTransientState(accountID, normalizeOpenAIAccountModelTransientModel(model))
		if s != nil && s.rateLimitService != nil {
			gatewayOptionalRateLimitService(s.rateLimitService).ResetOpenAIFailureCounterAfterSuccess(context.Background(), accountID)
		}
	}
	scheduler := s.getOpenAIAccountScheduler(context.Background())
	if scheduler == nil {
		return
	}
	scheduler.ReportResult(accountID, success, firstTokenMs)
}

// ReportOpenAIAccountStreamScheduleResult adds stream degradation recovery to
// the normal scheduler metrics hook. A successful stream clears degradation;
// other results release any claimed recovery probe for the next backoff cycle.
func (s *OpenAIGatewayService) ReportOpenAIAccountStreamScheduleResult(accountID int64, model string, success bool, firstTokenMs *int, stream bool) {
	s.ReportOpenAIAccountScheduleResult(accountID, model, success, firstTokenMs)
	if !stream {
		return
	}
	if success {
		s.clearOpenAIStreamDegradation(accountID)
		return
	}
	s.releaseOpenAIStreamRecoveryProbe(accountID)
}

func (s *OpenAIGatewayService) RecordOpenAIAccountSwitch() {
	scheduler := s.getOpenAIAccountScheduler(context.Background())
	if scheduler == nil {
		return
	}
	scheduler.ReportSwitch()
}

func (s *OpenAIGatewayService) SnapshotOpenAIAccountSchedulerMetrics() domain.OpenAIAccountSchedulerMetricsSnapshot {
	scheduler := s.getOpenAIAccountScheduler(context.Background())
	if scheduler == nil {
		return domain.OpenAIAccountSchedulerMetricsSnapshot{}
	}
	return scheduler.SnapshotMetrics()
}
