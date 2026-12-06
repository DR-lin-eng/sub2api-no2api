package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	VertexDefaultLocation         = "us-central1"
	VertexDefaultTokenURL         = "https://oauth2.googleapis.com/token"
	VertexCloudPlatformScope      = "https://www.googleapis.com/auth/cloud-platform"
	VertexServiceAccountCacheSkew = 5 * time.Minute
	VertexLockWaitTime            = 200 * time.Millisecond
	VertexAnthropicVersion        = "vertex-2023-10-16"
)

// vertexServiceAccountTokenURL 是换取 SA access token 的端点，测试中替换为本地服务。
var VertexServiceAccountTokenURL = VertexDefaultTokenURL

type VertexServiceAccountKey struct {
	Type         string `json:"type"`
	ProjectID    string `json:"project_id"`
	PrivateKeyID string `json:"private_key_id"`
	PrivateKey   string `json:"private_key"`
	ClientEmail  string `json:"client_email"`
	TokenURI     string `json:"token_uri"`
}

func (a *Account) IsVertexServiceAccount() bool {
	return a != nil && a.Type == AccountTypeServiceAccount
}

func (a *Account) VertexProjectID() string {
	if a == nil {
		return ""
	}
	if v := strings.TrimSpace(a.GetCredential("project_id")); v != "" {
		return v
	}
	key, err := ParseVertexServiceAccountKey(a)
	if err == nil {
		return strings.TrimSpace(key.ProjectID)
	}
	return ""
}

// VertexLocation returns the request location of a model: an explicit
// vertex_model_locations entry wins; otherwise the account location, where a
// Gemini account on a multi-region (us/eu) sends models that do not support
// it to global (see vertexModelLocations).
func (a *Account) VertexLocation(model string) string {
	if a == nil {
		return VertexDefaultLocation
	}
	if model != "" && a.Credentials != nil {
		if raw, ok := a.Credentials["vertex_model_locations"].(map[string]any); ok {
			if loc, ok := raw[model].(string); ok && strings.TrimSpace(loc) != "" {
				return strings.TrimSpace(loc)
			}
		}
	}
	location := a.vertexAccountLocation()
	if a.Platform != PlatformGemini {
		return location
	}
	return resolveVertexModelLocation(location, model)
}

// vertexAccountLocation returns the configured account location.
func (a *Account) vertexAccountLocation() string {
	if v := strings.TrimSpace(a.GetCredential("location")); v != "" {
		return v
	}
	if v := strings.TrimSpace(a.GetCredential("vertex_location")); v != "" {
		return v
	}
	return VertexDefaultLocation
}

func ParseVertexServiceAccountKey(account *Account) (*VertexServiceAccountKey, error) {
	if account == nil || account.Credentials == nil {
		return nil, errors.New("service account credentials not configured")
	}

	if raw := strings.TrimSpace(account.GetCredential("service_account_json")); raw != "" {
		return parseVertexServiceAccountJSON([]byte(raw))
	}
	if raw := strings.TrimSpace(account.GetCredential("service_account")); raw != "" {
		return parseVertexServiceAccountJSON([]byte(raw))
	}
	if nested, ok := account.Credentials["service_account_json"].(map[string]any); ok {
		b, _ := json.Marshal(nested)
		return parseVertexServiceAccountJSON(b)
	}
	if nested, ok := account.Credentials["service_account"].(map[string]any); ok {
		b, _ := json.Marshal(nested)
		return parseVertexServiceAccountJSON(b)
	}
	return nil, errors.New("service_account_json not found in credentials")
}

func parseVertexServiceAccountJSON(raw []byte) (*VertexServiceAccountKey, error) {
	var key VertexServiceAccountKey
	if err := json.Unmarshal(raw, &key); err != nil {
		return nil, fmt.Errorf("invalid service account json: %w", err)
	}
	if strings.TrimSpace(key.ClientEmail) == "" {
		return nil, errors.New("service account json missing client_email")
	}
	if strings.TrimSpace(key.PrivateKey) == "" {
		return nil, errors.New("service account json missing private_key")
	}
	if strings.TrimSpace(key.ProjectID) == "" {
		return nil, errors.New("service account json missing project_id")
	}
	// Always use the well-known Google token endpoint to prevent SSRF via crafted token_uri.
	key.TokenURI = VertexServiceAccountTokenURL
	return &key, nil
}
