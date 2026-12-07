package protocol

import (
	"encoding/json"
	"net/url"
	"strings"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// isOllamaCloudUsagePlatform is the platform allowlist for Ollama Cloud usage
// windows. Official ollama.com keys may also be mounted under the OpenAI
// compatible kimi, zhipu and deepseek platforms. The repository constant
// ollamaCloudUsagePlatformsSQL and migration 360 mirror this list.
func isOllamaCloudUsagePlatform(platform string) bool {
	switch platform {
	case domain.PlatformOllamaCloud, domain.PlatformOpenAI, domain.PlatformAnthropic, domain.PlatformKimi, domain.PlatformZhipu, domain.PlatformDeepseek, domain.PlatformMiniMax:
		return true
	default:
		return false
	}
}

func IsOllamaCloudUsageAccount(account *domain.Account) bool {
	if account == nil || account.Type != domain.AccountTypeAPIKey || !isOllamaCloudUsagePlatform(account.Platform) {
		return false
	}
	baseURL, _ := account.Credentials["base_url"].(string)
	if baseURL == "" && account.IsOllamaCloud() {
		baseURL = domain.DefaultOllamaCloudBaseURL
	}
	return isOllamaCloudBaseURL(baseURL)
}

func isOllamaCloudBaseURL(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, "?#") {
		return false
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Opaque != "" || !strings.EqualFold(parsed.Scheme, "https") || parsed.User != nil || parsed.ForceQuery || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.RawFragment != "" {
		return false
	}
	hostname := strings.ToLower(parsed.Hostname())
	if hostname != "ollama.com" && hostname != "www.ollama.com" {
		return false
	}
	authority := strings.ToLower(parsed.Host)
	if authority != hostname && authority != hostname+":443" {
		return false
	}
	if parsed.RawPath != "" {
		return false
	}
	return parsed.Path == "" || parsed.Path == "/v1"
}

func DecodeOllamaCloudUsageSnapshot(extra map[string]any) *OllamaCloudUsageSnapshot {
	if extra == nil {
		return nil
	}
	value, ok := extra[appsettings.OllamaCloudUsageSnapshotExtraKey]
	if !ok || value == nil {
		return nil
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	var snapshot OllamaCloudUsageSnapshot
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		return nil
	}
	if snapshot.Status != OllamaCloudUsageStatusOK && snapshot.Status != OllamaCloudUsageStatusUnauthorized && snapshot.Status != OllamaCloudUsageStatusFailed {
		return nil
	}
	return &snapshot
}

// Compatibility names retain the shared persisted usage schema.
type OllamaCloudUsageWindow = domain.OllamaCloudUsageWindow
type OllamaCloudUsageModelWindow = domain.OllamaCloudUsageModelWindow
type OllamaCloudUsageModel = domain.OllamaCloudUsageModel
type OllamaCloudUsageData = domain.OllamaCloudUsageData
type OllamaCloudUsageSnapshot = domain.OllamaCloudUsageSnapshot

const OllamaCloudUsageStatusOK = domain.OllamaCloudUsageStatusOK
const OllamaCloudUsageStatusUnauthorized = domain.OllamaCloudUsageStatusUnauthorized
const OllamaCloudUsageStatusFailed = domain.OllamaCloudUsageStatusFailed
