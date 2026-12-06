package service

import (
	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// Compatibility names retain the pre-migration application API.
type Asset = domain.ReleaseAsset

type BuildInfo = domain.BuildInfo

type ClusterConnectionStats = domain.ClusterConnectionStats

type ClusterDeploymentStatus = domain.ClusterDeploymentStatus

type ClusterInstance = domain.ClusterInstance

type ClusterInstanceLoad = domain.ClusterInstanceLoad

const ClusterInstanceStatusOnline = domain.ClusterInstanceStatusOnline

const ClusterInstanceStatusStale = domain.ClusterInstanceStatusStale

const ClusterInstanceStatusStopped = domain.ClusterInstanceStatusStopped

type ClusterReadiness = domain.ClusterReadiness

type ClusterReleaseOverview = domain.ClusterReleaseOverview

type ClusterReleaseState = domain.ClusterReleaseState

type ClusterRollout = domain.ClusterRollout

const ClusterRolloutStatusAwaitingConfirmation = domain.ClusterRolloutStatusAwaitingConfirmation

const ClusterRolloutStatusCancelled = domain.ClusterRolloutStatusCancelled

const ClusterRolloutStatusCompleted = domain.ClusterRolloutStatusCompleted

const ClusterRolloutStatusPaused = domain.ClusterRolloutStatusPaused

const ClusterRolloutStatusRunning = domain.ClusterRolloutStatusRunning

const ClusterRolloutStrategyRolling = domain.ClusterRolloutStrategyRolling

type ClusterRolloutTarget = domain.ClusterRolloutTarget

const ClusterRolloutTargetCancelled = domain.ClusterRolloutTargetCancelled

const ClusterRolloutTargetDraining = domain.ClusterRolloutTargetDraining

const ClusterRolloutTargetFailed = domain.ClusterRolloutTargetFailed

const ClusterRolloutTargetInstalling = domain.ClusterRolloutTargetInstalling

const ClusterRolloutTargetPending = domain.ClusterRolloutTargetPending

const ClusterRolloutTargetRestarting = domain.ClusterRolloutTargetRestarting

const ClusterRolloutTargetSucceeded = domain.ClusterRolloutTargetSucceeded

const ClusterRolloutTargetVerifying = domain.ClusterRolloutTargetVerifying

type ClusterStatus = domain.ClusterStatus

type ClusterSummary = domain.ClusterSummary

type ClusterTaskRun = domain.ClusterTaskRun

const ClusterTaskStatusFailed = domain.ClusterTaskStatusFailed

const ClusterTaskStatusLost = domain.ClusterTaskStatusLost

const ClusterTaskStatusRunning = domain.ClusterTaskStatusRunning

const ClusterTaskStatusSucceeded = domain.ClusterTaskStatusSucceeded

type ClusterVersionCount = domain.ClusterVersionCount

type CreateClusterRolloutInput = domain.CreateClusterRolloutInput

var ErrClusterNodeNameConflict = domain.ErrClusterNodeNameConflict

var ErrClusterNodeNameInvalid = domain.ErrClusterNodeNameInvalid

var ErrClusterNodeNotFound = domain.ErrClusterNodeNotFound

var ErrClusterRolloutActive = domain.ErrClusterRolloutActive

var ErrClusterRolloutActiveTarget = domain.ErrClusterRolloutActiveTarget

var ErrClusterRolloutAlreadyAtTarget = domain.ErrClusterRolloutAlreadyAtTarget

var ErrClusterRolloutDuplicateNode = domain.ErrClusterRolloutDuplicateNode

var ErrClusterRolloutInvalidState = domain.ErrClusterRolloutInvalidState

var ErrClusterRolloutNoNodes = domain.ErrClusterRolloutNoNodes

var ErrClusterRolloutNotFound = domain.ErrClusterRolloutNotFound

var ErrClusterRolloutNotReadyToConfirm = domain.ErrClusterRolloutNotReadyToConfirm

var ErrClusterRolloutRequiresMultiInstance = domain.ErrClusterRolloutRequiresMultiInstance

var ErrClusterRolloutTargetNotFound = domain.ErrClusterRolloutTargetNotFound

var ErrClusterTaskLeaseLost = domain.ErrClusterTaskLeaseLost

var ErrNoUpdateAvailable = domain.ErrNoUpdateAvailable

var ErrReleaseVersionNotFound = domain.ErrReleaseVersionNotFound

var ErrRollbackVersionNotAllowed = domain.ErrRollbackVersionNotAllowed

type GitHubAsset = domain.GitHubAsset

type GitHubRelease = domain.GitHubRelease

type ReleaseInfo = domain.ReleaseInfo

type RollbackVersion = domain.RollbackVersion

type UpdateInfo = domain.UpdateInfo

var IsOpenCodeGo = domain.IsOpenCodeGo

var OpenCodeGoModelProtocol = domain.OpenCodeGoModelProtocol

var WithOpenAIImageGenerationIntent = domain.WithOpenAIImageGenerationIntent

// Status constants
const (
	StatusActive   = domain.StatusActive
	StatusDisabled = domain.StatusDisabled
	StatusError    = domain.StatusError
	StatusUnused   = domain.StatusUnused
	StatusUsed     = domain.StatusUsed
	StatusExpired  = domain.StatusExpired
)

// Role constants
const (
	RoleAdmin = domain.RoleAdmin
	RoleUser  = domain.RoleUser
)

// Platform constants
const (
	PlatformAnthropic   = domain.PlatformAnthropic
	PlatformOpenAI      = domain.PlatformOpenAI
	PlatformGemini      = domain.PlatformGemini
	PlatformAntigravity = domain.PlatformAntigravity
	PlatformGrok        = domain.PlatformGrok
	PlatformKimi        = domain.PlatformKimi
	PlatformZhipu       = domain.PlatformZhipu
	PlatformDeepseek    = domain.PlatformDeepseek
	PlatformMiniMax     = domain.PlatformMiniMax
	PlatformOpenCodeGo  = domain.PlatformOpenCodeGo
	PlatformTypeSafe    = domain.PlatformTypeSafe
	PlatformMultimodal  = domain.PlatformMultimodal
	PlatformCommandCode = domain.PlatformCommandCode
	PlatformCline       = domain.PlatformCline
	PlatformComposite   = domain.PlatformComposite
)

const (
	AccountModePayG   = domain.AccountModePayG
	AccountModeCoding = domain.AccountModeCoding
	AccountModeZen    = domain.AccountModeZen
	AccountModeGo     = domain.AccountModeGo
)

// Account type constants
const (
	AccountTypeOAuth          = domain.AccountTypeOAuth          // OAuth类型账号（full scope: profile + inference）
	AccountTypeSetupToken     = domain.AccountTypeSetupToken     // Setup Token类型账号（inference only scope）
	AccountTypeAPIKey         = domain.AccountTypeAPIKey         // API Key类型账号
	AccountTypeUpstream       = domain.AccountTypeUpstream       // 上游透传类型账号（通过 Base URL + API Key 连接上游）
	AccountTypeBedrock        = domain.AccountTypeBedrock        // AWS Bedrock 类型账号（通过 SigV4 签名或 API Key 连接 Bedrock，由 credentials.auth_mode 区分）
	AccountTypeServiceAccount = domain.AccountTypeServiceAccount // Google Service Account 类型账号（用于 Vertex AI）
)

// PromoCode status constants
const (
	PromoCodeStatusActive   = domain.PromoCodeStatusActive
	PromoCodeStatusDisabled = domain.PromoCodeStatusDisabled
)

// Admin adjustment type constants
const (
	AdjustmentTypeAdminBalance     = domain.AdjustmentTypeAdminBalance     // 管理员调整余额
	AdjustmentTypeAdminConcurrency = domain.AdjustmentTypeAdminConcurrency // 管理员调整并发数
)

// Group subscription type constants
const (
	SubscriptionTypeStandard     = domain.SubscriptionTypeStandard     // 标准计费模式（按余额扣费）
	SubscriptionTypeSubscription = domain.SubscriptionTypeSubscription // 订阅模式（按限额控制）
)

// Subscription status constants
const (
	SubscriptionStatusActive    = domain.SubscriptionStatusActive
	SubscriptionStatusExpired   = domain.SubscriptionStatusExpired
	SubscriptionStatusSuspended = domain.SubscriptionStatusSuspended
	// SubscriptionStatusRevoked 是 soft-deleted 订阅的 API 展示态，不写入 status 字段。
	SubscriptionStatusRevoked = domain.SubscriptionStatusRevoked
)
