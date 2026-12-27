package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

type multimodalUpstream struct {
	driver mediaprotocol.Driver
	url    string
	rawID  string
}

func (s *OpenAIGatewayService) doMultimodalRequest(c *gin.Context, req *http.Request, account *domain.Account, route multimodalUpstream, op mediaprotocol.Operation, body []byte) (*http.Response, mediaprotocol.Task, error) {
	if mediaprotocol.ProxiesVideo(route.driver) {
		return s.doProxiedVideo(c, req, account, route, op, body)
	}
	resp, err := accounttransport.DoAccountHTTPUpstream(s.httpUpstream, req, "", account)
	return resp, mediaprotocol.Task{}, err
}

func resolveMultimodalUpstream(account *domain.Account, op mediaprotocol.Operation, id string) (multimodalUpstream, error) {
	var route multimodalUpstream
	var err error
	if op.IsVideoTaskRequest() {
		route.driver, route.rawID = mediaprotocol.Lookup(account.ID, id)
	} else {
		route.driver, err = mediaprotocol.Select(account.GetCredential("media_protocol"))
		if err != nil {
			return route, err
		}
	}
	if route.driver == nil {
		route.url, err = buildMultimodalMediaURL(account, op, id)
	} else {
		route.url, err = route.driver.URL(account.GetMultimodalBaseURL(), op, route.rawID)
	}
	return route, err
}

func encodeNativeMediaRequest(driver mediaprotocol.Driver, op mediaprotocol.Operation, model string, body, originalBody []byte, contentType string, info grokupstream.GrokMediaRequestInfo, videoReq VideoBalanceHoldRequest) ([]byte, error) {
	fields, err := gatewayprotocol.CustomModelJSONAdapterBase(body, contentType)
	if err != nil || fields == nil {
		return nil, fmt.Errorf("%w: expected JSON object or multipart form", mediaprotocol.ErrUnsupported)
	}
	fields["model"] = model
	// A native provider's defaults can differ from the gateway defaults. Send
	// the exact duration and tier already priced by admission, including when
	// the client omitted them. Reject values outside the priceable range.
	if op.IsVideoGenerationRequest() {
		duration := info.DurationSeconds
		maxDuration := domain.VideoBillingMaxDurationSeconds
		nativeSeedance := driver.Name() == mediaprotocol.ArkProtocol && videoReq.SeedanceModel != ""
		if nativeSeedance {
			maxDuration = mediaprotocol.SeedanceMaxSeconds(videoReq.SeedanceModel)
		} else if driver.Name() == mediaprotocol.ThirdPartyVideo {
			maxDuration = mediaprotocol.ThirdPartyVideoMaxSeconds
		}
		if value, ok := fields["duration"]; ok {
			seconds, parseErr := strconv.Atoi(fmt.Sprint(value))
			if seconds == -1 && nativeSeedance {
				// A template cannot enable automatic duration after a fixed hold.
				requested := gjson.GetBytes(originalBody, "duration")
				if requested.Type != gjson.Number || requested.Float() != -1 || duration != maxDuration || !gjson.ValidBytes(originalBody) {
					return nil, fmt.Errorf("%w: automatic duration was not reserved", mediaprotocol.ErrUnsupported)
				}
				duration = -1
			} else if parseErr != nil || seconds != duration || seconds < domain.VideoBillingMinDurationSeconds || seconds > maxDuration {
				return nil, fmt.Errorf("%w: duration must match the priced video duration", mediaprotocol.ErrUnsupported)
			}
		}
		if raw, ok := fields["resolution"]; ok {
			value := strings.TrimSpace(fmt.Sprint(raw))
			tier, valid := domain.ClassifyVideoBillingResolution(value)
			if nativeSeedance && strings.EqualFold(value, mediaprotocol.Seedance4K) {
				tier, valid = mediaprotocol.Seedance4K, true
			}
			if !valid || tier != info.Resolution {
				return nil, fmt.Errorf("%w: resolution must match a supported video billing tier", mediaprotocol.ErrUnsupported)
			}
		}
		fields["duration"] = duration
		fields["resolution"] = info.Resolution
	}
	var encoded []byte
	if op == mediaprotocol.VideoGenerate && driver.Name() == mediaprotocol.ThirdPartyVideo && videoReq.DurationSeconds > 30 {
		encoded, err = mediaprotocol.EncodeLongVideo(fields)
	} else {
		encoded, err = driver.Encode(op, fields)
	}
	if err == nil && videoReq.SeedanceModel != "" && seedanceHasVideoInput(encoded) != videoReq.VideoHasInput {
		return nil, fmt.Errorf("%w: video input changed after pricing", mediaprotocol.ErrUnsupported)
	}
	return encoded, err
}

func nativeVideoResponse(driver mediaprotocol.Driver, accountID int64, task mediaprotocol.Task, c *gin.Context) ([]byte, error) {
	id, err := mediaprotocol.PublicTaskID(driver, accountID, task.ID)
	if err != nil {
		return nil, err
	}
	payload := map[string]any{"id": id, "status": task.Status}
	if task.Progress > 0 {
		payload["progress"] = task.Progress
	}
	if task.Seconds > 0 {
		payload["seconds"] = task.Seconds
	}
	if task.Resolution != "" {
		payload["size"] = task.Resolution
	}
	if task.CreatedAt > 0 {
		payload["created_at"] = task.CreatedAt
	}
	if task.CompletionTokens > 0 {
		payload["usage"] = map[string]int{"completion_tokens": task.CompletionTokens}
	}
	if task.Error != "" {
		payload["error"] = map[string]string{"message": task.Error}
	}
	if task.Artifact != "" {
		payload["url"] = multimodalMediaContentProxyURL(c, id)
		if mediaprotocol.ProxiesVideo(driver) {
			if IsMultimodalArkNativeTask(c) {
				payload["url"] = "/v1/videos/" + id + "/content"
			}
			payload["video_url"] = payload["url"]
			payload["result_url"] = payload["url"]
			payload["metadata"] = map[string]any{"url": payload["url"]}
		}
	}
	return json.Marshal(payload)
}

// Settle before delivery. The original task protocol, not the account's
// current configuration, determines whether a signed URL may be disclosed.
func (s *OpenAIGatewayService) deliverNativeVideo(ctx context.Context, c *gin.Context, account *domain.Account, driver mediaprotocol.Driver, id string, task mediaprotocol.Task, body []byte, start time.Time) (*domain.OpenAIForwardResult, error) {
	if _, err := s.applyMultimodalVideoBilling(ctx, c, account, mediaprotocol.VideoStatus, id, nil, body); err != nil {
		return nil, err
	}
	if task.Status != "completed" {
		writeMultimodalMediaErrorResponse(c, http.StatusConflict, "video_not_ready", "Video content is unavailable for a "+task.Status+" task")
	} else if mediaprotocol.ProxiesVideo(driver) {
		if err := s.proxyGeneratedVideo(ctx, c, account, task.Artifact); err != nil {
			return nil, err
		}
	} else {
		c.Header("Cache-Control", "private, no-store")
		// Browser clients can fetch the signed file in a second, credential-free
		// request. Keep the original 302 contract for all other callers.
		if c.Query("response_format") == "url" {
			c.JSON(http.StatusOK, gin.H{"url": task.Artifact})
		} else {
			c.Header("Location", task.Artifact)
			c.Status(http.StatusFound)
			c.Writer.WriteHeaderNow()
		}
		ops.MarkResponseCommitted(c)
	}
	return &domain.OpenAIForwardResult{Duration: time.Since(start)}, nil
}
