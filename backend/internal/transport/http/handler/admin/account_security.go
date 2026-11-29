package admin

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/response"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"
	"github.com/gin-gonic/gin"
)

var delegatedAccountEndpointCredentialKeys = []string{
	"base_url",
	"api_base_urls",
	service.CPAManagementURLCredentialKey,
}

var delegatedAccountEndpointExtraKeys = []string{
	"custom_base_url_enabled",
	"custom_base_url",
}

func delegatedAdmin(c *gin.Context) bool {
	role, ok := middleware.GetUserRoleFromContext(c)
	return ok && role != service.RoleAdmin
}

func jsonValuesEqual(left, right any) bool {
	leftJSON, leftErr := json.Marshal(left)
	rightJSON, rightErr := json.Marshal(right)
	return leftErr == nil && rightErr == nil && bytes.Equal(leftJSON, rightJSON)
}

func accountEndpointPatchChanges(account *service.Account, credentials, extra map[string]any) bool {
	if account == nil {
		return true
	}
	for _, key := range delegatedAccountEndpointCredentialKeys {
		incoming, present := credentials[key]
		if !present {
			continue
		}
		if key == "base_url" || key == service.CPAManagementURLCredentialKey {
			incomingString, ok := incoming.(string)
			if !ok || strings.TrimSpace(incomingString) != strings.TrimSpace(account.GetCredential(key)) {
				return true
			}
			continue
		}
		var existing any
		if account.Credentials != nil {
			existing = account.Credentials[key]
		}
		if !jsonValuesEqual(incoming, existing) {
			return true
		}
	}
	for _, key := range delegatedAccountEndpointExtraKeys {
		incoming, present := extra[key]
		if !present {
			continue
		}
		var existing any
		if account.Extra != nil {
			existing = account.Extra[key]
		}
		if !jsonValuesEqual(incoming, existing) {
			return true
		}
	}
	return false
}

func accountEndpointPatchHasAny(credentials, extra map[string]any) bool {
	for _, key := range delegatedAccountEndpointCredentialKeys {
		if _, present := credentials[key]; present {
			return true
		}
	}
	for _, key := range delegatedAccountEndpointExtraKeys {
		if _, present := extra[key]; present {
			return true
		}
	}
	return false
}

func rejectDelegatedAccountEndpointChange(c *gin.Context, account *service.Account, credentials, extra map[string]any) bool {
	if !delegatedAdmin(c) || !accountEndpointPatchChanges(account, credentials, extra) {
		return false
	}
	response.Forbidden(c, "Full administrator session required to change an account upstream endpoint")
	return true
}

func rejectDelegatedAccountEndpointPatch(c *gin.Context, credentials, extra map[string]any) bool {
	if !delegatedAdmin(c) || !accountEndpointPatchHasAny(credentials, extra) {
		return false
	}
	response.Forbidden(c, "Full administrator session required to change an account upstream endpoint")
	return true
}
