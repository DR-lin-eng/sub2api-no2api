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
		return infraerrors.BadRequest("INVALID_MEDIA_PROTOCOL", "media_protocol must be relay, ark or third_party_video")
	}
	if driver == nil {
		return nil
	}
	key, _ := account.Credentials["api_key"].(string)
	if driver.Name() == mediaprotocol.ThirdPartyVideo {
		if !account.IsThirdPartyVideoProvider() || strings.TrimSpace(key) == "" {
			return infraerrors.BadRequest("VIDEO_PROVIDER_REQUIRES_API_KEY", "Third-party video providers require an API key")
		}
		if _, err := driver.URL(account.GetMultimodalBaseURL(), mediaprotocol.VideoGenerate, ""); err != nil {
			return infraerrors.BadRequest("INVALID_VIDEO_PROVIDER_ENDPOINT", "Use the video provider root or /v1")
		}
		return nil
	}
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
	if _, changed := patch["media_protocol"]; !changed && !account.IsArkMediaAccount() && !account.IsThirdPartyVideoProvider() {
		return nil
	}
	merged := make(map[string]any, len(account.Credentials)+len(patch))
	maps.Copy(merged, account.Credentials)
	maps.Copy(merged, patch)
	return validateMediaAccount(&domain.Account{Platform: account.Platform, Type: account.Type, Credentials: merged})
}
