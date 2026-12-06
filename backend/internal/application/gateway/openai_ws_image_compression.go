package gateway

import (
	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
)

func (s *OpenAIGatewayService) prepareOpenAIWSImagePayloadForAccount(account *domain.Account, payload []byte) ([]byte, openaiws.OpenAIWSImageCompressionResult) {
	cfg := s.openAIWSImageCompressionConfig()
	if account != nil && account.IsOpenAIApiKey() && !cfg.APIKeyEnabled {
		cfg.Enabled = false
	}
	result := openaiws.OpenAIWSImageCompressionResult{OriginalBytes: len(payload), PreparedBytes: len(payload)}
	if !cfg.Enabled || len(payload) < int(cfg.MinRequestBytes) {
		return payload, result
	}
	prepared, result := openaiws.PrepareOpenAIWSImagePayload(payload, cfg, true, 0)
	if cfg.Mode == "shadow" {
		result.ShadowOnly = true
		return payload, result
	}
	return prepared, result
}

func (s *OpenAIGatewayService) openAIWSImageCompressionConfig() config.OpenAIWSImageCompressionConfig {
	if s == nil || s.cfg == nil {
		return config.OpenAIWSImageCompressionConfig{}
	}
	cfg := s.cfg.Gateway.OpenAIWS.ImageCompression
	if cfg.Mode == "" {
		cfg.Mode = "adaptive"
	}
	if cfg.TargetRequestBytes <= 0 {
		cfg.TargetRequestBytes = 10 * 1024 * 1024
	}
	if cfg.MinRequestBytes <= 0 {
		cfg.MinRequestBytes = 1 * 1024 * 1024
	}
	if cfg.MinImageBytes <= 0 {
		cfg.MinImageBytes = 256 * 1024
	}
	if cfg.MaxEdgePixels <= 0 {
		cfg.MaxEdgePixels = 2048
	}
	if cfg.MaxDecodedPixelsPerImage <= 0 {
		cfg.MaxDecodedPixelsPerImage = 16 * 1024 * 1024
	}
	if cfg.MaxTotalDecodedPixels <= 0 {
		cfg.MaxTotalDecodedPixels = 64 * 1024 * 1024
	}
	if cfg.MaxImagesPerRequest <= 0 {
		cfg.MaxImagesPerRequest = 16
	}
	if cfg.MaxTotalEncodeMS <= 0 {
		cfg.MaxTotalEncodeMS = 750
	}
	if len(cfg.QualityLadder) == 0 {
		cfg.QualityLadder = []int{85, 78, 70}
	}
	return cfg
}
