package ports

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// CustomModelCapabilityResolver is the read-only gateway-facing contract.
// Implementations must not perform a database query for every model request.
type CustomModelCapabilityResolver interface {
	HasCapability(ctx context.Context, modelName, capability string) (bool, error)
	ResolveVideoAPIType(ctx context.Context, modelName string) (string, bool, error)
	ResolveRequestAdapter(ctx context.Context, modelName string) (map[string]any, bool, error)
	ResolveModelAttributes(ctx context.Context, modelName string) (map[string]any, bool, error)
	ResolveMediaLimits(ctx context.Context, modelName string) (map[string]any, bool, error)
	ValidateVideoRequest(ctx context.Context, modelName string, body []byte) error
}

type CustomModelConfigRepository interface {
	LoadRuntimeSnapshot(ctx context.Context) (*domain.CustomModelRuntimeSnapshot, error)
	ListConfigs(ctx context.Context) ([]domain.CustomModelConfig, error)
	GetConfig(ctx context.Context, id int64) (*domain.CustomModelConfig, error)
	CreateConfig(ctx context.Context, input domain.CreateCustomModelConfigInput) (*domain.CustomModelConfig, error)
	UpdateConfig(ctx context.Context, id int64, input domain.UpdateCustomModelConfigInput) (*domain.CustomModelConfig, error)
	DeleteConfig(ctx context.Context, id int64) error
	ListTemplates(ctx context.Context) ([]domain.CustomModelRequestTemplate, error)
	GetTemplate(ctx context.Context, id int64) (*domain.CustomModelRequestTemplate, error)
	CreateTemplate(ctx context.Context, input domain.CreateCustomModelRequestTemplateInput) (*domain.CustomModelRequestTemplate, error)
	UpdateTemplate(ctx context.Context, id int64, input domain.UpdateCustomModelRequestTemplateInput) (*domain.CustomModelRequestTemplate, error)
	DeleteTemplate(ctx context.Context, id int64) error
}
