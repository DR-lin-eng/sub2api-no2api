package content

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/mailutil"
)

// CyberPolicyRecordInput 是一次 cyber_policy 硬阻断的风控记录入参。
type CyberPolicyRecordInput struct {
	Provider, Action, Category, Prompt string
	RequestID                          string
	UserID                             int64
	UserEmail                          string
	APIKeyID                           int64
	APIKeyName                         string
	GroupID                            *int64
	GroupName                          string
	Endpoint                           string
	Model                              string
	UpstreamMessage                    string
	UpstreamBody                       string
	UpstreamStatus                     int
	UpstreamInTok                      int
	UpstreamOutTok                     int
	// LogOnly is captured by the gateway at request time for trusted users.
	LogOnly bool
}

// RecordCyberPolicyEvent 把一次 cyber_policy 硬阻断写入风控中心日志、计入违规计数、
// 并给用户发邮件。当前请求已由 gateway 透传给用户；本方法仅做事后记录/通知/计数。
// 受 risk_control_enabled 总开关和内容审核 group/model scope 约束，
// 不受内容审核 Enabled/Mode/sample 约束。
func (s *ContentModerationService) RecordCyberPolicyEvent(ctx context.Context, in CyberPolicyRecordInput) {
	if s == nil || s.repo == nil {
		return
	}
	runtimeSnapshot, err := s.loadRuntimeSnapshot(ctx)
	if err != nil {
		slog.Warn("content_moderation.cyber_runtime_snapshot_load_failed", "error", err)
		return
	}
	if !runtimeSnapshot.riskControlEnabled {
		return
	}
	cfg := runtimeSnapshot.config
	if cfg == nil || !cfg.includesGroup(in.GroupID) || !cfg.includesModel(in.Model) {
		return
	}
	var userID *int64
	logOnly := in.LogOnly
	if in.UserID > 0 {
		userID = &in.UserID
		if _, ok := runtimeSnapshot.allowlistedUsers[in.UserID]; ok {
			logOnly = true
		}
	}
	var apiKeyID *int64
	if in.APIKeyID > 0 {
		apiKeyID = &in.APIKeyID
	}
	mode := "post_upstream"
	if logOnly {
		mode = domain.ContentModerationModeCyberLogOnly
	}
	errBody := strings.TrimSpace(in.UpstreamMessage)
	if b := strings.TrimSpace(in.UpstreamBody); b != "" {
		// 原始 body 不在此预脱敏；写入 log.Error 前由 redactContentModerationSecrets 统一脱敏。
		errBody = strings.TrimSpace(errBody + "\n" + b)
	}
	if in.UpstreamInTok > 0 || in.UpstreamOutTok > 0 {
		errBody = fmt.Sprintf("%s\nupstream_usage=in:%d,out:%d", errBody, in.UpstreamInTok, in.UpstreamOutTok)
	}
	provider := strings.TrimSpace(in.Provider)
	if provider == "" {
		provider = domain.PlatformOpenAI
	}
	action := in.Action
	if action == "" {
		action = domain.ContentModerationActionCyberPolicy
	}
	category := trimRunes(strings.TrimSpace(in.Category), domain.MaxModerationCategoryRunes)
	if category == "" {
		category = action
	}
	log := &domain.ContentModerationLog{
		InputExcerpt:    trimRunes(redactContentModerationSecrets(in.Prompt), domain.MaxFlaggedModerationExcerptRunes),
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
		Mode:            mode,
		Action:          action,
		Flagged:         true,
		HighestCategory: category,
		HighestScore:    1.0,
		Error:           trimRunes(redactContentModerationSecrets(errBody), domain.MaxFlaggedModerationExcerptRunes),
		CreatedAt:       time.Now(),
	}
	s.persistUpstreamRejection(ctx, cfg, log)
}

// Save evidence before SMTP. The exclusion switch suppresses counting on
// both the current hit and future window queries, without disabling notices.
func (s *ContentModerationService) persistUpstreamRejection(ctx context.Context, cfg *ContentModerationConfig, log *domain.ContentModerationLog) {
	logOnly := isContentModerationLogOnlyMode(log.Mode)
	autoBanned := false
	// 可信用户（log-only）只保留审计，不做封号计数/处罚，也不发送通知邮件。
	if !cfg.CyberPolicyExcludeFromBanCount && !logOnly {
		autoBanned = s.applyFlaggedAccountSideEffects(ctx, cfg, log)
	}
	log.EmailSent = false
	logPersisted := true
	if err := s.repo.CreateLog(ctx, log); err != nil {
		logPersisted = false
		slog.Warn("content_moderation.upstream_create_log_failed", "user_id", contentModerationEmailUserID(log), "error", err)
	}
	emailSent := false
	if !logOnly && s.emailService != nil && strings.TrimSpace(log.UserEmail) != "" {
		if log.Action == domain.ContentModerationActionOpenAISafety {
			s.sendFlaggedNotificationSideEffects(ctx, cfg, log, autoBanned)
			emailSent = log.EmailSent
		} else {
			if err := s.sendCyberPolicyEmail(ctx, log); err != nil {
				slog.Warn("content_moderation.upstream_email_failed", "user_id", contentModerationEmailUserID(log), "error", err)
			} else {
				emailSent = true
			}
			if autoBanned {
				if err := s.sendAccountDisabledEmail(ctx, cfg, log); err != nil {
					slog.Warn("content_moderation.upstream_ban_email_failed", "user_id", contentModerationEmailUserID(log), "error", err)
				} else {
					emailSent = true
				}
			}
		}
	}
	if logPersisted && emailSent {
		if err := s.repo.UpdateLogEmailSent(ctx, log.ID, true); err != nil {
			slog.Warn("content_moderation.upstream_update_email_sent_failed", "log_id", log.ID, "error", err)
		}
	}
}

func (s *ContentModerationService) sendCyberPolicyEmail(ctx context.Context, log *domain.ContentModerationLog) error {
	siteName := s.siteName(ctx)
	if s.emailService.NotificationSender() != nil {
		variables := map[string]string{
			"triggered_at":     log.CreatedAt.UTC().Format(time.RFC3339),
			"model":            defaultContentModerationString(log.Model, "-"),
			"group_name":       defaultContentModerationString(log.GroupName, "-"),
			"upstream_message": defaultContentModerationString(log.Error, "-"),
		}
		err := s.emailService.NotificationSender().Send(ctx, domain.NotificationEmailSendInput{
			Event:          domain.NotificationEmailEventCyberPolicyNotice,
			RecipientEmail: log.UserEmail,
			RecipientName:  mailutil.EmailRecipientName(log.UserEmail),
			UserID:         contentModerationEmailUserID(log),
			SourceType:     "content_moderation",
			SourceID:       contentModerationEmailSourceID(log),
			Variables:      variables,
		})
		if err == nil {
			return nil
		}
		if !domain.ShouldFallbackNotificationEmail(err) {
			return err
		}
		slog.Warn("template cyber policy email failed; falling back", "err", err.Error())
	}
	subject := fmt.Sprintf("[%s] 网络安全策略拦截 / Cyber Policy Notice", mailutil.SanitizeEmailHeader(siteName))
	return s.emailService.SendEmail(ctx, log.UserEmail, subject, buildCyberPolicyNoticeEmailBody(siteName, log))
}
