package service

import (
	"context"
	"net/url"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/typesafe"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
)

// TypeSafeModerationRulesVersion identifies the fixed 13-question rule set.
const TypeSafeModerationRulesVersion = "content-audit-13-zh-v1"

const defaultTypeSafeModerationModel = "jev-latest"

// ContentModerationEngineProfile is one engine's saved connection and
// threshold draft. The flat config fields always mirror the active engine,
// so binaries that predate profiles keep reading the same settings.
type ContentModerationEngineProfile struct {
	BaseURL    string             `json:"base_url"`
	Model      string             `json:"model"`
	ProxyID    *int64             `json:"proxy_id,omitempty"`
	APIKeys    []string           `json:"api_keys,omitempty"`
	TimeoutMS  int                `json:"timeout_ms"`
	RetryCount int                `json:"retry_count"`
	Thresholds map[string]float64 `json:"thresholds"`
}

// UpdateContentModerationEngineInput patches one engine profile.
type UpdateContentModerationEngineInput struct {
	BaseURL            *string             `json:"base_url"`
	Model              *string             `json:"model"`
	ProxyID            *int64              `json:"proxy_id"`
	APIKeys            *[]string           `json:"api_keys"`
	APIKeysMode        string              `json:"api_keys_mode"`
	DeleteAPIKeyHashes *[]string           `json:"delete_api_key_hashes"`
	ClearAPIKey        bool                `json:"clear_api_key"`
	TimeoutMS          *int                `json:"timeout_ms"`
	RetryCount         *int                `json:"retry_count"`
	Thresholds         *map[string]float64 `json:"thresholds"`
}

// ContentModerationEngineMeta records which engine produced a moderation log.
type ContentModerationEngineMeta struct {
	Engine        string `json:"engine"`
	Model         string `json:"model"`
	RulesVersion  string `json:"rules_version,omitempty"`
	SkippedImages int    `json:"skipped_images,omitempty"`
}

var contentModerationEngines = []string{ContentModerationEngineOpenAI, ContentModerationEngineTypeSafe}

func validContentModerationEngine(engine string) bool {
	return engine == ContentModerationEngineOpenAI || engine == ContentModerationEngineTypeSafe
}

func defaultContentModerationEngineProfile(engine string) *ContentModerationEngineProfile {
	p := &ContentModerationEngineProfile{
		BaseURL:    defaultContentModerationBaseURL,
		Model:      defaultContentModerationModel,
		TimeoutMS:  defaultContentModerationTimeoutMS,
		RetryCount: defaultContentModerationRetryCount,
		Thresholds: ContentModerationDefaultThresholds(),
	}
	if engine == ContentModerationEngineTypeSafe {
		p.BaseURL, p.Model = typesafe.DefaultBaseURL, defaultTypeSafeModerationModel
	}
	return p
}

func (p *ContentModerationEngineProfile) clone() *ContentModerationEngineProfile {
	if p == nil {
		return nil
	}
	out := *p
	out.ProxyID = cloneInt64Ptr(p.ProxyID)
	out.APIKeys = append([]string(nil), p.APIKeys...)
	out.Thresholds = cloneFloatMap(p.Thresholds)
	return &out
}

func (cfg *ContentModerationConfig) activeEngineProfile() *ContentModerationEngineProfile {
	return &ContentModerationEngineProfile{
		BaseURL:    cfg.BaseURL,
		Model:      cfg.Model,
		ProxyID:    cloneInt64Ptr(cfg.ProxyID),
		APIKeys:    cfg.apiKeys(),
		TimeoutMS:  cfg.TimeoutMS,
		RetryCount: cfg.RetryCount,
		Thresholds: cloneFloatMap(cfg.Thresholds),
	}
}

func (cfg *ContentModerationConfig) applyActiveEngineProfile(p *ContentModerationEngineProfile) {
	cfg.BaseURL, cfg.Model, cfg.ProxyID = p.BaseURL, p.Model, cloneInt64Ptr(p.ProxyID)
	cfg.APIKey, cfg.APIKeys = "", append([]string(nil), p.APIKeys...)
	cfg.TimeoutMS, cfg.RetryCount = p.TimeoutMS, p.RetryCount
	cfg.Thresholds = cloneFloatMap(p.Thresholds)
}

// engineProfile returns a copy of the saved profile for engine. The active
// engine always reads the flat fields.
func (cfg *ContentModerationConfig) engineProfile(engine string) *ContentModerationEngineProfile {
	if engine == cfg.Engine {
		return cfg.activeEngineProfile()
	}
	if p := cfg.EngineProfiles[engine]; p != nil {
		return p.clone()
	}
	return defaultContentModerationEngineProfile(engine)
}

// forEngine returns a copy of cfg that runs with engine's profile.
func (cfg *ContentModerationConfig) forEngine(engine string) *ContentModerationConfig {
	out := cloneContentModerationConfig(cfg)
	if engine == cfg.Engine {
		return out
	}
	out.applyActiveEngineProfile(cfg.engineProfile(engine))
	out.Engine = engine
	out.normalize()
	return out
}

// switchEngine stores the active profile and loads engine's profile into the
// flat fields.
func (cfg *ContentModerationConfig) switchEngine(engine string) {
	if engine == cfg.Engine {
		return
	}
	if cfg.EngineProfiles == nil {
		cfg.EngineProfiles = map[string]*ContentModerationEngineProfile{}
	}
	cfg.EngineProfiles[cfg.Engine] = cfg.activeEngineProfile()
	next := cfg.engineProfile(engine)
	cfg.Engine = engine
	cfg.applyActiveEngineProfile(next)
}

// syncEngineProfiles keeps the stored active profile equal to the flat
// fields and drops unknown engines.
func (cfg *ContentModerationConfig) syncEngineProfiles() {
	if len(cfg.EngineProfiles) == 0 {
		return
	}
	for engine, p := range cfg.EngineProfiles {
		if !validContentModerationEngine(engine) || p == nil {
			delete(cfg.EngineProfiles, engine)
		}
	}
	cfg.EngineProfiles[cfg.Engine] = cfg.activeEngineProfile()
}

// allEngineAPIKeys returns every configured key so key health survives a switch.
func (cfg *ContentModerationConfig) allEngineAPIKeys() []string {
	keys := cfg.apiKeys()
	for engine, p := range cfg.EngineProfiles {
		if engine != cfg.Engine && p != nil {
			keys = append(keys, p.APIKeys...)
		}
	}
	return normalizeModerationAPIKeys(keys)
}

func applyContentModerationEngineUpdate(p *ContentModerationEngineProfile, engine string, input UpdateContentModerationEngineInput) {
	defaults := defaultContentModerationEngineProfile(engine)
	if input.BaseURL != nil {
		p.BaseURL = strings.TrimRight(strings.TrimSpace(*input.BaseURL), "/")
		if p.BaseURL == "" {
			p.BaseURL = defaults.BaseURL
		}
	}
	if input.Model != nil {
		p.Model = strings.TrimSpace(*input.Model)
		if p.Model == "" {
			p.Model = defaults.Model
		}
	}
	if input.ProxyID != nil {
		p.ProxyID = nil
		if *input.ProxyID > 0 {
			id := *input.ProxyID
			p.ProxyID = &id
		}
	}
	if input.TimeoutMS != nil {
		p.TimeoutMS = *input.TimeoutMS
	}
	if input.RetryCount != nil {
		p.RetryCount = *input.RetryCount
	}
	if input.Thresholds != nil {
		p.Thresholds = mergeContentModerationThresholds(defaults.Thresholds, *input.Thresholds)
	}
	if input.ClearAPIKey {
		p.APIKeys = []string{}
		return
	}
	mode := normalizeContentModerationAPIKeysMode(input.APIKeysMode)
	if input.DeleteAPIKeyHashes != nil && mode != contentModerationAPIKeysModeReplace {
		p.APIKeys = deleteModerationAPIKeysByHash(p.APIKeys, *input.DeleteAPIKeyHashes)
	}
	if input.APIKeys != nil {
		if mode == contentModerationAPIKeysModeReplace {
			p.APIKeys = normalizeModerationAPIKeys(*input.APIKeys)
		} else {
			p.APIKeys = normalizeModerationAPIKeys(append(p.APIKeys, *input.APIKeys...))
		}
	}
}

// applyEngineConfigUpdates patches per-engine drafts. The active engine is
// patched through the flat fields; inactive drafts are validated on their own.
func (s *ContentModerationService) applyEngineConfigUpdates(ctx context.Context, cfg *ContentModerationConfig, updates map[string]UpdateContentModerationEngineInput) error {
	for engine, input := range updates {
		engine = strings.TrimSpace(engine)
		if !validContentModerationEngine(engine) {
			return ErrContentModerationEngineInvalid
		}
		p := cfg.engineProfile(engine)
		applyContentModerationEngineUpdate(p, engine, input)
		if engine == cfg.Engine {
			cfg.applyActiveEngineProfile(p)
			continue
		}
		check := cloneContentModerationConfig(cfg)
		check.applyActiveEngineProfile(p)
		check.Engine = engine
		check.EngineProfiles = nil
		check.normalize()
		if err := s.validateEngineConnection(ctx, check); err != nil {
			return err
		}
		if cfg.EngineProfiles == nil {
			cfg.EngineProfiles = map[string]*ContentModerationEngineProfile{}
		}
		cfg.EngineProfiles[engine] = check.activeEngineProfile()
	}
	return nil
}

func (s *ContentModerationService) validateEngineConnection(ctx context.Context, cfg *ContentModerationConfig) error {
	if _, err := url.ParseRequestURI(cfg.BaseURL); err != nil {
		return infraerrors.BadRequest("INVALID_CONTENT_MODERATION_BASE_URL", "审计 Base URL 无效")
	}
	if cfg.ProxyID != nil {
		if s.proxyRepo == nil {
			return infraerrors.BadRequest("INVALID_CONTENT_MODERATION_PROXY", "代理服务不可用")
		}
		if _, err := s.proxyRepo.GetByID(ctx, *cfg.ProxyID); err != nil {
			return infraerrors.BadRequest("INVALID_CONTENT_MODERATION_PROXY", "代理服务器不存在")
		}
	}
	return nil
}

func (s *ContentModerationService) engineConfigView(cfg *ContentModerationConfig) *ContentModerationConfigView {
	view := s.configView(cfg)
	view.EngineConfigs = make(map[string]*ContentModerationConfigView, len(contentModerationEngines))
	for _, engine := range contentModerationEngines {
		if engine == cfg.Engine {
			view.EngineConfigs[engine] = s.configView(cfg)
			continue
		}
		view.EngineConfigs[engine] = s.configView(cfg.forEngine(engine))
	}
	return view
}

func contentModerationEngineMeta(cfg *ContentModerationConfig, input any) *ContentModerationEngineMeta {
	if cfg == nil {
		return nil
	}
	meta := &ContentModerationEngineMeta{Engine: cfg.Engine, Model: cfg.Model}
	if cfg.Engine == ContentModerationEngineTypeSafe {
		meta.RulesVersion = TypeSafeModerationRulesVersion
		if parts, ok := input.([]moderationAPIInputPart); ok {
			for _, part := range parts {
				if part.Type != "text" {
					meta.SkippedImages++
				}
			}
		}
	}
	return meta
}
