package gateway

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// The upstream uniqueness constraint can span multiple API keys. A caller's
// business identifier must not collide with another tenant sharing an account.
func scopeVideoRequestID(c *gin.Context, accountID int64, body []byte) ([]byte, error) {
	id := strings.TrimSpace(gjson.GetBytes(body, "client_request_id").Str)
	if id == "" && c != nil && c.Request != nil {
		id = strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	}
	key := gatewayprotocol.GetAPIKeyFromContext(c)
	if id == "" || key == nil {
		id = uuid.NewString()
	} else {
		scope := fmt.Sprintf("%d/%d/%d/%d/%s", accountID, key.UserID, key.ID, gatewayprotocol.DerefGroupID(key.GroupID), id)
		id = fmt.Sprintf("s2-%x", sha256.Sum256([]byte(scope)))
	}
	return sjson.SetBytes(body, "client_request_id", id)
}

// A failed read of an accepted task is not a failed generation. Preserve the
// original ID and pending hold until the provider explicitly reports a terminal
// state. Never expose provider error pages or redirect headers to the client.
func (s *OpenAIGatewayService) doProxiedVideo(
	c *gin.Context, req *http.Request, account *domain.Account, route multimodalUpstream,
	op mediaprotocol.Operation, body []byte,
) (*http.Response, mediaprotocol.Task, error) {
	if !account.IsMultimodal() || account.Type != domain.AccountTypeAPIKey || s.cfg == nil {
		return nil, mediaprotocol.Task{}, errors.New("invalid video provider account")
	}
	if _, err := s.ValidateUpstreamBaseURL(account.GetMultimodalBaseURL()); err != nil {
		return nil, mediaprotocol.Task{}, errors.New("invalid video provider base URL")
	}
	ctx, cancel := context.WithTimeout(req.Context(), 45*time.Second)
	defer cancel()
	resp, err := accounttransport.DoAccountHTTPUpstream(s.httpUpstream, req.WithContext(ctx), "", account)
	if err == nil && resp != nil && op == mediaprotocol.VideoGenerate && resp.StatusCode >= 400 && resp.StatusCode < 500 &&
		resp.StatusCode != http.StatusRequestTimeout {
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusConflict && route.driver.Name() == mediaprotocol.ThirdPartyVideo {
			s.locateDuplicateVideo(c, req, account, route, body)
		}
		// An upstream detail can contain a signed URL or account credentials.
		// Keep the status for the existing error and rate-limit policies.
		resp.Body = io.NopCloser(strings.NewReader("{}"))
		return resp, mediaprotocol.Task{}, nil
	}
	task, readErr := s.readProxiedVideoTask(resp, err, route, op)
	if readErr != nil {
		if op.IsVideoLookupRequest() {
			ops.InternalSetOpsUpstreamError(c, http.StatusBadGateway, "video provider status temporarily unavailable", "")
			task = mediaprotocol.Task{ID: route.rawID, Status: "in_progress"}
		} else {
			// Only third-party accounts support lookup by client_request_id.
			// A timeout, 5xx or missing receipt must never replay a POST.
			if route.driver.Name() == mediaprotocol.ThirdPartyVideo {
				task, readErr = s.recoverThirdPartyVideo(req, account, route, body)
			}
			if readErr != nil {
				return nil, mediaprotocol.Task{}, errors.New("video submission outcome unknown")
			}
		}
	}
	if task.Artifact != "" {
		if _, err := s.publicVideoURL(task.Artifact); err != nil {
			return nil, mediaprotocol.Task{}, err
		}
	}
	header := http.Header{"Content-Type": {"application/json"}}
	if resp != nil {
		if id := resp.Header.Get("X-Request-Id"); id != "" && len(id) <= 128 && !strings.ContainsAny(id, "/?#") {
			header.Set("X-Request-Id", id)
		}
	}
	return &http.Response{StatusCode: http.StatusOK, Header: header, Body: http.NoBody}, task, nil
}

// A duplicate POST returns 409 and releases its new reservation. Attach a
// gateway-local status path only when the upstream business-ID lookup and
// the existing gateway owner binding agree. Never adopt a foreign task.
func (s *OpenAIGatewayService) locateDuplicateVideo(c *gin.Context, req *http.Request, account *domain.Account, route multimodalUpstream, body []byte) {
	task, err := s.recoverThirdPartyVideo(req, account, route, body)
	if err != nil {
		return
	}
	id, err := mediaprotocol.PublicTaskID(route.driver, account.ID, task.ID)
	if err != nil {
		return
	}
	owner, err := s.ResolveMultimodalVideoTaskOwner(req.Context(), gatewayprotocol.GetAPIKeyFromContext(c), id)
	if err == nil && owner == account.ID && !c.Writer.Written() {
		location := strings.TrimSuffix(multimodalMediaContentProxyURL(c, id), "/content")
		if IsMultimodalArkNativeTask(c) {
			location = strings.TrimRight(c.Request.URL.Path, "/") + "/" + id
		}
		c.Header("Location", location)
	}
}

func (s *OpenAIGatewayService) readProxiedVideoTask(resp *http.Response, requestErr error, route multimodalUpstream, op mediaprotocol.Operation) (mediaprotocol.Task, error) {
	if requestErr != nil || resp == nil {
		return mediaprotocol.Task{}, errors.New("video task request failed")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || multimodalMediaIsEventStream(resp.Header.Get("Content-Type")) {
		return mediaprotocol.Task{}, errors.New("video task request returned no usable result")
	}
	raw, err := gatewayprotocol.ReadUpstreamResponseBodyLimited(resp.Body, min(int64(1<<20), gatewayprotocol.ResolveUpstreamResponseReadLimit(s.cfg)))
	if err != nil {
		return mediaprotocol.Task{}, err
	}
	return route.driver.DecodeTask(op, raw, route.rawID)
}

func (s *OpenAIGatewayService) recoverThirdPartyVideo(req *http.Request, account *domain.Account, route multimodalUpstream, body []byte) (mediaprotocol.Task, error) {
	id := gjson.GetBytes(body, "client_request_id").Str
	if id == "" {
		return mediaprotocol.Task{}, errors.New("missing video request identifier")
	}
	ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
	defer cancel()
	// Start from the validated submission endpoint. The provider cannot
	// supply a lookup origin and the request identifier is only a query value.
	lookup, err := http.NewRequestWithContext(ctx, http.MethodGet, route.url, nil)
	if err != nil {
		return mediaprotocol.Task{}, err
	}
	lookup.URL.Path = strings.TrimSuffix(lookup.URL.Path, "/videos") + "/tasks/by-client-request-id"
	lookup.URL.RawPath = ""
	lookup.URL.RawQuery = url.Values{"client_request_id": {id}}.Encode()
	lookup.Header = req.Header.Clone()
	lookup.Header.Del("Content-Type")
	resp, err := accounttransport.DoAccountHTTPUpstream(s.httpUpstream, lookup, "", account)
	return s.readProxiedVideoTask(resp, err, route, mediaprotocol.VideoGenerate)
}
