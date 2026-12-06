package domain

// ContentModerationEngineMeta records which engine produced a moderation log.
type ContentModerationEngineMeta struct {
	Engine        string `json:"engine"`
	Model         string `json:"model"`
	RulesVersion  string `json:"rules_version,omitempty"`
	SkippedImages int    `json:"skipped_images,omitempty"`
}
