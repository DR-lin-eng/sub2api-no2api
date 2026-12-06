package service

import appcatalog "github.com/DR-lin-eng/sub2api-no2api/internal/application/catalog"

// Compatibility names retain the pre-migration application API.
type CustomModelConfigService = appcatalog.CustomModelConfigService

type ModelAttributeField = appcatalog.ModelAttributeField

var NewCustomModelConfigService = appcatalog.NewCustomModelConfigService
