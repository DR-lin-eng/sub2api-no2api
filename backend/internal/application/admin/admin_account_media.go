package admin

import (
	"maps"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
)

// Validate the effective credentials (including a retained secret on edit)
// without changing the implicit relay behavior of existing accounts.
func validateMediaAccount(account *domain.Account) error {
	if !account.IsMultimodal() {
		return nil
	}
	raw, present := account.Credentials["media_protocol"]
	if !present {
		return nil
	}
	name, ok := raw.(string)
	driver, err := mediaprotocol.Select(name)
	if !ok || err != nil {
		return infraerrors.BadRequest("INVALID_MEDIA_PROTOCOL", "media_protocol must be relay or ark")
	}
	if driver == nil {
		return nil
	}
	key, _ := account.Credentials["api_key"].(string)
	if account.Type != domain.AccountTypeAPIKey || strings.TrimSpace(key) == "" {
		return infraerrors.BadRequest("ARK_REQUIRES_API_KEY", "Ark requires an API key")
	}
	if _, err := driver.URL(account.GetMultimodalBaseURL(), mediaprotocol.VideoGenerate, ""); err != nil {
		return infraerrors.BadRequest("INVALID_ARK_ENDPOINT", "Invalid Ark base URL. Use the provider root or /api/v3")
	}
	return nil
}

func validateBulkMediaCredentials(account *domain.Account, patch map[string]any) error {
	if !account.IsMultimodal() || len(patch) == 0 {
		return nil
	}
	if _, changed := patch["media_protocol"]; !changed && !account.IsArkMediaAccount() {
		return nil
	}
	merged := make(map[string]any, len(account.Credentials)+len(patch))
	maps.Copy(merged, account.Credentials)
	maps.Copy(merged, patch)
	return validateMediaAccount(&domain.Account{Platform: account.Platform, Type: account.Type, Credentials: merged})
}
