package content

import (
	"context"
	"net/http"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func imageSafetyRefusalCode(err *domain.OpenAIImagesUpstreamError) string {
	if err == nil || err.SynthesizedFromModelText ||
		(err.StatusCode != http.StatusBadRequest && err.StatusCode != http.StatusForbidden && err.StatusCode != http.StatusUnprocessableEntity) {
		return ""
	}
	switch code := strings.ToLower(strings.TrimSpace(err.Code)); code {
	case "content_policy_violation", "content_filter", "content_filter_error", "moderation_blocked",
		"safety_violation", "safety_policy_violation", "responsibleaipolicyviolation":
		return code
	default:
		return imageSafetyRefusalMessageCode(err)
	}
}

// imageSafetyMessageRefusalCode is recorded when a compatible upstream refuses
// with a bare 400 whose only signal is the error text.
const imageSafetyMessageRefusalCode = "safety_message"

var imageSafetyParameterErrorMarkers = []string{
	"unrecognized request argument",
	"unknown parameter",
	"unsupported parameter",
	"unexpected parameter",
	"invalid parameter",
	"invalid value",
	"unrecognized parameter",
}

// The list deliberately omits a bare "moderation": the images API has a
// moderation parameter, so compatible upstreams reject it by name.
var imageSafetyRefusalMarkers = []string{
	"safety system", "safety policy", "safety violation",
	"content policy", "content_policy", "content filter", "content_filter",
	"content management policy", "moderation_blocked",
	"安全系统", "安全策略", "安全政策", "内容政策", "内容审核", "违规内容", "不适合生成",
}

// imageSafetyRefusalMessageCode is the conservative text fallback: only a 400
// without error.param (a param marks parameter validation) and without
// parameter-error wording counts. A missed record is preferred over a false one.
func imageSafetyRefusalMessageCode(err *domain.OpenAIImagesUpstreamError) string {
	if err.StatusCode != http.StatusBadRequest || strings.TrimSpace(err.Param) != "" {
		return ""
	}
	lower := strings.ToLower(err.Message)
	for _, marker := range imageSafetyParameterErrorMarkers {
		if strings.Contains(lower, marker) {
			return ""
		}
	}
	for _, marker := range imageSafetyRefusalMarkers {
		if strings.Contains(lower, marker) {
			return imageSafetyMessageRefusalCode
		}
	}
	return ""
}

// RecordImageSafetyEvent records structured upstream refusals on the existing
// bounded audit queue. Keep the redacted prompt and rejection separate from raw image data.
func (s *ContentModerationService) RecordImageSafetyEvent(ctx context.Context, input ContentModerationCheckInput, upstreamErr *domain.OpenAIImagesUpstreamError) {
	if s == nil || s.repo == nil {
		return
	}
	code := imageSafetyRefusalCode(upstreamErr)
	if code == "" {
		return
	}
	snapshot, err := s.loadRuntimeSnapshot(ctx)
	if err != nil || snapshot == nil || !snapshot.riskControlEnabled {
		return
	}
	cfg := snapshot.config
	if cfg == nil || !cfg.includesGroup(input.GroupID) || !cfg.includesModel(input.Model) {
		return
	}
	detail := formatOpenAISafetyUpstreamDetail(OpenAISafetyRecordInput{
		UpstreamStatus: upstreamErr.StatusCode, UpstreamType: upstreamErr.ErrorType, UpstreamCode: upstreamErr.Code,
		UpstreamMessage: upstreamErr.Message, UpstreamRequestID: upstreamErr.UpstreamRequestID,
	})
	input.Body = nil
	s.recordImageSafetyEvidence(input, cfg, code, detail)
}

func (s *ContentModerationService) recordImageSafetyEvidence(input ContentModerationCheckInput, cfg *ContentModerationConfig, category, detail string) {
	log := s.BuildLog(input, cfg, domain.ContentModerationActionImageSafety, true,
		category, 1, nil, input.Prompt, nil, nil, "")
	// This explicit mode remains safe during rolling upgrades even if an older
	// node does not yet exclude image_safety by action in its violation query.
	log.Mode = domain.ContentModerationModeRiskControlLogOnly
	log.Error = trimRunes(redactContentModerationSecrets(detail), domain.MaxFlaggedModerationExcerptRunes)
	s.enqueueRecord(ContentModerationCheckInput{UserID: input.UserID, Endpoint: input.Endpoint}, cfg, log, "", false, false)
}
