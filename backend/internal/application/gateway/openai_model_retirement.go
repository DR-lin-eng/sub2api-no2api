package gateway

import (
	"encoding/json"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// openAIModelRetiredForAccounts reports retirement only when every eligible
// account that could serve the public model is retired. A valid API-key or
// explicit replacement account keeps the model visible in mixed groups.
func openAIModelRetiredForAccounts(accounts []domain.Account, modelID string) bool {
	retired := false
	for i := range accounts {
		account := &accounts[i]
		if !account.IsOpenAI() {
			continue
		}
		target := domain.ResolveOpenAIAccountUpstreamModelForRequest(account, modelID, false)
		if domain.IsRetiredOpenAISubscriptionModel(account, target) {
			retired = true
			continue
		}
		if account.IsModelSupported(modelID) {
			return false
		}
	}
	return retired
}

// Project first, then filter public slugs through the same routing chain.
// Preserve unknown entry/envelope metadata and the shared upstream body.
func filterRetiredCodexModelsBody(body []byte, account *domain.Account) ([]byte, error) {
	if account == nil || !account.IsOpenAI() || (!account.IsOAuth() && !account.IsShadow()) {
		return body, nil
	}
	envelope, entries, err := codexMappingCatalogEntries(body)
	if err != nil {
		return nil, err
	}
	filtered := make([]json.RawMessage, 0, len(entries))
	for _, raw := range entries {
		var entry struct {
			Slug string `json:"slug"`
		}
		if json.Unmarshal(raw, &entry) != nil || !openAIModelRetiredForAccounts([]domain.Account{*account}, entry.Slug) {
			filtered = append(filtered, raw)
		}
	}
	if len(filtered) == len(entries) {
		return body, nil
	}
	envelope["models"], err = json.Marshal(filtered)
	if err != nil {
		return nil, err
	}
	return json.Marshal(envelope)
}

func filterRetiredOpenAIModelIDs(accounts []domain.Account, models []string) []string {
	filtered := make([]string, 0, len(models))
	for _, model := range models {
		if !openAIModelRetiredForAccounts(accounts, model) {
			filtered = append(filtered, model)
		}
	}
	return filtered
}
