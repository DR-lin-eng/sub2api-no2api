//go:build unit

package gateway

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/gif"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGPTImage26ComplexityAcrossImageEndpoints(t *testing.T) {
	for _, model := range []string{"gpt-image-2.6-flare", "gpt-image-2.6-sunburst"} {
		for _, accountType := range []string{domain.AccountTypeOAuth} {
			for _, format := range []string{"generation", "json-edit", "multipart-edit"} {
				for _, complexity := range []string{"", "low", "medium", "high"} {
					t.Run(strings.Join([]string{model, accountType, format, complexity}, "/"), func(t *testing.T) {
						body := []byte(fmt.Sprintf(`{"model":%q,"prompt":"draw","quality":"medium"`, model))
						if complexity != "" {
							body = append(body, []byte(fmt.Sprintf(`,"complexity":%q`, complexity))...)
						}
						if format == "json-edit" {
							body = append(body, []byte(`,"images":[{"image_url":"data:image/png;base64,AA=="}]`)...)
						}
						body = append(body, '}')
						contentType := "application/json"
						if format == "multipart-edit" {
							var buf bytes.Buffer
							writer := multipart.NewWriter(&buf)
							for key, value := range map[string]string{"model": model, "prompt": "draw", "quality": "medium"} {
								require.NoError(t, writer.WriteField(key, value))
							}
							if complexity != "" {
								require.NoError(t, writer.WriteField("complexity", complexity))
							}
							part, err := writer.CreateFormFile("image", "input.png")
							require.NoError(t, err)
							_, err = part.Write([]byte("image-bytes"))
							require.NoError(t, err)
							require.NoError(t, writer.Close())
							body, contentType = buf.Bytes(), writer.FormDataContentType()
						}
						c, _ := newOpenAIImagesTestContext(t, body)
						c.Request.Header.Set("Content-Type", contentType)
						endpoint := "/backend-api/codex/images/generations"
						if format != "generation" {
							c.Request.URL.Path = domain.OpenAIImagesEditsEndpoint
							endpoint = "/backend-api/codex/images/edits"
						}
						upstream := &testutil.HttpUpstreamRecorder{Resp: openAIImagesJSONResponse()}
						svc := newOpenAIImagesService(upstream)
						parsed, err := svc.ParseOpenAIImagesRequest(c, body)
						require.NoError(t, err)
						account := directImagesTestAccount()
						account.Type = accountType
						result, err := forwardLegacyOpenAIImagesForTest(svc, context.Background(), c, account, body, parsed, "")
						require.NoError(t, err)
						require.Equal(t, endpoint, upstream.LastReq.URL.Path)
						require.Equal(t, model, result.UpstreamModel)
						require.Equal(t, "medium", gjson.GetBytes(upstream.LastBody, "quality").String())
						require.Equal(t, complexity, gjson.GetBytes(upstream.LastBody, "complexity").String())
						require.Equal(t, complexity != "", gjson.GetBytes(upstream.LastBody, "complexity").Exists())
						require.False(t, gjson.GetBytes(upstream.LastBody, "reasoning").Exists())
						if format != "generation" {
							require.Len(t, gjson.GetBytes(upstream.LastBody, "images").Array(), 1)
						}
					})
				}
			}
		}
	}
}

func TestGPTImage26DoesNotFallbackToResponses(t *testing.T) {
	for _, model := range []string{"gpt-image-2.6-flare", "gpt-image-2.6-sunburst"} {
		for _, status := range []int{400, 404, 405, 429} {
			t.Run(fmt.Sprintf("%s/%d", model, status), func(t *testing.T) {
				calls := 0
				upstream := &codexModelsHTTPUpstreamStub{do: func(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
					calls++
					require.Equal(t, "/backend-api/codex/images/generations", req.URL.Path)
					return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"error":{"type":"invalid_request_error","message":"unsupported image option"}}`))}, nil
				}}
				body := []byte(fmt.Sprintf(`{"model":%q,"prompt":"draw","complexity":"low"}`, model))
				c, rec := newOpenAIImagesTestContext(t, body)
				svc := newOpenAIImagesService(upstream)
				parsed, err := svc.ParseOpenAIImagesRequest(c, body)
				require.NoError(t, err)
				result, err := forwardLegacyOpenAIImagesForTest(svc, context.Background(), c, directImagesTestAccount(), body, parsed, "")
				require.Error(t, err)
				require.Nil(t, result)
				require.Equal(t, 1, calls)
				if status == 400 {
					require.Equal(t, 400, rec.Code)
				}
			})
		}
	}
}

func TestOpenAIImagesComplexityLegacyBridgeAndAPIKey(t *testing.T) {
	body := []byte(`{"model":"gpt-image-1","prompt":"draw","complexity":"low","quality":"high","custom_option":{"keep":true}}`)
	for _, apiKey := range []bool{false, true} {
		t.Run(fmt.Sprint(apiKey), func(t *testing.T) {
			c, _ := newOpenAIImagesTestContext(t, body)
			upstream := &testutil.HttpUpstreamRecorder{Resp: openAIImagesJSONResponse()}
			svc := newOpenAIImagesService(upstream)
			parsed, err := svc.ParseOpenAIImagesRequest(c, body)
			require.NoError(t, err)
			if apiKey {
				_, err = forwardLegacyOpenAIImagesForTest(svc, context.Background(), c, newOpenAIImagesAPIKeyAccount(), body, parsed, "")
				require.NoError(t, err)
				require.JSONEq(t, string(body), string(upstream.LastBody))
			} else {
				payload, target, err := BuildOpenAIImagesOAuthPayload(parsed, parsed.Model)
				require.NoError(t, err)
				require.Equal(t, appsettings.ChatgptCodexURL, target)
				require.Equal(t, "low", gjson.GetBytes(payload, "tools.0.complexity").String())
				require.False(t, gjson.GetBytes(payload, "reasoning").Exists())
			}
		})
	}
	c, _ := newOpenAIImagesTestContext(t, []byte(`{"prompt":"draw","complexity":"low"}`))
	parsed, err := newOpenAIImagesService(nil).ParseOpenAIImagesRequest(c, []byte(`{"prompt":"draw","complexity":"low"}`))
	require.NoError(t, err)
	require.Equal(t, domain.OpenAIImagesCapabilityNative, parsed.RequiredCapability)
}

func TestGPTImage26OutputFormats(t *testing.T) {
	for _, format := range []string{"gif", "svg"} {
		t.Run(format, func(t *testing.T) {
			body := []byte(fmt.Sprintf(`{"model":"gpt-image-2.6-flare","prompt":"draw","output_format":%q,"response_format":"url"}`, format))
			c, rec := newOpenAIImagesTestContext(t, body)
			encoded := "AA=="
			if format == "svg" {
				encoded = base64.StdEncoding.EncodeToString([]byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`))
			}
			response := fmt.Sprintf(`{"output_format":%q,"data":[{"b64_json":%q}],"usage":{"input_tokens":10,"output_tokens":20}}`, format, encoded)
			upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(response))}}
			svc := newOpenAIImagesService(upstream)
			parsed, err := svc.ParseOpenAIImagesRequest(c, body)
			require.NoError(t, err)
			result, err := forwardLegacyOpenAIImagesForTest(svc, context.Background(), c, directImagesTestAccount(), body, parsed, "")
			require.NoError(t, err)
			require.Equal(t, 1, result.ImageCount)
			mime := "image/gif"
			if format == "svg" {
				mime = "image/svg+xml"
			}
			require.Equal(t, "data:"+mime+";base64,"+encoded, gjson.GetBytes(rec.Body.Bytes(), "data.0.url").String())
		})
	}
	var buf bytes.Buffer
	require.NoError(t, gif.Encode(&buf, image.NewGray(image.Rect(0, 0, 64, 32)), nil))
	require.Equal(t, "64x32", detectOpenAIImageResultSize("data:image/gif;base64,"+base64.StdEncoding.EncodeToString(buf.Bytes())))
}

func TestGPTImage26NativeOptions(t *testing.T) {
	for _, options := range []string{
		`"output_format":"gif","frame_count":2,"frame_duration_ms":100`,
		`"output_format":"svg","svg":{"model":"gpt-6-astra","reasoning":{"effort":"high"},"ignored":true}`,
	} {
		body := []byte(`{"model":"gpt-image-2.6-sunburst","prompt":"draw",` + options + `}`)
		c, _ := newOpenAIImagesTestContext(t, body)
		parsed, err := newOpenAIImagesService(nil).ParseOpenAIImagesRequest(c, body)
		require.NoError(t, err)
		payload, _, err := BuildOpenAIImagesOAuthPayload(parsed, parsed.Model)
		require.NoError(t, err)
		if parsed.OutputFormat == "gif" {
			require.EqualValues(t, 2, gjson.GetBytes(payload, "frame_count").Int())
			require.EqualValues(t, 100, gjson.GetBytes(payload, "frame_duration_ms").Int())
		} else {
			require.Equal(t, "gpt-6-astra", gjson.GetBytes(payload, "svg.model").String())
			require.Equal(t, "high", gjson.GetBytes(payload, "svg.reasoning.effort").String())
			require.False(t, gjson.GetBytes(payload, "svg.ignored").Exists())
		}
		_, err = buildOpenAIImagesResponsesRequest(parsed, parsed.Model)
		require.ErrorContains(t, err, "native Images endpoint", "native options must not disappear during a legacy fallback")
		response := openAIImagesJSONResponse()
		if parsed.OutputFormat == "svg" {
			encoded := base64.StdEncoding.EncodeToString([]byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`))
			response.Body = io.NopCloser(strings.NewReader(fmt.Sprintf(`{"data":[{"b64_json":%q}]}`, encoded)))
		}
		upstream := &testutil.HttpUpstreamRecorder{Resp: response}
		_, err = newOpenAIImagesService(upstream).ForwardImages(context.Background(), c, newOpenAIImagesAPIKeyAccount(), body, parsed, "")
		require.NoError(t, err)
		require.JSONEq(t, string(body), string(upstream.LastBody), "API-key requests must retain the original options")
	}
	for _, multipartInput := range []bool{false, true} {
		t.Run(fmt.Sprintf("markup/multipart=%t", multipartInput), func(t *testing.T) {
			body := []byte(`{"model":"gpt-image-2.6-flare","prompt":"edit","complexity":"low","images":[{"image_url":"data:image/png;base64,aW1hZ2U="}],"markup":{"image_url":"data:image/png;base64,bWFya3Vw"}}`)
			contentType := "application/json"
			if multipartInput {
				var buf bytes.Buffer
				writer := multipart.NewWriter(&buf)
				for key, value := range map[string]string{"model": "gpt-image-2.6-flare", "prompt": "edit", "complexity": "low", "output_format": "gif", "frame_count": "2", "frame_duration_ms": "100", "safety_identifier": "hashed-user", "user": "legacy-user"} {
					require.NoError(t, writer.WriteField(key, value))
				}
				for _, name := range []string{"image", "markup"} {
					header := textproto.MIMEHeader{}
					header.Set("Content-Disposition", fmt.Sprintf(`form-data; name=%q; filename="input.png"`, name))
					header.Set("Content-Type", "image/png")
					part, err := writer.CreatePart(header)
					require.NoError(t, err)
					_, err = part.Write([]byte(name))
					require.NoError(t, err)
				}
				require.NoError(t, writer.Close())
				body, contentType = buf.Bytes(), writer.FormDataContentType()
			}
			c, _ := newOpenAIImagesTestContext(t, body)
			c.Request.URL.Path = domain.OpenAIImagesEditsEndpoint
			c.Request.Header.Set("Content-Type", contentType)
			parsed, err := newOpenAIImagesService(nil).ParseOpenAIImagesRequest(c, body)
			require.NoError(t, err)
			require.Equal(t, domain.OpenAIImagesCapabilityNative, parsed.RequiredCapability)
			payload, target, err := BuildOpenAIImagesOAuthPayload(parsed, parsed.Model)
			require.NoError(t, err)
			require.Equal(t, "https://chatgpt.com/backend-api/codex/images/edits", target)
			require.Equal(t, "data:image/png;base64,bWFya3Vw", gjson.GetBytes(payload, "markup.image_url").String())
			require.Equal(t, "low", gjson.GetBytes(payload, "complexity").String())
			require.Equal(t, "low", openAIImagesAttributeValues(parsed)["complexity"])
			if multipartInput {
				require.Equal(t, "hashed-user", gjson.GetBytes(payload, "safety_identifier").String())
				require.Equal(t, "legacy-user", gjson.GetBytes(payload, "user").String())
			}
			require.Len(t, gjson.GetBytes(parsed.ModerationBody(), "images").Array(), 2)
			_, err = buildOpenAIImagesResponsesRequest(parsed, parsed.Model)
			require.ErrorContains(t, err, "native Images endpoint")
		})
	}
}

func TestGPTImage26StreamedJSONEdits(t *testing.T) {
	for _, model := range []string{"gpt-image-2.6-flare", "gpt-image-2.6-sunburst"} {
		for _, disconnect := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/disconnect=%t", model, disconnect), func(t *testing.T) {
				body := []byte(fmt.Sprintf(`{"model":%q,"prompt":"edit","images":[{"image_url":"data:image/png;base64,AA=="}],"n":2,"stream":true,"response_format":"url"}`, model))
				c, rec := newOpenAIImagesTestContext(t, body)
				c.Request.URL.Path = domain.OpenAIImagesEditsEndpoint
				if disconnect {
					c.Writer = &failingOpenAIImageWriter{ResponseWriter: c.Writer, failAfter: 1}
				}
				response := `{"created":1710000000,"size":"1024x1024","output_format":"png","data":[{"b64_json":"AA=="},{"b64_json":"AQ=="}],"usage":{"input_tokens":100,"input_tokens_details":{"image_tokens":80},"output_tokens":40}}`
				upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(response))}}
				svc := newOpenAIImagesService(upstream)
				parsed, err := svc.ParseOpenAIImagesRequest(c, body)
				require.NoError(t, err)
				result, err := forwardLegacyOpenAIImagesForTest(svc, context.Background(), c, directImagesTestAccount(), body, parsed, "")
				require.NoError(t, err)
				require.Equal(t, 2, result.ImageCount)
				require.Equal(t, 40, result.Usage.ImageOutputTokens)
				require.Equal(t, 80, result.Usage.ImageInputTokens)
				require.NotNil(t, upstream.LastReq)
				if !disconnect {
					require.Equal(t, "text/event-stream", rec.Header().Get("Content-Type"))
					require.Equal(t, 2, strings.Count(rec.Body.String(), "event: image_edit.completed"))
					require.Equal(t, 1, strings.Count(rec.Body.String(), `"usage"`))
					require.Contains(t, rec.Body.String(), "data:image/png;base64,AQ==")
				}
			})
		}
	}
	for _, response := range []string{`{}`, `{"data":[]}`, `{"data":[{"b64_json":""}]}`, `{"error":{"type":"invalid_request_error","message":"bad image"}}`, `not json`} {
		t.Run(response, func(t *testing.T) {
			body := []byte(`{"model":"gpt-image-2.6-flare","prompt":"draw","stream":true}`)
			c, rec := newOpenAIImagesTestContext(t, body)
			upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(response))}}
			svc := newOpenAIImagesService(upstream)
			parsed, err := svc.ParseOpenAIImagesRequest(c, body)
			require.NoError(t, err)
			result, err := forwardLegacyOpenAIImagesForTest(svc, context.Background(), c, directImagesTestAccount(), body, parsed, "")
			require.Error(t, err)
			require.Nil(t, result)
			require.NotContains(t, rec.Body.String(), "event: image_generation.completed")
		})
	}
}

func TestGPTImage26InvalidNativeOptions(t *testing.T) {
	for _, options := range []string{
		`"frame_count":"2"`, `"frame_count":2.5`, `"frame_duration_ms":true`,
		`"svg":[]`, `"svg":{"reasoning":"high"}`,
		`"markup":[]`, `"markup":{"file_id":"file-1"}`, `"markup":{}`,
	} {
		t.Run(options, func(t *testing.T) {
			body := []byte(`{"model":"gpt-image-2.6-flare","prompt":"edit","images":[{"image_url":"data:image/png;base64,AA=="}],` + options + `}`)
			c, _ := newOpenAIImagesTestContext(t, body)
			c.Request.URL.Path = domain.OpenAIImagesEditsEndpoint
			_, err := newOpenAIImagesService(nil).ParseOpenAIImagesRequest(c, body)
			require.Error(t, err)
		})
	}
}

func TestGPTImage26BillingWithoutDynamicPricing(t *testing.T) {
	svc := appbilling.NewBillingServiceWithFallbackPrices(nil, nil)
	for _, model := range []string{"gpt-image-2.6-flare", "gpt-image-2.6-sunburst"} {
		p, err := svc.GetModelPricing(model)
		require.NoError(t, err)
		require.Equal(t, 5e-6, p.InputPricePerToken)
		require.Equal(t, 1.25e-6, p.CacheReadPricePerToken)
		require.Equal(t, 8e-6, p.ImageInputPricePerToken)
		require.Equal(t, 2e-6, p.ImageCacheReadPricePerToken)
		require.Equal(t, 30e-6, p.ImageOutputPricePerToken)
		require.Zero(t, p.OutputPricePerToken)
	}
}

func newOpenAIImagesTestContext(t *testing.T, body []byte) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, domain.OpenAIImagesGenerationsEndpoint, bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	return c, rec
}

func directImagesTestAccount() *domain.Account {
	return &domain.Account{ID: 61, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Credentials: map[string]any{"access_token": "fixture-token"}}
}
