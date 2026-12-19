package content

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// OpenAISafetyRecordInput carries fields for recording a non-cyber OpenAI model
// upstream safety rejection in the risk control center (log-only evidence).
type OpenAISafetyRecordInput struct {
	RequestID         string
	UserID            int64
	UserEmail         string
	APIKeyID          int64
	APIKeyName        string
	GroupID           *int64
	GroupName         string
	Endpoint          string
	Provider          string
	Model             string
	Prompt            string
	Category          string
	UpstreamStatus    int
	UpstreamType      string
	UpstreamCode      string
	UpstreamMessage   string
	UpstreamBody      string
	UpstreamRequestID string
}

// RecordOpenAISafetyEvent writes a non-cyber OpenAI model upstream safety
// rejection to content_moderation_logs as risk_control_log_only evidence
// (parity with RecordImageSafetyEvent: no hash blacklist, no auto-ban count,
// no email, client response unchanged).
func (s *ContentModerationService) RecordOpenAISafetyEvent(ctx context.Context, in OpenAISafetyRecordInput) {
	if s == nil || s.repo == nil {
		return
	}
	runtimeSnapshot, err := s.loadRuntimeSnapshot(ctx)
	if err != nil {
		slog.Warn("content_moderation.openai_safety_runtime_snapshot_load_failed", "error", err)
		return
	}
	if !runtimeSnapshot.riskControlEnabled {
		return
	}
	if runtimeSnapshot.config == nil || !runtimeSnapshot.config.includesGroup(in.GroupID) || !runtimeSnapshot.config.includesModel(in.Model) {
		return
	}
	var userID *int64
	if in.UserID > 0 {
		userID = &in.UserID
	}
	var apiKeyID *int64
	if in.APIKeyID > 0 {
		apiKeyID = &in.APIKeyID
	}
	provider := strings.TrimSpace(in.Provider)
	if provider == "" {
		provider = domain.PlatformOpenAI
	}
	category := trimRunes(strings.TrimSpace(in.Category), domain.MaxModerationCategoryRunes)
	if category == "" {
		category = domain.ContentModerationActionOpenAISafety
	}
	log := &domain.ContentModerationLog{
		RequestID:       in.RequestID,
		UserID:          userID,
		UserEmail:       in.UserEmail,
		APIKeyID:        apiKeyID,
		APIKeyName:      in.APIKeyName,
		GroupID:         cloneInt64Ptr(in.GroupID),
		GroupName:       in.GroupName,
		Endpoint:        in.Endpoint,
		Provider:        provider,
		Model:           in.Model,
		Mode:            domain.ContentModerationModeRiskControlLogOnly,
		Action:          domain.ContentModerationActionOpenAISafety,
		Flagged:         true,
		HighestCategory: category,
		HighestScore:    1.0,
		InputExcerpt:    trimRunes(redactContentModerationSecrets(strings.TrimSpace(in.Prompt)), domain.MaxFlaggedModerationExcerptRunes),
		Error:           trimRunes(redactContentModerationSecrets(formatOpenAISafetyUpstreamDetail(in)), domain.MaxFlaggedModerationExcerptRunes),
		CreatedAt:       time.Now(),
	}
	s.enqueueRecord(ContentModerationCheckInput{UserID: in.UserID, Endpoint: in.Endpoint}, runtimeSnapshot.config, log, "", false, false)
}

func formatOpenAISafetyUpstreamDetail(in OpenAISafetyRecordInput) string {
	parts := make([]string, 0, 4)
	if in.UpstreamStatus > 0 {
		parts = append(parts, fmt.Sprintf("upstream_status=%d", in.UpstreamStatus))
	}
	if v := strings.TrimSpace(in.UpstreamType); v != "" {
		parts = append(parts, "type="+v)
	}
	if v := strings.TrimSpace(in.UpstreamCode); v != "" {
		parts = append(parts, "code="+v)
	}
	if v := strings.TrimSpace(in.UpstreamRequestID); v != "" {
		parts = append(parts, "upstream_request_id="+v)
	}
	detail := strings.Join(parts, " ")
	if msg := strings.TrimSpace(in.UpstreamMessage); msg != "" {
		if detail != "" {
			detail += "\n"
		}
		detail += msg
	}
	if body := strings.TrimSpace(in.UpstreamBody); body != "" && body != strings.TrimSpace(in.UpstreamMessage) {
		if detail != "" {
			detail += "\n"
		}
		detail += body
	}
	return detail
}
