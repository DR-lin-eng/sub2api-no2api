package service

import (
	appmedia "github.com/DR-lin-eng/sub2api-no2api/internal/application/media"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// Compatibility names retain the pre-migration application API.
var ErrImageStorageIncomplete = appmedia.ErrImageStorageIncomplete

var ErrImageTaskForbidden = appmedia.ErrImageTaskForbidden

var ErrImageTaskNotFound = appmedia.ErrImageTaskNotFound

var ErrImageTaskUnavailable = appmedia.ErrImageTaskUnavailable

var ErrMediaStudioCostEstimateUnavailable = appmedia.ErrMediaStudioCostEstimateUnavailable

var ErrMediaStudioGroupRouteInvalid = appmedia.ErrMediaStudioGroupRouteInvalid

var ErrMediaStudioGroupUnavailable = appmedia.ErrMediaStudioGroupUnavailable

type ImageResultUploader = appmedia.ImageResultUploader

type ImageStorageBackup = appmedia.ImageStorageBackup

type ImageStorageResolver = appmedia.ImageStorageResolver

type ImageStorageSettingService = appmedia.ImageStorageSettingService

type ImageStorageSettings = appmedia.ImageStorageSettings

type ImageTaskService = appmedia.ImageTaskService

const ImageTaskStatusCompleted = appmedia.ImageTaskStatusCompleted

const ImageTaskStatusFailed = appmedia.ImageTaskStatusFailed

const ImageTaskStatusProcessing = appmedia.ImageTaskStatusProcessing

const MaxImageTaskErrorBytes = appmedia.MaxImageTaskErrorBytes

const MaxImageTaskRecordBytes = appmedia.MaxImageTaskRecordBytes

const MaxImageTaskResultBytes = appmedia.MaxImageTaskResultBytes

type MediaAPIKeys = appmedia.MediaAPIKeys

type MediaGateway = appmedia.MediaGateway

type MediaStudioConfig = appmedia.MediaStudioConfig

type MediaStudioCostEstimate = appmedia.MediaStudioCostEstimate

type MediaStudioCostEstimateRequest = appmedia.MediaStudioCostEstimateRequest

type MediaStudioGroupOption = appmedia.MediaStudioGroupOption

type MediaStudioGroupRoute = appmedia.MediaStudioGroupRoute

type MediaStudioGroupRoutes = appmedia.MediaStudioGroupRoutes

type MediaStudioImagePricing = appmedia.MediaStudioImagePricing

type MediaStudioModel = appmedia.MediaStudioModel

type MediaStudioService = appmedia.MediaStudioService

var NewImageResultUploader = appmedia.NewImageResultUploader

var NewImageStorageSettingService = appmedia.NewImageStorageSettingService

var NewImageTaskService = appmedia.NewImageTaskService

var NewImageTaskServiceWithOptions = appmedia.NewImageTaskServiceWithOptions

var NewImageTaskServiceWithResolver = appmedia.NewImageTaskServiceWithResolver

var NewImageTaskServiceWithUploader = appmedia.NewImageTaskServiceWithUploader

var NewMediaStudioService = appmedia.NewMediaStudioService

var ProvideImageStorageSettingService = appmedia.ProvideImageStorageSettingService

var ProvideImageTaskService = appmedia.ProvideImageTaskService

var ProvideMediaStudioService = appmedia.ProvideMediaStudioService

const SettingKeyMediaStudioGroupRoutes = appmedia.SettingKeyMediaStudioGroupRoutes

const MediaStudioAPIKeyName = domain.MediaStudioAPIKeyName
