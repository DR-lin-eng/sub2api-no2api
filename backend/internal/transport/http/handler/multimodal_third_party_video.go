package handler

import (
	"errors"
	"mime"
	"slices"
	"strings"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const thirdPartyVideoGenerationKey = "third_party_video_generation"

type videoClient struct {
	ark, videos, thirdPartyOnly bool
	firstFrame                  bool
}

func videoClientForRequest(c *gin.Context) videoClient {
	return videoClient{
		ark:            gatewaycore.IsMultimodalArkNativeTask(c),
		videos:         c.GetBool(gatewaycore.MultimodalVideosClientKey),
		thirdPartyOnly: c.GetBool(thirdPartyVideoGenerationKey),
	}
}

func (v videoClient) capabilities(op mediaprotocol.Operation) (domain.OpenAIEndpointCapability, domain.OpenAIEndpointCapability) {
	if op == mediaprotocol.VideoGenerate {
		switch {
		case v.thirdPartyOnly:
			return domain.OpenAIEndpointCapabilityThirdPartyVideo, ""
		case v.ark:
			return domain.OpenAIEndpointCapabilityArkVideoGeneration, domain.OpenAIEndpointCapabilityThirdPartyVideo
		case v.videos:
			return domain.OpenAIEndpointCapabilityThirdPartyVideo, domain.OpenAIEndpointCapabilityArkVideoGeneration
		}
	}
	return multimodalMediaRequiredCapability(op), ""
}

func (v videoClient) allowsFallback(source string) bool {
	return source == "multimodal" || (v.ark && source == domain.ThirdPartyVideoProtocol)
}

func arkTaskImageURLs(body []byte) []string {
	var images []string
	gjson.GetBytes(body, "content").ForEach(func(_, item gjson.Result) bool {
		if item.Get("type").Str == "image_url" {
			images = append(images, item.Get("image_url.url").Str)
		}
		return true
	})
	return images
}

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

func (h *OpenAIGatewayHandler) prepareVideoSubmission(c *gin.Context, account *domain.Account, client videoClient, info grokupstream.GrokMediaRequestInfo, body []byte) ([]byte, error) {
	if typ, _, _ := mime.ParseMediaType(c.GetHeader("Content-Type")); typ != "" && typ != "application/json" {
		return nil, errors.New("video generation requires application/json")
	}
	if client.videos && account.IsArkMediaAccount() {
		if strings.TrimSpace(c.GetHeader("Idempotency-Key")) != "" {
			return nil, errors.New("Idempotency-Key is not supported by Ark video tasks")
		}
		// Validate limits before translating images to Ark reference roles.
		if !gjson.GetBytes(body, "duration").Exists() {
			var err error
			body, err = sjson.SetBytes(body, "duration", domain.VideoBillingDefaultDurationSeconds)
			if err != nil {
				return nil, err
			}
		}
		if err := h.ValidateCustomModelVideoRequest(c.Request.Context(), info.Model, body); err != nil {
			return nil, err
		}
		return mediaprotocol.VideoInputToArk(body, client.firstFrame)
	}
	mapped := account.GetMappedModel(info.Model)
	var err error
	switch {
	case client.ark:
		body, err = mediaprotocol.ArkToVideoInput(body, mapped)
	case !client.videos && !client.thirdPartyOnly:
		body, err = mediaprotocol.NormalizeVideoInput(body)
	}
	if err != nil {
		return nil, err
	}
	body, err = mediaprotocol.PricedVideoInput(body, mapped)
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
