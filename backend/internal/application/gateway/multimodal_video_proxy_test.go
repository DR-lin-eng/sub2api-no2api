//go:build unit

package gateway

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGeneratedVideoProxyPublicDestinations(t *testing.T) {
	cfg := &config.Config{}
	cfg.Security.URLAllowlist.AllowPrivateHosts = true
	svc := &OpenAIGatewayService{cfg: cfg}
	for _, target := range []string{
		"http://cdn.example/out", "https://user:pw@cdn.example/", "file:///etc/file", "https://localhost/test",
		"https://[::1]/", "https://10.0.0.2/file", "https://169.254.169.254/file", "https://100.64.0.1/file",
		"https://cdn.example/file#token", "https://cdn.example:99999/file",
	} {
		t.Run(target, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest("GET", "/v1/videos/id/content", nil)
			calls := 0
			svc.httpUpstream = videoProviderHTTP{serve: func(req *http.Request) (*http.Response, error) {
				calls++
				require.True(t, accounttransport.HTTPUpstreamPublicDestination(req.Context()))
				r := videoHTTPResponse(302, "text/html", "")
				r.Header.Set("Location", target)
				return r, nil
			}}
			err := svc.proxyGeneratedVideo(t.Context(), c, fixtureVideoProvider(), target)
			require.ErrorIs(t, err, errVideoArtifact)
			require.Zero(t, calls)
			err = svc.proxyGeneratedVideo(t.Context(), c, fixtureVideoProvider(), "https://cdn.example/start?secret=x")
			require.ErrorIs(t, err, errVideoArtifact)
			require.Equal(t, 1, calls)
			require.Empty(t, w.Body.String())
			require.Empty(t, w.Header().Get("Location"))
		})
	}
}

func TestGeneratedVideoContentFiltering(t *testing.T) {
	for _, tc := range []struct {
		name             string
		code             int
		mime, body, span string
		length           int64
		ok               bool
	}{
		{"mp4", 200, "video/mp4", "clip", "", 4, true},
		{"webm", 200, "video/webm; charset=binary", "clip", "", -1, true},
		{"octet", 200, "application/octet-stream", "clip", "", -1, true},
		{"416", 416, "text/html", "upstream-error", "bytes */16", -1, true},
		{"non-video", 200, "text/html", "<html>", "", -1, false},
		{"html-as-video", 200, "video/mp4", "<!doctype html>", "", -1, false},
		{"error-page", 502, "video/mp4", "secret", "", -1, false},
		{"oversized", 200, "video/mp4", "clip", "", generatedVideoMaxBytes + 1, false},
		{"oversized-range", 206, "video/mp4", "clip", "bytes 0-3/1000000000", 4, false},
		{"invalid-range", 206, "video/mp4", "clip", "bytes 0-5/16", 4, false},
		{"empty-response", 200, "video/mp4", "", "", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			r := videoHTTPResponse(tc.code, tc.mime, tc.body)
			r.Header.Set("Content-Range", tc.span)
			r.Header.Set("Set-Cookie", "upstream")
			r.ContentLength = tc.length
			err := writeGeneratedVideo(c, r, "bytes=0-3")
			require.Empty(t, w.Header().Get("Set-Cookie"))
			if tc.ok {
				require.NoError(t, err)
				require.Equal(t, tc.code, w.Code)
				if tc.code == 416 {
					require.Empty(t, w.Body.String())
				} else {
					require.Equal(t, "clip", w.Body.String())
				}
			} else {
				require.Error(t, err)
				require.Empty(t, w.Body.String())
			}
		})
	}
	for _, v := range []string{"bytes=0-", "bytes=-5", "bytes=5-7"} {
		require.True(t, validVideoRange(v))
	}
	for _, v := range []string{"bytes=0-1,3-4", "bytes=-", "bytes=2-1", "bytes=3--1", "bytes=-0", "items=1-2", "bytes=18446744073709551616-"} {
		require.False(t, validVideoRange(v))
	}
}

func TestThirdPartyVideoRecoverUnknownSubmission(t *testing.T) {
	for _, mode := range []string{"transport", "bad-body", "5xx", "duplicate", "duplicate-owned", "unrecoverable"} {
		t.Run(mode, func(t *testing.T) {
			account := fixtureVideoProvider()
			group := domain.Group{ID: 3, Platform: domain.PlatformMultimodal}
			key := &domain.APIKey{ID: 7, UserID: 42, GroupID: &group.ID, Group: &group}
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Set("api_key", key)
			c.Request = httptest.NewRequest("POST", "/v1/videos", nil)
			var businessID string
			posts, gets := 0, 0
			port := videoProviderHTTP{serve: func(req *http.Request) (*http.Response, error) {
				require.Equal(t, "Bearer provider-secret", req.Header.Get("Authorization"))
				switch req.Method {
				case "POST":
					posts++
					body, err := io.ReadAll(req.Body)
					require.NoError(t, err)
					businessID = gjson.GetBytes(body, "client_request_id").Str
					require.NotEmpty(t, businessID)
					switch mode {
					case "transport":
						return nil, errors.New("timeout")
					case "bad-body":
						return videoHTTPResponse(200, "application/json", "{}"), nil
					case "duplicate", "duplicate-owned":
						return videoHTTPResponse(409, "application/json", `{"detail":"secret"}`), nil
					default:
						return videoHTTPResponse(502, "text/html", "error"), nil
					}
				case "GET":
					gets++
					require.Equal(t, "/prefix/v1/tasks/by-client-request-id", req.URL.Path)
					require.Equal(t, businessID, req.URL.Query().Get("client_request_id"))
					if mode == "unrecoverable" {
						return videoHTTPResponse(404, "application/json", "{}"), nil
					}
					return videoHTTPResponse(200, "application/json", `{"task_type":"video","task_id":"recovered","status":"processing"}`), nil
				}
				return nil, fmt.Errorf("unexpected method %s", req.Method)
			}}
			svc := &OpenAIGatewayService{cfg: &config.Config{}, cache: &reproGatewayCache{}, httpUpstream: port}
			driver, err := mediaprotocol.Select(mediaprotocol.ThirdPartyVideo)
			require.NoError(t, err)
			previous, err := mediaprotocol.PublicTaskID(driver, account.ID, "recovered")
			require.NoError(t, err)
			if mode == "duplicate-owned" {
				require.NoError(t, svc.BindMultimodalMediaVideoRequestAccount(t.Context(), key.GroupID, previous, key.UserID, key.ID, account.ID))
			}
			result, err := svc.ForwardMultimodalMedia(t.Context(), c, account, mediaprotocol.VideoGenerate, "", []byte(`{"model":"movie","resolution":"720p","duration":8,"prompt":"a"}`), "application/json", nil)
			require.Equal(t, 1, posts)
			if mode == "duplicate" || mode == "duplicate-owned" {
				require.Error(t, err)
				require.Equal(t, 1, gets)
				require.Equal(t, 409, w.Code)
				require.NotContains(t, w.Body.String(), "secret")
				if mode == "duplicate-owned" {
					require.Equal(t, "/v1/videos/"+previous, w.Header().Get("Location"))
				} else {
					require.Empty(t, w.Header().Get("Location"))
				}
				return
			}
			require.Equal(t, 1, gets)
			if mode == "unrecoverable" {
				require.Error(t, err)
				require.Empty(t, w.Body.String())
				var retry *domain.UpstreamFailoverError
				require.False(t, errors.As(err, &retry))
				return
			}
			require.NoError(t, err)
			require.Contains(t, result.ResponseID, "recovered")
			id, err := svc.ResolveMultimodalMediaVideoRequestAccount(t.Context(), key.GroupID, result.ResponseID, 42, 7)
			require.NoError(t, err)
			require.Equal(t, int64(99), id)
		})
	}
}

func TestThirdPartyVideoFailureReleasesHold(t *testing.T) {
	repo := newReproVideoBillingRepo()
	hold := reproExpiredHold(repo, "failed", 1)
	driver, err := mediaprotocol.Select(mediaprotocol.ThirdPartyVideo)
	require.NoError(t, err)
	id, err := mediaprotocol.PublicTaskID(driver, 99, "failed")
	require.NoError(t, err)
	hold.UpstreamRequestID = id
	svc := &OpenAIGatewayService{cfg: &config.Config{}, usageBillingRepo: repo, httpUpstream: videoProviderHTTP{serve: func(req *http.Request) (*http.Response, error) {
		return videoHTTPResponse(200, "application/json", `{"id":"failed","status":"cancelled","error":"https://leak.example/?secret"}`), nil
	}}}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/v1/videos/"+id, nil)
	c.Set("api_key", &domain.APIKey{ID: 7, UserID: 42})
	_, err = svc.ForwardMultimodalMedia(context.Background(), c, fixtureVideoProvider(), mediaprotocol.VideoStatus, id, nil, "", nil)
	require.NoError(t, err)
	require.Equal(t, "failed", gjson.Get(w.Body.String(), "status").Str)
	require.NotContains(t, w.Body.String(), "leak")
	require.Equal(t, appbilling.BalanceHoldStatusReleased, hold.Status)
	require.Len(t, repo.releaseCalls, 1)
	require.Empty(t, repo.captureCalls)
}
