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
// upstream safety rejection in the risk control center.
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
	UpstreamModel     string
	IsImageGeneration bool
	LogOnly           bool
	Prompt            string
	Category          string
	UpstreamStatus    int
	UpstreamType      string
	UpstreamCode      string
	UpstreamMessage   string
	UpstreamBody      string
	UpstreamRequestID string
}

// RecordOpenAISafetyEvent applies the configured policy only to scoped text
// refusals. The handler hands off a bounded snapshot once per request/turn.
func (s *ContentModerationService) RecordOpenAISafetyEvent(ctx context.Context, in OpenAISafetyRecordInput) {
	s.recordOpenAISafety(ctx, in, false)
}

// SubmitOpenAISafetyEvent keeps notification I/O off the settlement workers.
// Queue only detached, redacted evidence. Never enqueue a Gin context or body.
func (s *ContentModerationService) SubmitOpenAISafetyEvent(ctx context.Context, in OpenAISafetyRecordInput) {
	s.recordOpenAISafety(ctx, in, true)
}

func (s *ContentModerationService) recordOpenAISafety(ctx context.Context, in OpenAISafetyRecordInput, async bool) {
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
	if isImageSafetyOpenAIRecord(in) {
		imageInput := ContentModerationCheckInput{
			RequestID: in.RequestID, UserID: in.UserID, UserEmail: in.UserEmail,
			APIKeyID: in.APIKeyID, APIKeyName: in.APIKeyName, GroupID: cloneInt64Ptr(in.GroupID),
			GroupName: in.GroupName, Endpoint: in.Endpoint, Provider: in.Provider, Model: in.Model,
			Prompt: in.Prompt,
		}
		s.recordImageSafetyEvidence(imageInput, runtimeSnapshot.config, domain.ContentModerationActionImageSafety,
			formatOpenAISafetyUpstreamDetail(in))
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
	invalidPrompt := strings.EqualFold(category, domain.ContentModerationInvalidPromptCategory) ||
		strings.EqualFold(strings.TrimSpace(in.UpstreamCode), "invalid_prompt") ||
		strings.EqualFold(strings.TrimSpace(in.UpstreamType), "invalid_prompt")
	if invalidPrompt {
		category = domain.ContentModerationInvalidPromptCategory
	} else if category == "" {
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
		Mode:            "post_upstream",
		Action:          domain.ContentModerationActionOpenAISafety,
		Flagged:         true,
		HighestCategory: category,
		HighestScore:    1.0,
		InputExcerpt:    trimRunes(redactContentModerationSecrets(strings.TrimSpace(in.Prompt)), domain.MaxFlaggedModerationExcerptRunes),
		Error:           trimRunes(redactContentModerationSecrets(formatOpenAISafetyUpstreamDetail(in)), domain.MaxFlaggedModerationExcerptRunes),
		CreatedAt:       time.Now(),
	}
	if invalidPrompt {
		log.Mode = domain.ContentModerationModeRiskControlLogOnly
	} else if _, trusted := runtimeSnapshot.allowlistedUsers[in.UserID]; in.LogOnly || trusted {
		log.Mode = domain.ContentModerationModeCyberLogOnly
	}
	if !async {
		s.persistUpstreamRejection(ctx, runtimeSnapshot.config, log)
		return
	}
	// Runtime snapshots are immutable. A later config refresh must not
	// retroactively turn a log-only event into a penalty.
	if s.pushAsyncTask(&contentModerationTask{log: log, config: runtimeSnapshot.config, enqueuedAt: time.Now()}, runtimeSnapshot.config.QueueSize) {
		s.asyncEnqueued.Add(1)
		return
	}
	// Apply backpressure instead of silently losing a count at capacity.
	fallback, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	s.persistUpstreamRejection(fallback, runtimeSnapshot.config, log)
}

func isImageSafetyOpenAIRecord(in OpenAISafetyRecordInput) bool {
	if strings.EqualFold(strings.TrimSpace(in.Category), domain.ContentModerationActionImageSafety) ||
		strings.EqualFold(strings.TrimSpace(in.UpstreamType), domain.ContentModerationActionImageSafety) ||
		strings.EqualFold(strings.TrimSpace(in.UpstreamType), "image_generation_user_error") ||
		strings.EqualFold(strings.TrimSpace(in.UpstreamCode), "image_generation_user_error") {
		return true
	}
	path, _, _ := strings.Cut(in.Endpoint, "?")
	endpoint := strings.TrimRight(strings.TrimSpace(path), "/")
	if endpoint == "/v1/images/generations" || endpoint == "/v1/images/edits" || endpoint == "/images/generations" || endpoint == "/images/edits" {
		return true
	}
	if domain.IsImageGenerationSafetyModel(in.Model) || domain.IsImageGenerationSafetyModel(in.UpstreamModel) {
		return true
	}
	return in.IsImageGeneration &&
		(in.UpstreamStatus == 400 || !strings.EqualFold(strings.TrimSpace(in.UpstreamCode), "refusal"))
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
