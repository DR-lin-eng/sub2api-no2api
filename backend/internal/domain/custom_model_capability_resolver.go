package domain

import (
	"time"

	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
)

var (
	ErrCustomModelConfigNotFound = infraerrors.NotFound(
		"CUSTOM_MODEL_CONFIG_NOT_FOUND", "custom model config not found",
	)
	ErrCustomModelConfigDuplicate = infraerrors.Conflict(
		"CUSTOM_MODEL_CONFIG_DUPLICATE", "custom model config already exists",
	)
	ErrCustomModelConfigInvalid = infraerrors.BadRequest(
		"CUSTOM_MODEL_CONFIG_INVALID", "custom model config is invalid",
	)
	ErrCustomModelTemplateNotFound = infraerrors.NotFound(
		"CUSTOM_MODEL_TEMPLATE_NOT_FOUND", "custom model request template not found",
	)
	ErrCustomModelTemplateDuplicate = infraerrors.Conflict(
		"CUSTOM_MODEL_TEMPLATE_DUPLICATE", "custom model request template already exists",
	)
)

type CustomModelConfig struct {
	ID           int64
	ModelName    string
	PrefixMatch  bool
	Capabilities []string
	VideoAPIType string
	TemplateID   *int64
	TemplateName string
	MediaLimits  map[string]any
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type CustomModelRequestTemplate struct {
	ID             int64
	Name           string
	Description    string
	RequestAdapter map[string]any
	Attributes     map[string]any
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type CustomModelRuntimeSnapshot struct {
	Enabled   bool
	Configs   []CustomModelConfig
	Templates map[int64]CustomModelRequestTemplate
}

type CreateCustomModelConfigInput struct {
	ModelName    string
	PrefixMatch  bool
	Capabilities []string
	VideoAPIType string
	TemplateID   *int64
	MediaLimits  map[string]any
}

type UpdateCustomModelConfigInput struct {
	PrefixMatch    *bool
	Capabilities   *[]string
	VideoAPIType   *string
	TemplateID     *int64
	TemplateIDSet  bool
	MediaLimits    map[string]any
	MediaLimitsSet bool
}

type CreateCustomModelRequestTemplateInput struct {
	Name           string
	Description    string
	RequestAdapter map[string]any
	Attributes     map[string]any
}

type UpdateCustomModelRequestTemplateInput struct {
	Name           *string
	Description    *string
	RequestAdapter *map[string]any
	Attributes     *map[string]any
}
