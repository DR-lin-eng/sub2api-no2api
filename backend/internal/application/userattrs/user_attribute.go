package userattrs

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
)

// Error definitions for user attribute operations
var (
	ErrAttributeDefinitionNotFound = infraerrors.NotFound("ATTRIBUTE_DEFINITION_NOT_FOUND", "attribute definition not found")
	ErrAttributeKeyExists          = infraerrors.Conflict("ATTRIBUTE_KEY_EXISTS", "attribute key already exists")
	ErrInvalidAttributeType        = infraerrors.BadRequest("INVALID_ATTRIBUTE_TYPE", "invalid attribute type")
	ErrAttributeValidationFailed   = infraerrors.BadRequest("ATTRIBUTE_VALIDATION_FAILED", "attribute value validation failed")
)

const (
	AttributeTypeText        domain.UserAttributeType = "text"
	AttributeTypeTextarea    domain.UserAttributeType = "textarea"
	AttributeTypeNumber      domain.UserAttributeType = "number"
	AttributeTypeEmail       domain.UserAttributeType = "email"
	AttributeTypeURL         domain.UserAttributeType = "url"
	AttributeTypeDate        domain.UserAttributeType = "date"
	AttributeTypeSelect      domain.UserAttributeType = "select"
	AttributeTypeMultiSelect domain.UserAttributeType = "multi_select"
)

// CreateAttributeDefinitionInput for creating new definition
type CreateAttributeDefinitionInput struct {
	Key         string
	Name        string
	Description string
	Type        domain.UserAttributeType
	Options     []domain.UserAttributeOption
	Required    bool
	Validation  domain.UserAttributeValidation
	Placeholder string
	Enabled     bool
}

// UpdateAttributeDefinitionInput for updating definition
type UpdateAttributeDefinitionInput struct {
	Name        *string
	Description *string
	Type        *domain.UserAttributeType
	Options     *[]domain.UserAttributeOption
	Required    *bool
	Validation  *domain.UserAttributeValidation
	Placeholder *string
	Enabled     *bool
}
