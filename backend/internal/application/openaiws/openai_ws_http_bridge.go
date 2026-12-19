package openaiws

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const (
	openAIWSClientReadLimitBytesDefault     int64 = 132 * 1024 * 1024
	OpenAIWSHTTPBridgeThresholdBytesDefault int64 = 15 * 1024 * 1024
	OpenAIWSHTTPBridgeErrorBodyLimitBytes         = 64 * 1024
	OpenAIWSAccountFailoverReplayMaxItems         = 512
	OpenAIWSAccountFailoverReplayMaxBytes         = 2 * 1024 * 1024
)

const openAIWSUpstreamMessageReadLimitBytesDefault int64 = 132 * 1024 * 1024

const OpenAIWSOAuthRequestBudgetBytes int64 = 128 * 1024 * 1024

// ResolveOpenAIWSClientFirstMessageTimeout returns the effective client ingress deadline.
func ResolveOpenAIWSClientFirstMessageTimeout(cfg *config.Config) time.Duration {
	seconds := config.DefaultOpenAIWSClientFirstMessageTimeoutSeconds
	if cfg != nil && cfg.Gateway.OpenAIWS.ClientFirstMessageTimeoutSeconds > 0 {
		seconds = cfg.Gateway.OpenAIWS.ClientFirstMessageTimeoutSeconds
	}
	return time.Duration(seconds) * time.Second
}

func ResolveOpenAIWSClientReadLimitBytes(cfg *config.Config) int64 {
	if cfg == nil || cfg.Gateway.OpenAIWS.ClientReadLimitBytes <= 0 {
		return openAIWSClientReadLimitBytesDefault
	}
	return cfg.Gateway.OpenAIWS.ClientReadLimitBytes
}

func ResolveOpenAIWSUpstreamMessageReadLimitBytes(cfg *config.Config) int64 {
	if cfg == nil || cfg.Gateway.OpenAIWS.UpstreamMessageReadLimitBytes <= 0 {
		return openAIWSUpstreamMessageReadLimitBytesDefault
	}
	return cfg.Gateway.OpenAIWS.UpstreamMessageReadLimitBytes
}

func ResolveOpenAIWSMessageReadLimitForAccount(cfg *config.Config, account *domain.Account) int64 {
	if account != nil && account.IsOpenAIOAuth() {
		return OpenAIWSOAuthRequestBudgetBytes
	}
	if account != nil && account.IsOpenAIApiKey() && cfg != nil {
		if configured := cfg.Gateway.OpenAIWS.APIKeyWSMaxRequestBytes; configured > 0 {
			return configured
		}
		if legacy := cfg.Gateway.OpenAIWS.WSMaxRequestBytes; legacy > 0 {
			return legacy
		}
	}
	return ResolveOpenAIWSUpstreamMessageReadLimitBytes(cfg)
}

func ApplyOpenAIWSMessageReadLimit(conn OpenAIWSClientConn, cfg *config.Config, account *domain.Account) {
	if setter, ok := conn.(openAIWSReadLimitSetter); ok {
		setter.SetReadLimit(ResolveOpenAIWSMessageReadLimitForAccount(cfg, account))
	}
}

func SkipOpenAIWSJSONSpace(payload []byte, i int) int {
	for i < len(payload) {
		switch payload[i] {
		case ' ', '\t', '\r', '\n':
			i++
		default:
			return i
		}
	}
	return i
}

func ScanOpenAIWSJSONString(payload []byte, i int) int {
	for i++; i < len(payload); i++ {
		switch payload[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
	return len(payload)
}

func SkipOpenAIWSJSONValue(payload []byte, i int) int {
	if i >= len(payload) {
		return i
	}
	if payload[i] == '"' {
		return ScanOpenAIWSJSONString(payload, i)
	}
	if payload[i] != '{' && payload[i] != '[' {
		for i < len(payload) && payload[i] != ',' && payload[i] != '}' {
			i++
		}
		return i
	}
	depth := 0
	for ; i < len(payload); i++ {
		switch payload[i] {
		case '"':
			i = ScanOpenAIWSJSONString(payload, i) - 1
		case '{', '[':
			depth++
		case '}', ']':
			depth--
			if depth == 0 {
				return i + 1
			}
		}
	}
	return len(payload)
}

func PrepareOpenAIWSHTTPBridgeBody(payload []byte) ([]byte, error) {
	var body map[string]any
	if err := json.Unmarshal(payload, &body); err != nil {
		return nil, err
	}
	if body == nil {
		return nil, errors.New("response.create payload must be a JSON object")
	}
	delete(body, "type")
	delete(body, "generate")
	delete(body, "previous_response_id")
	body["stream"] = true
	return json.Marshal(body)
}

func BuildOpenAIWSHTTPBridgeErrorEvent(statusCode int, message string) []byte {
	message = strings.TrimSpace(message)
	if message == "" {
		message = http.StatusText(statusCode)
	}
	if message == "" {
		message = "upstream request failed"
	}
	event := map[string]any{
		"type":            "error",
		"sequence_number": 0,
		"status":          statusCode,
		"error": map[string]any{
			"type":    "upstream_error",
			"message": message,
		},
	}
	body, err := json.Marshal(event)
	if err != nil {
		return []byte(`{"type":"error","sequence_number":0,"error":{"type":"upstream_error","message":"upstream request failed"}}`)
	}
	return body
}

func ResolveGrokWSCacheIdentity(c *gin.Context, account *domain.Account, seedPayload, currentPayload []byte, originalModel string) (string, error) {
	if gatewayprotocol.GetAPIKeyIDFromContext(c) <= 0 || gatewayprotocol.InternalIsOpenAIResponsesCompactPath(c) {
		return "", nil
	}
	body, err := PrepareOpenAIWSHTTPBridgeBody(seedPayload)
	if err != nil {
		return "", err
	}
	upstreamModel := ResolveGrokWSUpstreamModel(account, currentPayload, originalModel)
	body, err = gatewayprotocol.PatchGrokResponsesBody(body, upstreamModel)
	if err != nil {
		return "", err
	}
	return gatewayprotocol.ResolveGrokCacheIdentity(c, body, "", upstreamModel), nil
}

func ResolveGrokWSUpstreamModel(account *domain.Account, body []byte, originalModel string) string {
	upstreamModel := strings.TrimSpace(gjson.GetBytes(body, "model").String())
	originalModel = strings.TrimSpace(originalModel)
	// Shared ingress has already applied channel and account mappings when the
	// body model differs from the client-facing model. Only resolve from the
	// original model when the body still carries that original value.
	if account != nil && originalModel != "" && (upstreamModel == "" || upstreamModel == originalModel) {
		if mappedModel := domain.NormalizeOpenAIModelForUpstream(account, account.GetMappedModel(originalModel)); mappedModel != "" {
			upstreamModel = mappedModel
		}
	}
	if upstreamModel == "" {
		upstreamModel = domain.GrokDefaultResponsesModel
	}
	return upstreamModel
}
