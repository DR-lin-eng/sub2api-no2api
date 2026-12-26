package domain

// GroupModelsListConfig controls the optional custom /v1/models response list.
type GroupModelsListConfig struct {
	// Stored in the existing group JSONB and included in auth snapshots.
	// Only the dedicated admin input can set this field.
	Manifest *GroupCodexModelsManifestConfig `json:"codex_manifest,omitempty"`
	Enabled  bool                            `json:"enabled"`
	Models   []string                        `json:"models,omitempty"`
	// ImageGenerationGroup classifies unknown models in this group as images.
	// It is stored in this existing JSONB column so older databases remain
	// upgrade-safe and the group's platform stays unchanged.
	ImageGenerationGroup bool `json:"image_generation_group,omitempty"`
}

const MaxManifestAccounts = 10

type GroupCodexModelsManifestConfig struct {
	Enabled             bool    `json:"enabled"`
	AccountIDs          []int64 `json:"account_ids,omitempty"`
	FallbackToScheduler bool    `json:"fallback_to_scheduler,omitempty"`
}

func (c *GroupCodexModelsManifestConfig) Clone() *GroupCodexModelsManifestConfig {
	if c == nil {
		return nil
	}
	out := *c
	out.AccountIDs = append([]int64(nil), c.AccountIDs...)
	return &out
}

func (g *Group) HasPinnedManifest() bool {
	return g != nil && g.Platform == PlatformOpenAI && g.ModelsListConfig.Manifest != nil && g.ModelsListConfig.Manifest.Enabled
}
