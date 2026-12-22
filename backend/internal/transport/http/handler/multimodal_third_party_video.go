package handler

import (
	"errors"
	"mime"
	"slices"

	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const thirdPartyVideoGenerationKey = "third_party_video_generation"

// The generic video route runs moderation before scheduling. Include provider
// aliases there without changing the body forwarded to relay or Ark accounts.
func multimodalVideoModerationInfo(body []byte, info grokupstream.GrokMediaRequestInfo) grokupstream.GrokMediaRequestInfo {
	for _, field := range []string{"reference_image_urls", "image_urls", "first_frame"} {
		if gjson.GetBytes(body, field).Exists() {
			if normalized, err := mediaprotocol.NormalizeVideoInput(body); err == nil {
				return grokupstream.ParseGrokMediaRequest("application/json", normalized)
			}
			break
		}
	}
	return info
}

func (h *OpenAIGatewayHandler) prepareThirdPartyVideo(c *gin.Context, account *domain.Account, info grokupstream.GrokMediaRequestInfo, body []byte, normalized bool) ([]byte, error) {
	if typ, _, _ := mime.ParseMediaType(c.GetHeader("Content-Type")); typ != "" && typ != "application/json" {
		return nil, errors.New("video generation requires application/json")
	}
	if !normalized {
		var err error
		body, err = mediaprotocol.NormalizeVideoInput(body)
		if err != nil {
			return nil, err
		}
	}
	body, err := mediaprotocol.PricedVideoInput(body, account.GetMappedModel(info.Model))
	if err != nil {
		return nil, err
	}
	// Normalization must not select a different value for duplicate JSON fields
	// than routing and the pre-admission moderation check used.
	priced := grokupstream.ParseGrokMediaRequest("application/json", body)
	if priced.Model != info.Model || priced.Stream != info.Stream || priced.Prompt != info.Prompt ||
		!slices.Equal(priced.InputImageURLs, info.InputImageURLs) {
		return nil, errors.New("ambiguous video request fields")
	}
	if err := h.ValidateCustomModelVideoRequest(c.Request.Context(), info.Model, body); err != nil {
		return nil, err
	}
	return body, nil
}
