package protocol

import (
	"strings"

	"github.com/tidwall/gjson"
)

func AnthropicStreamDataIsPing(data string) bool {
	return gjson.Get(data, "type").String() == "ping"
}

func ExtractUpstreamErrorCode(body []byte) string {
	if code := strings.TrimSpace(gjson.GetBytes(body, "error.code").String()); code != "" {
		return code
	}
	if code := strings.TrimSpace(gjson.GetBytes(body, "detail.code").String()); code != "" {
		return code
	}
	if code := strings.TrimSpace(gjson.GetBytes(body, "response.error.code").String()); code != "" {
		return code
	}

	inner := strings.TrimSpace(gjson.GetBytes(body, "error.message").String())
	if !strings.HasPrefix(inner, "{") {
		return ""
	}

	if code := strings.TrimSpace(gjson.Get(inner, "error.code").String()); code != "" {
		return code
	}

	if lastBrace := strings.LastIndex(inner, "}"); lastBrace >= 0 {
		if code := strings.TrimSpace(gjson.Get(inner[:lastBrace+1], "error.code").String()); code != "" {
			return code
		}
	}

	return ""
}
