//go:build unit

package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestVideoBridgeCapabilities(t *testing.T) {
	const (
		ark     = domain.OpenAIEndpointCapabilityArkVideoGeneration
		videos  = domain.OpenAIEndpointCapabilityThirdPartyVideo
		generic = domain.OpenAIEndpointCapabilityMultimodalMediaGeneration
	)
	for _, tc := range []struct {
		name            string
		client          videoClient
		op              mediaprotocol.Operation
		first, fallback domain.OpenAIEndpointCapability
	}{
		{"ark", videoClient{ark: true}, mediaprotocol.VideoGenerate, ark, videos},
		{"videos", videoClient{videos: true}, mediaprotocol.VideoGenerate, videos, ark},
		{"pinned", videoClient{thirdPartyOnly: true}, mediaprotocol.VideoGenerate, videos, ""},
		{"generic", videoClient{}, mediaprotocol.VideoGenerate, generic, ""},
		{"owner status", videoClient{ark: true}, mediaprotocol.VideoStatus, "", ""},
		{"owner cancel", videoClient{ark: true}, mediaprotocol.VideoCancel, "", ""},
		{"owner content", videoClient{}, mediaprotocol.VideoContent, "", ""},
		{"images", videoClient{}, mediaprotocol.ImageGenerate, domain.OpenAIEndpointCapabilityMultimodalImages, ""},
		{"edits", videoClient{}, mediaprotocol.VideoEdit, generic, ""},
		{"extensions", videoClient{}, mediaprotocol.VideoExtend, generic, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			first, fallback := tc.client.capabilities(tc.op)
			require.Equal(t, tc.first, first)
			require.Equal(t, tc.fallback, fallback)
		})
	}
	arkClient, videosClient := videoClient{ark: true}, videoClient{videos: true}
	require.True(t, arkClient.allowsFallback(domain.ThirdPartyVideoProtocol))
	require.False(t, videosClient.allowsFallback(domain.ThirdPartyVideoProtocol))
	for _, client := range []videoClient{arkClient, videosClient} {
		require.True(t, client.allowsFallback("multimodal"))
		for _, pinned := range []string{"grok", "agnes", "other"} {
			require.False(t, client.allowsFallback(pinned))
		}
	}
}

func TestVideoBridgeModerationAndQuote(t *testing.T) {
	const release = "doubao-seedance-2-6-261215"
	const image = "https://ref.example/image"
	h := &OpenAIGatewayHandler{}
	account := &domain.Account{ID: 99, Platform: domain.PlatformMultimodal, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{
		"media_protocol": mediaprotocol.ThirdPartyVideo, "model_mapping": map[string]any{"movie": release},
	}}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v3/contents/generations/tasks", nil)
	c.Request.Header.Set("Content-Type", "application/json; charset=UTF-8")
	gatewaycore.MarkMultimodalArkNativeTask(c)
	body, err := gatewaycore.NormalizeArkNativeVideoTaskRequest([]byte(`{"model":"movie","duration":24,"content":[
		{"type":"text","text":"one"},{"type":"image_url","role":"reference_image","image_url":{"url":"https://ref.example/image"}},
		{"type":"video_url","role":"reference_video","video_url":{"url":"https://ref.example/video"}},{"type":"text","text":"two"}]}`))
	require.NoError(t, err)
	info := grokupstream.ParseGrokMediaRequest("application/json", body)
	info.InputImageURLs = arkTaskImageURLs(body)
	require.JSONEq(t, `{"prompt":"one\ntwo","images":[{"image_url":"https://ref.example/image"}]}`, string(info.ModerationBody()))
	prepared, err := h.prepareVideoSubmission(c, account, videoClientForRequest(c), info, body)
	require.NoError(t, err)
	require.Equal(t, image, gjson.GetBytes(prepared, "images.0").Str)
	require.Equal(t, "one\ntwo", gjson.GetBytes(prepared, "prompt").Str)
	quote, err := gatewaycore.NewVideoBalanceHoldRequest(nil, account, grokupstream.ParseGrokMediaRequest("application/json", prepared), prepared)
	require.NoError(t, err)
	require.Equal(t, 24, quote.DurationSeconds)
	require.Equal(t, "720p", quote.Resolution)
	require.Equal(t, "movie", quote.Model)
	require.Equal(t, release, quote.SeedanceModel)
	require.True(t, quote.ThirdPartyVideo)
	require.True(t, quote.VideoHasInput)
	info.InputImageURLs = nil
	_, err = h.prepareVideoSubmission(c, account, videoClientForRequest(c), info, body)
	require.ErrorContains(t, err, "ambiguous")
}

func TestVideoBridgeVideosBeforeArkAdmission(t *testing.T) {
	h := &OpenAIGatewayHandler{}
	account := &domain.Account{ID: 99, Platform: domain.PlatformMultimodal, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{
		"media_protocol": "ark", "model_mapping": map[string]any{"movie": "doubao-seedance-2-6-261215"},
	}}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", nil)
	c.Set(gatewaycore.MultimodalVideosClientKey, true)
	client := videoClientForRequest(c)
	body, first, err := mediaprotocol.NormalizeVideosClientInput([]byte(`{"model":"movie","prompt":"sea","first_frame":"https://ref.example/a","size":"1280x720","stream":true}`))
	require.NoError(t, err)
	require.True(t, first)
	client.firstFrame = first
	info := grokupstream.ParseGrokMediaRequest("application/json", body)
	out, err := h.prepareVideoSubmission(c, account, client, info, body)
	require.NoError(t, err)
	require.JSONEq(t, `{"model":"movie","prompt":"sea","images":["https://ref.example/a"],"duration":8,"aspect_ratio":"16:9","resolution":"720p","stream":true}`, string(out))
	c.Request.Header.Set("Idempotency-Key", "order")
	_, err = h.prepareVideoSubmission(c, account, client, info, body)
	require.ErrorContains(t, err, "Idempotency-Key")
}
