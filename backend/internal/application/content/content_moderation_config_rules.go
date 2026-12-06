package content

import (
	"encoding/binary"
	"encoding/hex"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func DefaultContentModerationConfig() *ContentModerationConfig {
	return &ContentModerationConfig{
		Enabled:              false,
		Mode:                 domain.ContentModerationModePreBlock,
		BaseURL:              domain.DefaultContentModerationBaseURL,
		Model:                domain.DefaultContentModerationModel,
		TimeoutMS:            domain.DefaultContentModerationTimeoutMS,
		SampleRate:           100,
		AllGroups:            true,
		GroupIDs:             []int64{},
		RecordNonHits:        false,
		Thresholds:           ContentModerationDefaultThresholds(),
		WorkerCount:          domain.DefaultContentModerationWorkerCount,
		QueueSize:            domain.DefaultContentModerationQueueSize,
		BlockStatus:          domain.DefaultContentModerationBlockHTTPStatus,
		BlockMessage:         domain.DefaultContentModerationBlockMessage,
		EmailOnHit:           true,
		AutoBanEnabled:       true,
		BanThreshold:         domain.DefaultContentModerationBanThreshold,
		ViolationWindowHours: domain.DefaultContentModerationViolationWindowHours,
		RetryCount:           domain.DefaultContentModerationRetryCount,
		HitRetentionDays:     domain.DefaultContentModerationHitRetentionDays,
		NonHitRetentionDays:  domain.DefaultContentModerationNonHitRetentionDays,
		PreHashCheckEnabled:  false,
		BlockedKeywords:      []string{},
		KeywordBlockingMode:  domain.ContentModerationKeywordModeKeywordAndAPI,
		ModelFilter: ContentModerationModelFilter{
			Type:   domain.ContentModerationModelFilterAll,
			Models: []string{},
		},
		CyberPolicyExcludeFromBanCount: false,
	}
}

func cloneContentModerationConfig(cfg *ContentModerationConfig) *ContentModerationConfig {
	if cfg == nil {
		return nil
	}
	clone := *cfg
	clone.ProxyID = cloneInt64Ptr(cfg.ProxyID)
	clone.APIKeys = append([]string(nil), cfg.APIKeys...)
	clone.GroupIDs = append([]int64(nil), cfg.GroupIDs...)
	clone.BlockedKeywords = append([]string(nil), cfg.BlockedKeywords...)
	clone.Thresholds = cloneFloatMap(cfg.Thresholds)
	if cfg.EngineProfiles != nil {
		clone.EngineProfiles = make(map[string]*ContentModerationEngineProfile, len(cfg.EngineProfiles))
		for engine, p := range cfg.EngineProfiles {
			clone.EngineProfiles[engine] = p.clone()
		}
	}
	clone.ModelFilter = ContentModerationModelFilter{
		Type:   cfg.ModelFilter.Type,
		Models: append([]string(nil), cfg.ModelFilter.Models...),
	}
	return &clone
}

func (cfg *ContentModerationConfig) normalize() {
	if cfg.APIKey != "" {
		cfg.APIKeys = normalizeModerationAPIKeys(append(cfg.APIKeys, cfg.APIKey))
		cfg.APIKey = ""
	} else {
		cfg.APIKeys = normalizeModerationAPIKeys(cfg.APIKeys)
	}
	if cfg.Mode == "" {
		cfg.Mode = domain.ContentModerationModePreBlock
	}
	if cfg.Engine != domain.ContentModerationEngineTypeSafe {
		cfg.Engine = domain.ContentModerationEngineOpenAI
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = domain.DefaultContentModerationBaseURL
	}
	cfg.BaseURL = strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if cfg.Model == "" {
		cfg.Model = domain.DefaultContentModerationModel
	}
	cfg.Model = strings.TrimSpace(cfg.Model)
	if cfg.ProxyID != nil && *cfg.ProxyID <= 0 {
		cfg.ProxyID = nil
	}
	if cfg.TimeoutMS <= 0 {
		cfg.TimeoutMS = domain.DefaultContentModerationTimeoutMS
	}
	if cfg.TimeoutMS > domain.MaxContentModerationTimeoutMS {
		cfg.TimeoutMS = domain.MaxContentModerationTimeoutMS
	}
	if cfg.SampleRate < 0 {
		cfg.SampleRate = 0
	}
	if cfg.SampleRate > 100 {
		cfg.SampleRate = 100
	}
	if cfg.WorkerCount <= 0 {
		cfg.WorkerCount = domain.DefaultContentModerationWorkerCount
	}
	if cfg.WorkerCount > domain.MaxContentModerationWorkerCount {
		cfg.WorkerCount = domain.MaxContentModerationWorkerCount
	}
	if cfg.QueueSize <= 0 {
		cfg.QueueSize = domain.DefaultContentModerationQueueSize
	}
	if cfg.QueueSize > domain.MaxContentModerationQueueSize {
		cfg.QueueSize = domain.MaxContentModerationQueueSize
	}
	if strings.TrimSpace(cfg.BlockMessage) == "" {
		cfg.BlockMessage = domain.DefaultContentModerationBlockMessage
	}
	cfg.BlockMessage = strings.TrimSpace(cfg.BlockMessage)
	if cfg.BlockStatus <= 0 {
		cfg.BlockStatus = domain.DefaultContentModerationBlockHTTPStatus
	}
	if cfg.BanThreshold <= 0 {
		cfg.BanThreshold = domain.DefaultContentModerationBanThreshold
	}
	if cfg.ViolationWindowHours <= 0 {
		cfg.ViolationWindowHours = domain.DefaultContentModerationViolationWindowHours
	}
	if cfg.RetryCount < 0 {
		cfg.RetryCount = 0
	}
	if cfg.RetryCount > domain.MaxContentModerationRetryCount {
		cfg.RetryCount = domain.MaxContentModerationRetryCount
	}
	if cfg.HitRetentionDays <= 0 {
		cfg.HitRetentionDays = domain.DefaultContentModerationHitRetentionDays
	}
	if cfg.HitRetentionDays > domain.MaxContentModerationRetentionDays {
		cfg.HitRetentionDays = domain.MaxContentModerationRetentionDays
	}
	if cfg.NonHitRetentionDays <= 0 {
		cfg.NonHitRetentionDays = domain.DefaultContentModerationNonHitRetentionDays
	}
	if cfg.NonHitRetentionDays > domain.MaxContentModerationNonHitRetentionDays {
		cfg.NonHitRetentionDays = domain.MaxContentModerationNonHitRetentionDays
	}
	cfg.GroupIDs = normalizeInt64IDs(cfg.GroupIDs)
	cfg.Thresholds = mergeContentModerationThresholds(ContentModerationDefaultThresholds(), cfg.Thresholds)
	cfg.BlockedKeywords = normalizeBlockedKeywords(cfg.BlockedKeywords)
	cfg.KeywordBlockingMode = normalizeKeywordBlockingMode(cfg.KeywordBlockingMode)
	cfg.ModelFilter = normalizeContentModerationModelFilter(cfg.ModelFilter)
	cfg.syncEngineProfiles()
}

func (cfg *ContentModerationConfig) includesGroup(groupID *int64) bool {
	if cfg.AllGroups {
		return true
	}
	if groupID == nil {
		return false
	}
	for _, id := range cfg.GroupIDs {
		if id == *groupID {
			return true
		}
	}
	return false
}

func (cfg *ContentModerationConfig) includesModel(model string) bool {
	if cfg == nil {
		return true
	}
	filter := normalizeContentModerationModelFilter(cfg.ModelFilter)
	switch filter.Type {
	case domain.ContentModerationModelFilterInclude:
		return contentModerationModelListContains(filter.Models, model)
	case domain.ContentModerationModelFilterExclude:
		return !contentModerationModelListContains(filter.Models, model)
	default:
		return true
	}
}

func contentModerationLogGroupID(groupID *int64) int64 {
	if groupID == nil {
		return 0
	}
	return *groupID
}

func (cfg *ContentModerationConfig) shouldSample(hashText string) bool {
	if cfg.SampleRate >= 100 {
		return true
	}
	if cfg.SampleRate <= 0 {
		return false
	}
	raw, err := hex.DecodeString(hashText)
	if err != nil || len(raw) < 2 {
		return true
	}
	return int(binary.BigEndian.Uint16(raw[:2])%100) < cfg.SampleRate
}

func (cfg *ContentModerationConfig) apiKeys() []string {
	if cfg == nil {
		return nil
	}
	return normalizeModerationAPIKeys(cfg.APIKeys)
}
