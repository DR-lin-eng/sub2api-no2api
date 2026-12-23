package gateway

import (
	"encoding/json"
	"fmt"
	"strings"

	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// The native Ark task API (POST/GET /api/v3/contents/generations/tasks) reuses
// the multimodal video owner: scheduling, holds, owner binding and settlement
// are unchanged. Only the request/response envelopes stay in Ark's format.
const (
	MultimodalArkNativeTaskKey = "multimodal_ark_native_task"
	MultimodalVideosClientKey  = "multimodal_videos_client"
)

func IsMultimodalArkNativeTask(c *gin.Context) bool {
	if c == nil {
		return false
	}
	value, ok := c.Get(MultimodalArkNativeTaskKey)
	return ok && value == true
}

// renderArkNativeTaskResponse runs after billing and owner binding. A create
// returns only the gateway task ID; a status read returns the upstream Ark
// task with its ID replaced, including the signed result URL once settled.
func renderArkNativeTaskResponse(endpoint mediaprotocol.Operation, publicID string, upstream []byte) ([]byte, error) {
	publicID = strings.TrimSpace(publicID)
	if publicID == "" {
		return nil, fmt.Errorf("native Ark task response has no task ID")
	}
	if endpoint.IsVideoGenerationRequest() {
		return json.Marshal(map[string]string{"id": publicID})
	}
	// Providers occasionally populate content on a queued or failed task.
	// Only a successful, settled status may expose signed artifact URLs.
	if gjson.GetBytes(upstream, "status").String() != "succeeded" && gjson.GetBytes(upstream, "content").IsObject() {
		var err error
		upstream, err = sjson.DeleteBytes(upstream, "content")
		if err != nil {
			return nil, err
		}
	}
	return sjson.SetBytes(upstream, "id", publicID)
}

// applyVideoClient never replaces the driver recovered from a task ID. Only
// new /videos submissions to Ark need a distinct delivery contract.
func (route *multimodalUpstream) applyVideoClient(c *gin.Context, op mediaprotocol.Operation) error {
	videos := c != nil && c.GetBool(MultimodalVideosClientKey)
	if !IsMultimodalArkNativeTask(c) && !videos {
		return nil
	}
	if route.driver == nil || (route.driver.Name() != mediaprotocol.ArkProtocol && route.driver.Name() != mediaprotocol.ThirdPartyVideo) {
		return fmt.Errorf("%w: this video API requires an Ark or third-party video account", mediaprotocol.ErrUnsupported)
	}
	if videos && op == mediaprotocol.VideoGenerate && route.driver.Name() == mediaprotocol.ArkProtocol {
		route.driver = mediaprotocol.ArkForVideos()
	}
	return nil
}

// Reuse the creation snapshot already loaded by billing. A Videos provider
// can omit these fields or report a private alias in place of the public ID.
func arkVideoSnapshotFields(body []byte, record *domain.BalanceHoldRecord) ([]byte, error) {
	var err error
	if record.Model != "" {
		if body, err = sjson.SetBytes(body, "model", record.Model); err != nil {
			return nil, err
		}
	}
	if record.Resolution != "" {
		if body, err = sjson.SetBytes(body, "size", record.Resolution); err != nil {
			return nil, err
		}
	}
	if !record.CreatedAt.IsZero() {
		return sjson.SetBytes(body, "created_at", record.CreatedAt.Unix())
	}
	return body, nil
}

// Render only after the original ID has been bound or the task settled.
// Proxied jobs never return an upstream body, even on the Ark status route.
func renderArkVideoResponse(driver mediaprotocol.Driver, op mediaprotocol.Operation, id string, billed, upstream []byte) ([]byte, error) {
	if op.IsVideoGenerationRequest() {
		id = grokupstream.ExtractGrokMediaVideoRequestID(billed)
	}
	if op != mediaprotocol.VideoStatus || !mediaprotocol.ProxiesVideo(driver) {
		return renderArkNativeTaskResponse(op, id, upstream)
	}
	task := gjson.ParseBytes(billed)
	if id == "" || task.Get("id").Str != id {
		return nil, fmt.Errorf("invalid video task identity")
	}
	out := map[string]any{"id": id}
	switch task.Get("status").Str {
	case "queued":
		out["status"] = "queued"
	case "in_progress":
		out["status"] = "running"
	case "completed":
		if task.Get("url").Str == "" {
			return nil, fmt.Errorf("completed video task has no content path")
		}
		out["status"] = "succeeded"
		out["content"] = map[string]string{"video_url": task.Get("url").Str}
		if tokens := task.Get("usage.completion_tokens").Int(); tokens > 0 {
			out["usage"] = map[string]int64{"completion_tokens": tokens}
		}
	case "failed":
		out["status"] = "failed"
		out["error"] = map[string]string{"code": "VideoGenerationFailed", "message": "Video generation failed"}
	default:
		return nil, fmt.Errorf("unrecognized video task status")
	}
	for _, pair := range [][2]string{{"model", "model"}, {"size", "resolution"}, {"seconds", "duration"}, {"created_at", "created_at"}} {
		if value := task.Get(pair[0]); value.Exists() {
			out[pair[1]] = value.Value()
		}
	}
	return json.Marshal(out)
}

// MarkMultimodalArkNativeTask is set by the native Ark routes only.
func MarkMultimodalArkNativeTask(c *gin.Context) {
	if c != nil {
		c.Set(MultimodalArkNativeTaskKey, true)
	}
}

// NormalizeArkNativeVideoTaskRequest validates a native Ark create body and
// adds the joined content text as the gateway prompt used for moderation.
// The Ark driver rejects the request unless that prompt still matches.
func NormalizeArkNativeVideoTaskRequest(body []byte) ([]byte, error) {
	var fields map[string]any
	if err := json.Unmarshal(body, &fields); err != nil || fields == nil {
		return nil, fmt.Errorf("request body must be a JSON object")
	}
	prompt, err := mediaprotocol.ValidateArkNativeVideoTask(fields)
	if err != nil {
		return nil, err
	}
	if gjson.GetBytes(body, "model").String() != fields["model"] {
		return nil, fmt.Errorf("conflicting Ark model identifiers")
	}
	// Re-encode the validated object so pricing, moderation and the adapter
	// observe the same values even when the input had repeated JSON keys.
	fields["prompt"] = prompt
	return json.Marshal(fields)
}
