package accounts

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/idempotency"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const videoTestRetention = 7 * 24 * time.Hour

type VideoTestTask struct {
	ID             string    `json:"id"`
	ProviderTaskID string    `json:"provider_task_id,omitempty"`
	GroupID        int64     `json:"group_id"`
	Model          string    `json:"model"`
	Status         string    `json:"status"`
	Progress       int       `json:"progress"`
	Duration       int       `json:"duration"`
	Resolution     string    `json:"resolution"`
	AspectRatio    string    `json:"aspect_ratio"`
	Message        string    `json:"message,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	Replay         bool      `json:"replayed,omitempty"`
}

// The existing SQL idempotency table owns receipt recovery across nodes and
// restarts. Never store credentials, signed artifact URLs or the prompt.
type videoTestReceipt struct {
	Version         int           `json:"version"`
	AccountIdentity string        `json:"account_identity"`
	ClientRequestID string        `json:"client_request_id,omitempty"`
	Task            VideoTestTask `json:"task"`
}

func videoTestScope(actor, account int64) string {
	return fmt.Sprintf("account_video_test:%d:%d", actor, account)
}
func validVideoTestID(id string) bool {
	parsed, err := uuid.Parse(id)
	return err == nil && parsed.String() == id
}
func normalizeVideoTestRequest(r VideoTestRequest) VideoTestRequest {
	r.Model = strings.TrimSpace(r.Model)
	r.Prompt = strings.TrimSpace(r.Prompt)
	if r.AspectRatio == "" {
		r.AspectRatio = "16:9"
	}
	return r
}
func accountVideoTestIdentity(account *domain.Account) string {
	raw, _ := json.Marshal([]any{account.ID, account.Platform, account.Type, account.GetMultimodalBaseURL(),
		account.GetCredential("media_protocol"), account.GetOpenAIProtocolAPIKey(),
		account.Credentials["header_override_enabled"], account.Credentials["header_overrides"]})
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}
func videoTestRepository() ports.IdempotencyRepository {
	if coordinator := idempotency.DefaultIdempotencyCoordinator(); coordinator != nil {
		return coordinator.Repository()
	}
	return nil
}
func (s *AccountTestService) loadVideoTest(ctx context.Context, actor, accountID int64, id string) (*domain.Account, *domain.IdempotencyRecord, *videoTestReceipt, error) {
	if actor <= 0 || !validVideoTestID(id) {
		return nil, nil, nil, invalidVideoTest("Invalid video test identifier")
	}
	account, err := s.videoTestAccount(ctx, accountID)
	if err != nil {
		return nil, nil, nil, err
	}
	repo := videoTestRepository()
	if repo == nil {
		return nil, nil, nil, videoTestUnavailable()
	}
	rec, err := repo.GetByScopeAndKeyHash(ctx, videoTestScope(actor, accountID), idempotency.HashIdempotencyKey(id))
	if err != nil {
		return nil, nil, nil, videoTestUnavailable()
	}
	if rec == nil || !rec.ExpiresAt.After(time.Now()) {
		return nil, nil, nil, infraerrors.NotFound("VIDEO_TEST_NOT_FOUND", "Video test not found or expired")
	}
	if rec.ResponseBody == nil {
		return nil, nil, nil, infraerrors.Conflict("VIDEO_TEST_SUBMITTING", "The test receipt is being saved. Query this same test again.")
	}
	var receipt videoTestReceipt
	if json.Unmarshal([]byte(*rec.ResponseBody), &receipt) != nil || receipt.Version != 1 || receipt.Task.ID != id ||
		receipt.AccountIdentity != accountVideoTestIdentity(account) {
		return nil, nil, nil, infraerrors.Conflict("VIDEO_TEST_ACCOUNT_CHANGED", "The original video provider configuration has changed")
	}
	return account, rec, &receipt, nil
}
func saveVideoTest(ctx context.Context, repo ports.IdempotencyRepository, rec *domain.IdempotencyRecord, receipt *videoTestReceipt) error {
	if repo == nil {
		return videoTestUnavailable()
	}
	raw, err := json.Marshal(receipt)
	if err != nil {
		return videoTestUnavailable()
	}
	if err = repo.MarkSucceeded(ctx, rec.ID, 200, string(raw), rec.ExpiresAt); err != nil {
		return videoTestUnavailable()
	}
	return nil
}

// SubmitAccountVideoTest creates at most one supplier task per actor/account/id.
// Persist an unknown outcome before calling the supplier, so a crash, timeout
// or failed receipt write can never turn a retry into another paid POST.
func (s *AccountTestService) SubmitAccountVideoTest(ctx context.Context, actor, accountID int64, id string, req VideoTestRequest) (*VideoTestTask, error) {
	if actor <= 0 || !validVideoTestID(id) {
		return nil, invalidVideoTest("A UUID test identifier is required")
	}
	req = normalizeVideoTestRequest(req)
	fingerprint, err := idempotency.BuildIdempotencyFingerprint("POST", "/account/"+strconv.FormatInt(accountID, 10)+"/video-test", strconv.FormatInt(actor, 10), req)
	if err != nil {
		return nil, err
	}
	repo := videoTestRepository()
	if repo == nil {
		return nil, videoTestUnavailable()
	}
	existing, err := repo.GetByScopeAndKeyHash(ctx, videoTestScope(actor, accountID), idempotency.HashIdempotencyKey(id))
	if err != nil {
		return nil, videoTestUnavailable()
	}
	replay := func() (*VideoTestTask, error) {
		_, record, receipt, err := s.loadVideoTest(ctx, actor, accountID, id)
		if err != nil {
			return nil, err
		}
		if record.RequestFingerprint != fingerprint {
			return nil, domain.ErrIdempotencyKeyConflict
		}
		result := receipt.Task
		result.Replay = true
		return &result, nil
	}
	if existing != nil {
		return replay()
	}
	account, err := s.videoTestAccount(ctx, accountID)
	if err != nil {
		return nil, err
	}
	payload, err := s.prepareVideoTest(ctx, account, req)
	if err != nil {
		return nil, err
	}
	expires := time.Now().Add(videoTestRetention)
	record := &domain.IdempotencyRecord{Scope: videoTestScope(actor, accountID), IdempotencyKeyHash: idempotency.HashIdempotencyKey(id),
		RequestFingerprint: fingerprint, Status: domain.IdempotencyStatusProcessing, LockedUntil: &expires, ExpiresAt: expires}
	claimed, err := repo.CreateProcessing(ctx, record)
	if err != nil {
		return nil, videoTestUnavailable()
	}
	if !claimed {
		return replay()
	}
	receipt := &videoTestReceipt{Version: 1, AccountIdentity: accountVideoTestIdentity(account), Task: VideoTestTask{
		ID: id, GroupID: req.GroupID, Model: req.Model, Status: "unknown", Duration: req.Duration, Resolution: req.Resolution,
		AspectRatio: req.AspectRatio, Message: "Submission outcome is unknown. Do not create another test until the supplier has been checked.", CreatedAt: time.Now().UTC(),
	}}
	if account.IsThirdPartyVideoProvider() {
		// This value is generated server-side, never taken from the caller.
		receipt.ClientRequestID = "admin-test-" + uuid.NewString()
	}
	// Finish this short submission and save the receipt even if the browser
	// disconnects. No background polling or unbounded goroutine is started.
	run, cancel := context.WithTimeout(context.WithoutCancel(ctx), 65*time.Second)
	defer cancel()
	if err = saveVideoTest(run, repo, record, receipt); err != nil {
		return nil, err
	}
	task, outcome, message := s.submitVideoTest(run, account, payload, receipt.ClientRequestID)
	receipt.Task.Status, receipt.Task.Message = outcome, message
	if task.ID != "" {
		receipt.Task.ProviderTaskID = task.ID
		receipt.Task.Progress = task.Progress
	}
	if err = saveVideoTest(run, repo, record, receipt); err != nil {
		return nil, err
	}
	result := receipt.Task
	return &result, nil
}

func (s *AccountTestService) GetAccountVideoTest(ctx context.Context, actor, accountID int64, id string) (*VideoTestTask, error) {
	account, record, receipt, err := s.loadVideoTest(ctx, actor, accountID, id)
	if err != nil {
		return nil, err
	}
	result := receipt.Task
	if result.ProviderTaskID == "" && result.Status == "unknown" && account.IsThirdPartyVideoProvider() && receipt.ClientRequestID != "" {
		// Recovery may only issue GET for the original receipt. Unsupported
		// lookup or an ambiguous response leaves the test explicitly unknown.
		if found := s.findVideoTestReceipt(ctx, account, receipt.ClientRequestID); found != "" {
			result.ProviderTaskID = found
			result.Status, result.Message = "queued", ""
			receipt.Task = result
			if err = saveVideoTest(ctx, videoTestRepository(), record, receipt); err != nil {
				return nil, err
			}
		}
	}
	if result.ProviderTaskID == "" {
		return &result, nil
	}
	task, err := s.readVideoTestTask(ctx, account, result.ProviderTaskID)
	if err != nil {
		return nil, err
	}
	result.Status, result.Progress = task.Status, task.Progress
	if result.Status == "completed" {
		result.Progress = 100
	}
	result.Message = ""
	if task.Status == "failed" {
		result.Message = "The supplier reported a failed or cancelled video task"
	}
	return &result, nil
}

func (s *AccountTestService) DownloadAccountVideoTest(ctx context.Context, c *gin.Context, actor, accountID int64, id string) error {
	account, _, receipt, err := s.loadVideoTest(ctx, actor, accountID, id)
	if err != nil {
		return err
	}
	if receipt.Task.ProviderTaskID == "" {
		return infraerrors.Conflict("VIDEO_TEST_NOT_READY", "The video task is not ready")
	}
	task, err := s.readVideoTestTask(ctx, account, receipt.Task.ProviderTaskID)
	if err != nil {
		return err
	}
	if task.Status != "completed" {
		return infraerrors.Conflict("VIDEO_TEST_NOT_READY", "The supplier has not completed this video")
	}
	return s.videoTestGateway.ProxyAccountVideoTest(ctx, c, account, task.ID, task.Artifact)
}
