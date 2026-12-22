package gateway

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// The native Ark task API (POST/GET /api/v3/contents/generations/tasks) reuses
// the multimodal video owner: scheduling, holds, owner binding and settlement
// are unchanged. Only the request/response envelopes stay in Ark's format.
const MultimodalArkNativeTaskKey = "multimodal_ark_native_task"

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

func requireArkNativeDriver(driver mediaprotocol.Driver) error {
	if driver == nil || driver.Name() != mediaprotocol.ArkProtocol {
		return fmt.Errorf("%w: native Ark task API requires an Ark media account", mediaprotocol.ErrUnsupported)
	}
	return nil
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
