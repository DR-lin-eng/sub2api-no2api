package gemini

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	vertexupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/vertex"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/geminicache"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/geminicli"
)

// vertexCachedContentHost validates the configured location and maps it with vertexAPIHost.
func vertexCachedContentHost(location string) (string, error) {
	if location == "" {
		location = domain.VertexDefaultLocation
	}
	if !vertexupstream.VertexLocationPattern.MatchString(location) {
		return "", fmt.Errorf("invalid vertex location: %s", location)
	}
	return domain.VertexAPIHost(location), nil
}

// cachedContentEndpoints returns the collection URL and model resource name.
func (s *GeminiMessagesCompatService) cachedContentEndpoints(account *domain.Account, upstreamModel string) (string, string, error) {
	if account.Type == domain.AccountTypeServiceAccount {
		projectID := strings.TrimSpace(account.VertexProjectID())
		location := account.VertexLocation(upstreamModel)
		host, err := vertexCachedContentHost(location)
		if err != nil {
			return "", "", err
		}
		parent := fmt.Sprintf("projects/%s/locations/%s", url.PathEscape(projectID), url.PathEscape(location))
		return "https://" + host + "/v1/" + parent + "/cachedContents", parent + "/publishers/google/models/" + upstreamModel, nil
	}
	base, err := s.ValidateUpstreamBaseURL(account.GetGeminiBaseURL(geminicli.AIStudioBaseURL))
	if err != nil {
		return "", "", err
	}
	return strings.TrimRight(base, "/") + "/v1beta/cachedContents", "models/" + upstreamModel, nil
}

func (s *GeminiMessagesCompatService) cachedContentResourceURL(account *domain.Account, upstreamName string) (string, error) {
	if account.Type == domain.AccountTypeServiceAccount {
		location, ok := geminicache.VertexUpstreamLocation(upstreamName)
		if !ok {
			return "", errors.New("invalid vertex cached content name")
		}
		host, err := vertexCachedContentHost(location)
		if err != nil {
			return "", err
		}
		return "https://" + host + "/v1/" + upstreamName, nil
	}
	if !geminicache.IsAIStudioUpstreamName(upstreamName) {
		return "", errors.New("invalid cached content name")
	}
	base, err := s.ValidateUpstreamBaseURL(account.GetGeminiBaseURL(geminicli.AIStudioBaseURL))
	if err != nil {
		return "", err
	}
	return strings.TrimRight(base, "/") + "/v1beta/" + upstreamName, nil
}

func (s *GeminiMessagesCompatService) createCachedContentUpstream(ctx context.Context, account *domain.Account, upstreamModel string, req *geminicache.CreateRequest, publicID string, ttl time.Duration) (int, []byte, error) {
	collectionURL, modelResource, err := s.cachedContentEndpoints(account, upstreamModel)
	if err != nil {
		return 0, nil, err
	}
	body, err := req.UpstreamBody(modelResource, publicID, ttl)
	if err != nil {
		return 0, nil, err
	}
	return s.doCachedContentUpstream(ctx, account, http.MethodPost, collectionURL, body)
}

func (s *GeminiMessagesCompatService) patchCachedContentUpstream(ctx context.Context, account *domain.Account, upstreamName string, ttl time.Duration) (int, []byte, error) {
	resourceURL, err := s.cachedContentResourceURL(account, upstreamName)
	if err != nil {
		return 0, nil, err
	}
	body, err := json.Marshal(map[string]string{"ttl": geminicache.FormatTTL(ttl)})
	if err != nil {
		return 0, nil, err
	}
	return s.doCachedContentUpstream(ctx, account, http.MethodPatch, resourceURL+"?updateMask=ttl", body)
}

func (s *GeminiMessagesCompatService) deleteCachedContentUpstream(ctx context.Context, account *domain.Account, upstreamName string) (int, []byte, error) {
	resourceURL, err := s.cachedContentResourceURL(account, upstreamName)
	if err != nil {
		return 0, nil, err
	}
	return s.doCachedContentUpstream(ctx, account, http.MethodDelete, resourceURL, nil)
}

func (s *GeminiMessagesCompatService) doCachedContentUpstream(ctx context.Context, account *domain.Account, method, target string, body []byte) (int, []byte, error) {
	if s == nil || s.httpUpstream == nil {
		return 0, nil, errors.New("gemini upstream not configured")
	}
	ctx, cancel := context.WithTimeout(ctx, domain.GeminiCachedContentUpstreamTimeout)
	defer cancel()
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(accounttransport.WithAccountEgressContext(ctx, account, s.cfg), method, target, reader)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if account.Type == domain.AccountTypeServiceAccount {
		if s.tokenProvider == nil {
			return 0, nil, errors.New("gemini token provider not configured")
		}
		token, err := s.tokenProvider.GetAccessToken(ctx, account)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
	} else {
		apiKey := strings.TrimSpace(account.GetCredential("api_key"))
		if apiKey == "" {
			return 0, nil, errors.New("gemini api_key not configured")
		}
		req.Header.Set("x-goog-api-key", apiKey)
	}
	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}
	resp, err := s.httpUpstream.Do(req, proxyURL, account.ID, account.Concurrency)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, domain.GeminiCachedContentResponseMaxBytes+1))
	if err != nil {
		return 0, nil, err
	}
	if len(respBody) > domain.GeminiCachedContentResponseMaxBytes {
		return 0, nil, errors.New("gemini cachedContents upstream response too large")
	}
	return resp.StatusCode, respBody, nil
}

// boundCacheGatewayFailoverError keeps a bound cache request on its account.
// A third-party gateway's 429/5xx reflects the upstream pool, so the local
// account is neither rate limited nor unscheduled; pool-mode accounts retry
// the same account per their configured retry statuses.
func boundCacheGatewayFailoverError(account *domain.Account, statusCode int, respBody []byte) *domain.UpstreamFailoverError {
	retryable := account.IsPoolMode() && account.IsPoolModeRetryableStatus(statusCode)
	failoverErr := &domain.UpstreamFailoverError{
		StatusCode:             statusCode,
		ResponseBody:           respBody,
		RetryableOnSameAccount: retryable,
		Scope:                  domain.GatewayFailureScopeRequest,
	}
	return failoverErr
}
