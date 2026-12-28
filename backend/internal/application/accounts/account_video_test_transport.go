package accounts

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/httpbody"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/urlvalidator"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

func videoTestURL(account *domain.Account, op mediaprotocol.Operation, id string) (string, error) {
	driver, err := mediaprotocol.Select(account.GetCredential("media_protocol"))
	if err != nil {
		return "", err
	}
	if driver != nil {
		return driver.URL(account.GetMultimodalBaseURL(), op, id)
	}
	path, err := gatewaycore.MultimodalMediaUpstreamPath(op, id)
	if err != nil {
		return "", err
	}
	return gatewayprotocol.BuildOpenAIEndpointURL(account.GetMultimodalBaseURL(), path), nil
}
func (s *AccountTestService) videoTestHTTP(ctx context.Context, account *domain.Account, method, target string, payload []byte) (int, []byte, error) {
	req, err := http.NewRequestWithContext(accounttransport.WithHTTPUpstreamRedirectsDisabled(
		accounttransport.WithAccountEgressContext(ctx, account, s.cfg)), method, target, bytes.NewReader(payload))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+account.GetOpenAIProtocolAPIKey())
	req.Header.Set("Accept", "application/json")
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	account.ApplyHeaderOverridesWithContext(ctx, req.Header)
	resp, err := s.doAccountTestHTTPUpstream(req, "", account)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := httpbody.ReadAllLimited(resp.Body, 1<<20)
	return resp.StatusCode, raw, err
}

func decodeVideoTestTask(account *domain.Account, op mediaprotocol.Operation, raw []byte, expected string) (mediaprotocol.Task, error) {
	driver, err := mediaprotocol.Select(account.GetCredential("media_protocol"))
	if err != nil {
		return mediaprotocol.Task{}, err
	}
	if driver != nil {
		task, err := driver.DecodeTask(op, raw, expected)
		if err == nil && task.Status == "completed" {
			task.Progress = 100
		}
		if err == nil && op == mediaprotocol.VideoGenerate {
			task.Status, task.Artifact, task.Progress = "queued", "", 0
		}
		return task, err
	}
	if !gjson.ValidBytes(raw) || !gjson.ParseBytes(raw).IsObject() {
		return mediaprotocol.Task{}, fmt.Errorf("invalid video receipt")
	}
	id := grokupstream.ExtractGrokMediaVideoRequestID(raw)
	if id == "" {
		id = expected
	}
	checker, _ := mediaprotocol.Select(mediaprotocol.ThirdPartyVideo)
	if _, err := mediaprotocol.PublicTaskID(checker, account.ID, id); err != nil || (expected != "" && id != expected) {
		return mediaprotocol.Task{}, fmt.Errorf("invalid video task identity")
	}
	task := mediaprotocol.Task{ID: id, Status: "queued"}
	if op == mediaprotocol.VideoGenerate {
		return task, nil
	}
	status := strings.ToLower(gjson.GetBytes(raw, "status").Str)
	if status == "" {
		status = strings.ToLower(gjson.GetBytes(raw, "data.status").Str)
	}
	switch status {
	case "failed", "error", "cancelled", "canceled", "expired":
		task.Status = "failed"
	case "completed", "succeeded", "success":
		task.Status, task.Progress = "completed", 100
		for _, path := range []string{"video.url", "video_url", "url", "result_url", "content.video_url", "data.video_url", "data.url", "metadata.url"} {
			if value := gjson.GetBytes(raw, path).Str; value != "" {
				task.Artifact = value
				break
			}
		}
	case "queued", "pending":
		task.Status = "queued"
	case "processing", "running", "in_progress":
		task.Status = "in_progress"
		task.Progress = int(min(max(gjson.GetBytes(raw, "progress").Int(), 0), 99))
	default:
		return mediaprotocol.Task{}, fmt.Errorf("invalid video task state")
	}
	return task, nil
}

func (s *AccountTestService) submitVideoTest(ctx context.Context, account *domain.Account, payload []byte, id string) (mediaprotocol.Task, string, string) {
	unknown := "Submission outcome is unknown. Keep this test ID and check the supplier before submitting another generation."
	target, err := videoTestURL(account, mediaprotocol.VideoGenerate, "")
	if err != nil {
		return mediaprotocol.Task{}, "failed", "The supplier endpoint is invalid"
	}
	if account.IsThirdPartyVideoProvider() {
		// Never use a user-supplied provider request ID. This UUID belongs to
		// the single durable manual-test operation.
		payload, err = sjson.SetBytes(payload, "client_request_id", id)
		if err != nil {
			return mediaprotocol.Task{}, "failed", "The video request could not be encoded"
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	status, raw, err := s.videoTestHTTP(ctx, account, http.MethodPost, target, payload)
	if err == nil && status >= 400 && status < 500 && status != 408 && status != http.StatusConflict {
		return mediaprotocol.Task{}, "failed", fmt.Sprintf("The supplier rejected the test (HTTP %d)", status)
	}
	if err != nil || status < 200 || status >= 300 {
		return mediaprotocol.Task{}, "unknown", unknown
	}
	task, err := decodeVideoTestTask(account, mediaprotocol.VideoGenerate, raw, "")
	if err != nil {
		return mediaprotocol.Task{}, "unknown", unknown
	}
	return task, "queued", ""
}

func (s *AccountTestService) findVideoTestReceipt(ctx context.Context, account *domain.Account, clientID string) string {
	target, err := videoTestURL(account, mediaprotocol.VideoGenerate, "")
	if err != nil {
		return ""
	}
	u, err := url.Parse(target)
	if err != nil {
		return ""
	}
	u.Path = strings.TrimSuffix(u.Path, "/videos") + "/tasks/by-client-request-id"
	u.RawPath = ""
	u.RawQuery = url.Values{"client_request_id": {clientID}}.Encode()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	status, raw, err := s.videoTestHTTP(ctx, account, http.MethodGet, u.String(), nil)
	if err != nil || status < 200 || status >= 300 {
		return ""
	}
	if echoed := gjson.GetBytes(raw, "client_request_id"); echoed.Exists() && echoed.Str != clientID {
		return ""
	}
	task, err := decodeVideoTestTask(account, mediaprotocol.VideoGenerate, raw, "")
	if err != nil {
		return ""
	}
	return task.ID
}

func (s *AccountTestService) readVideoTestTask(ctx context.Context, account *domain.Account, id string) (mediaprotocol.Task, error) {
	target, err := videoTestURL(account, mediaprotocol.VideoStatus, id)
	if err != nil {
		return mediaprotocol.Task{}, invalidVideoTest("Invalid video status endpoint")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	status, raw, err := s.videoTestHTTP(ctx, account, http.MethodGet, target, nil)
	unavailable := func() (mediaprotocol.Task, error) {
		return mediaprotocol.Task{}, infraerrors.New(http.StatusBadGateway, "VIDEO_TEST_STATUS_UNAVAILABLE", "Unable to read this video task. Query the same test again.")
	}
	if err != nil || status < 200 || status >= 300 {
		return unavailable()
	}
	task, err := decodeVideoTestTask(account, mediaprotocol.VideoStatus, raw, id)
	if err != nil {
		return unavailable()
	}
	if task.Artifact != "" {
		// Authenticated relay /content paths are rebuilt from the saved
		// provider and task ID. Arbitrary locations never receive the key.
		content, _ := videoTestURL(account, mediaprotocol.VideoContent, id)
		rawURL, e := url.Parse(task.Artifact)
		contentURL, _ := url.Parse(content)
		if !account.IsArkMediaAccount() && !account.IsThirdPartyVideoProvider() && e == nil &&
			rawURL.User == nil && rawURL.RawQuery == "" && rawURL.Fragment == "" && rawURL.Path == contentURL.Path &&
			(rawURL.Host == "" || (strings.EqualFold(rawURL.Host, contentURL.Host) && rawURL.Scheme == contentURL.Scheme)) {
			task.Artifact = ""
		} else {
			allowHTTP := s.cfg != nil && s.cfg.Security.URLAllowlist.AllowInsecureHTTP
			if _, err := urlvalidator.ValidatePublicHTTPURL(task.Artifact, allowHTTP); err != nil || strings.ContainsAny(task.Artifact, "#\\") || len(task.Artifact) > 16384 {
				return unavailable()
			}
		}
	}
	if !slices.Contains([]string{"queued", "in_progress", "completed", "failed"}, task.Status) {
		return unavailable()
	}
	return task, nil
}
