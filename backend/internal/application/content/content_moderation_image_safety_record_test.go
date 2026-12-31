//go:build unit

package content

import (
	"context"
	"net/http"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"

	"github.com/stretchr/testify/require"
)

func TestRecordOpenAISafetyImageIntentIsEvidenceOnly(t *testing.T) {
	repo := &testutil.ContentModerationTestRepo{}
	svc := NewContentModerationService(
		&testutil.ContentModerationTestSettingRepo{Values: map[string]string{
			domain.SettingKeyRiskControlEnabled: "true",
		}},
		repo, nil, nil, nil, nil, nil,
	)
	defer svc.Stop()

	svc.RecordOpenAISafetyEvent(context.Background(), OpenAISafetyRecordInput{
		UserID: 5, UserEmail: "user@example.com", APIKeyID: 9, APIKeyName: "key",
		Endpoint: "/v1/responses", Model: "gpt-5.4", IsImageGeneration: true,
		Prompt: "safe prompt", Category: domain.ContentModerationActionOpenAISafety,
		UpstreamStatus: http.StatusBadRequest, UpstreamType: "invalid_request_error",
		UpstreamCode: "content_policy_violation", UpstreamMessage: "image policy refusal",
	})

	logs := testutil.RequireContentModerationLogCount(t, repo, 1)
	require.Equal(t, domain.ContentModerationActionImageSafety, logs[0].Action)
	require.Equal(t, domain.ContentModerationModeRiskControlLogOnly, logs[0].Mode)
	require.Equal(t, domain.ContentModerationActionImageSafety, logs[0].HighestCategory)
	require.Equal(t, "safe prompt", logs[0].InputExcerpt)
	require.Zero(t, logs[0].ViolationCount)
	require.False(t, logs[0].AutoBanned)
}

func TestUpstreamRefusalCountingScope(t *testing.T) {
	for _, tc := range []struct {
		name, extra, trusted string
		logOnly              bool
		want                 int
	}{
		{"count", "", "", false, 3},
		{"excluded", `,"cyber_policy_exclude_from_ban_count":true`, "", false, 0},
		{"trusted", "", "501", false, 0},
		{"snapshot", "", "", true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			users := &contentModerationTestUserRepo{user: &domain.User{ID: 501, Role: domain.RoleUser, Status: domain.StatusActive}}
			repo := &testutil.ContentModerationTestRepo{}
			svc := NewContentModerationService(&testutil.ContentModerationTestSettingRepo{Values: map[string]string{
				domain.SettingKeyRiskControlEnabled: "true", domain.SettingKeyCyberPolicyUserAllowlist: tc.trusted,
				domain.SettingKeyContentModerationConfig: `{"enabled":false,"mode":"off","auto_ban_enabled":true,"ban_threshold":3,"violation_window_hours":24` + tc.extra + "}",
			}}, repo, nil, nil, users, nil, nil)
			t.Cleanup(svc.Stop)
			hit := OpenAISafetyRecordInput{UserID: 501, Model: "gpt-5.4", UpstreamStatus: 400, UpstreamCode: "content_filter", LogOnly: tc.logOnly}
			svc.RecordOpenAISafetyEvent(ctx, hit)
			svc.RecordCyberPolicyEvent(ctx, CyberPolicyRecordInput{UserID: 501, Action: domain.ContentModerationActionClaudeSafeguard, Model: "claude-opus-5-6", LogOnly: tc.logOnly})
			for _, m := range []string{"gpt-image-2", "gemini-2.5-flash-image", "grok-2-image", "imagen-3", "dall-e-3"} {
				image := hit
				image.UpstreamModel = m
				svc.RecordOpenAISafetyEvent(ctx, image)
			}
			logs := testutil.RequireContentModerationLogCount(t, repo, 7)
			for _, log := range logs[2:] {
				require.Equal(t, domain.ContentModerationActionImageSafety, log.Action)
				require.Zero(t, log.ViolationCount)
			}
			require.Equal(t, domain.StatusActive, users.user.Status)
			hit.UpstreamCode = "refusal"
			hit.UpstreamStatus = 200
			hit.IsImageGeneration = true
			svc.RecordOpenAISafetyEvent(ctx, hit)
			final := repo.SnapshotLogs()[7]
			require.Equal(t, domain.ContentModerationActionOpenAISafety, final.Action)
			require.Equal(t, tc.want, final.ViolationCount)
			require.Equal(t, tc.want == 3, final.AutoBanned)
			require.Equal(t, tc.want == 3, users.user.Status == domain.StatusDisabled)
		})
	}
}

type safetyTestMailer struct{ repo *cyberOrderingTestRepo }

func (m safetyTestMailer) NotificationSender() ports.NotificationEmailSender { return nil }
func (m safetyTestMailer) SendEmail(context.Context, string, string, string) error {
	m.repo.mu.Lock()
	defer m.repo.mu.Unlock()
	m.repo.calls = append(m.repo.calls, "notify")
	return nil
}
func TestOpenAISafetyNotificationPolicy(t *testing.T) {
	for _, tc := range []struct {
		name, config string
		trusted      bool
		calls        []string
	}{
		{"excluded still notified", `{"email_on_hit":true,"cyber_policy_exclude_from_ban_count":true}`, false, []string{"create", "notify", "update_email_sent"}},
		{"notification disabled", `{"email_on_hit":false}`, false, []string{"create"}},
		{"trusted", `{"email_on_hit":true}`, true, []string{"create"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &cyberOrderingTestRepo{}
			svc := NewContentModerationService(&testutil.ContentModerationTestSettingRepo{Values: map[string]string{
				domain.SettingKeyRiskControlEnabled: "true", domain.SettingKeyContentModerationConfig: tc.config,
			}}, repo, nil, nil, nil, nil, safetyTestMailer{repo})
			t.Cleanup(svc.Stop)
			svc.RecordOpenAISafetyEvent(context.Background(), OpenAISafetyRecordInput{UserID: 5, UserEmail: "user@fixture.invalid", Model: "gpt-5.4", LogOnly: tc.trusted, UpstreamCode: "refusal"})
			require.Equal(t, tc.calls, repo.snapshot())
		})
	}
}

func TestOpenAISafetyFullQueueAppliesBoundedFallback(t *testing.T) {
	repo := &testutil.ContentModerationTestRepo{}
	settings := &testutil.ContentModerationTestSettingRepo{Values: map[string]string{
		domain.SettingKeyRiskControlEnabled: "true", domain.SettingKeyContentModerationConfig: `{"queue_size":1,"email_on_hit":false}`,
	}}
	// Hold the queue at capacity without starting a consumer.
	svc := &ContentModerationService{repo: repo, settingRepo: settings, asyncNotify: make(chan struct{}, 1)}
	require.True(t, svc.pushAsyncTask(&contentModerationTask{}, 1))
	svc.SubmitOpenAISafetyEvent(context.Background(), OpenAISafetyRecordInput{UserID: 5, Model: "gpt-5.4", UpstreamCode: "refusal"})
	logs := repo.SnapshotLogs()
	require.Len(t, logs, 1)
	require.Equal(t, 1, logs[0].ViolationCount)
	require.Zero(t, svc.asyncDropped.Load())
}

func TestInvalidPromptIsOnlyEvidence(t *testing.T) {
	users := &contentModerationTestUserRepo{user: &domain.User{ID: 501, Role: domain.RoleUser, Status: domain.StatusActive}}
	repo := &testutil.ContentModerationTestRepo{}
	mail := &cyberOrderingTestRepo{}
	svc := NewContentModerationService(&testutil.ContentModerationTestSettingRepo{Values: map[string]string{
		domain.SettingKeyRiskControlEnabled: "true", domain.SettingKeyContentModerationConfig: `{"auto_ban_enabled":true,"ban_threshold":1,"email_on_hit":true}`,
	}}, repo, nil, nil, users, nil, safetyTestMailer{mail})
	t.Cleanup(svc.Stop)
	for _, in := range []OpenAISafetyRecordInput{{UpstreamCode: "invalid_prompt"}, {UpstreamType: "INVALID_PROMPT"}, {Category: domain.ContentModerationInvalidPromptCategory}} {
		in.UserID = 501
		in.UserEmail = "user@example.invalid"
		in.Model = "gpt-5.4"
		svc.RecordOpenAISafetyEvent(t.Context(), in)
	}
	for _, log := range testutil.RequireContentModerationLogCount(t, repo, 3) {
		require.Equal(t, domain.ContentModerationInvalidPromptCategory, log.HighestCategory)
		require.Equal(t, domain.ContentModerationModeRiskControlLogOnly, log.Mode)
		require.Zero(t, log.ViolationCount)
		require.False(t, log.AutoBanned)
	}
	require.Equal(t, domain.StatusActive, users.user.Status)
	require.Empty(t, mail.snapshot())
}
