package gemini

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	vertex "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/vertex"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/geminicli"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

func IsGeminiInteractionsSupportedAccount(account *domain.Account) bool {
	if account == nil || account.Platform != domain.PlatformGemini {
		return false
	}
	switch account.Type {
	case domain.AccountTypeAPIKey, domain.AccountTypeServiceAccount:
		return true
	case domain.AccountTypeOAuth:
		return strings.TrimSpace(account.GetCredential("project_id")) == ""
	default:
		return false
	}
}

func (s *GeminiMessagesCompatService) ForwardInteractions(ctx context.Context, c *gin.Context, account *domain.Account, model string, stream bool, body []byte) (*domain.ForwardResult, string, error) {
	if !IsGeminiInteractionsSupportedAccount(account) {
		return nil, "", s.writeGoogleError(c, http.StatusBadRequest, "Interactions API requires a Gemini AI Studio or Vertex account")
	}
	var id string
	result, err := s.forwardGemini(ctx, c, account, model, "interactions", stream, body, &id)
	return result, id, err
}

func vertexInteractionAPIKey(account *domain.Account) bool {
	return account.Type == domain.AccountTypeServiceAccount && strings.EqualFold(strings.TrimSpace(account.GetCredential("auth_mode")), "apikey")
}
func buildVertexGeminiInteractionsURL(account *domain.Account, model string) (string, error) {
	if vertexInteractionAPIKey(account) && account.VertexProjectID() == "" {
		return fmt.Sprintf("https://%s/v1/interactions", domain.VertexGlobalHost), nil
	}
	projectID := strings.TrimSpace(account.VertexProjectID())
	if projectID == "" || projectID == "." || projectID == ".." {
		return "", errors.New("vertex project_id is required")
	}
	location := strings.TrimSpace(gatewayprotocol.VertexGeminiRequestLocation(account, model, ""))
	if location == "" {
		location = domain.VertexDefaultLocation
	}
	if !vertex.VertexLocationPattern.MatchString(location) {
		return "", fmt.Errorf("invalid vertex location: %s", location)
	}
	host := domain.VertexAPIHost(location)
	return fmt.Sprintf(
		"https://%s/v1/projects/%s/locations/%s/interactions",
		host,
		url.PathEscape(projectID),
		url.PathEscape(location),
	), nil
}

func (s *GeminiMessagesCompatService) interactionRequestBuilder(account *domain.Account, model string, body []byte) (func(context.Context) (*http.Request, string, error), error) {
	if !IsSafeGeminiModelPathSegment(model) {
		return nil, errors.New("invalid mapped Gemini model")
	}
	if gjson.GetBytes(body, "model").Str != model {
		patched, err := sjson.SetBytes(body, "model", model)
		if err != nil {
			return nil, errors.New("invalid Interactions request")
		}
		body = patched
	}
	return func(ctx context.Context) (*http.Request, string, error) {
		var endpoint string
		var err error
		if account.Type == domain.AccountTypeServiceAccount {
			endpoint, err = buildVertexGeminiInteractionsURL(account, model)
		} else {
			endpoint, err = s.ValidateUpstreamBaseURL(account.GetGeminiBaseURL(geminicli.AIStudioBaseURL))
			endpoint = strings.TrimRight(endpoint, "/") + "/v1beta/interactions"
		}
		if err != nil {
			return nil, "", err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
		if err != nil {
			return nil, "", err
		}
		req.Header.Set("Content-Type", "application/json")
		if account.Type == domain.AccountTypeAPIKey || vertexInteractionAPIKey(account) {
			key := strings.TrimSpace(account.GetCredential("api_key"))
			if key == "" {
				return nil, "", errors.New("gemini api_key not configured")
			}
			req.Header.Set("x-goog-api-key", key)
		} else {
			if s.tokenProvider == nil {
				return nil, "", errors.New("gemini token provider not configured")
			}
			token, err := s.tokenProvider.GetAccessToken(ctx, account)
			if err != nil {
				return nil, "", err
			}
			req.Header.Set("Authorization", "Bearer "+token)
		}
		return req, "x-request-id", nil
	}, nil
}
