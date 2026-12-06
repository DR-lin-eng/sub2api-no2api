package service

import appuserattrs "github.com/DR-lin-eng/sub2api-no2api/internal/application/userattrs"

// Compatibility names retain the pre-migration application API.
const AttributeTypeDate = appuserattrs.AttributeTypeDate

const AttributeTypeEmail = appuserattrs.AttributeTypeEmail

const AttributeTypeMultiSelect = appuserattrs.AttributeTypeMultiSelect

const AttributeTypeNumber = appuserattrs.AttributeTypeNumber

const AttributeTypeSelect = appuserattrs.AttributeTypeSelect

const AttributeTypeText = appuserattrs.AttributeTypeText

const AttributeTypeTextarea = appuserattrs.AttributeTypeTextarea

const AttributeTypeURL = appuserattrs.AttributeTypeURL

type CreateAttributeDefinitionInput = appuserattrs.CreateAttributeDefinitionInput

var ErrAttributeDefinitionNotFound = appuserattrs.ErrAttributeDefinitionNotFound

var ErrAttributeKeyExists = appuserattrs.ErrAttributeKeyExists

var ErrAttributeValidationFailed = appuserattrs.ErrAttributeValidationFailed

var ErrInvalidAttributeType = appuserattrs.ErrInvalidAttributeType

var NewUserAttributeService = appuserattrs.NewUserAttributeService

type UpdateAttributeDefinitionInput = appuserattrs.UpdateAttributeDefinitionInput

type UserAttributeService = appuserattrs.UserAttributeService
