package service

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type ClaudeUsage = domain.ClaudeUsage

type ForwardResult = domain.ForwardResult

const OpenAIAuthModeAgentIdentity = domain.OpenAIAuthModeAgentIdentity

const OpenAIAuthModePersonalAccessToken = domain.OpenAIAuthModePersonalAccessToken

const OpenAIAuthModeSIWC = domain.OpenAIAuthModeSIWC

const OpenAICompactModeAuto = domain.OpenAICompactModeAuto

const OpenAICompactModeForceOff = domain.OpenAICompactModeForceOff

const OpenAICompactModeForceOn = domain.OpenAICompactModeForceOn

type OpenAIEndpointCapability = domain.OpenAIEndpointCapability

const OpenAIEndpointCapabilityAlphaSearch = domain.OpenAIEndpointCapabilityAlphaSearch

const OpenAIEndpointCapabilityChatCompletions = domain.OpenAIEndpointCapabilityChatCompletions

const OpenAIEndpointCapabilityDecisions = domain.OpenAIEndpointCapabilityDecisions

const OpenAIEndpointCapabilityEmbeddings = domain.OpenAIEndpointCapabilityEmbeddings

const OpenAIEndpointCapabilityGrokMediaGeneration = domain.OpenAIEndpointCapabilityGrokMediaGeneration

const OpenAIEndpointCapabilityLive = domain.OpenAIEndpointCapabilityLive

const OpenAIEndpointCapabilityMultimodalMediaGeneration = domain.OpenAIEndpointCapabilityMultimodalMediaGeneration

const OpenAIEndpointCapabilityResponses = domain.OpenAIEndpointCapabilityResponses

const OpenAIEndpointCapabilityResponsesOrForcedImageAPI = domain.OpenAIEndpointCapabilityResponsesOrForcedImageAPI

type OpenAIForwardResult = domain.OpenAIForwardResult

var OpenAIImageGenerationIntentFromContext = domain.OpenAIImageGenerationIntentFromContext

type OpenAIImagesCapability = domain.OpenAIImagesCapability

const OpenAIImagesCapabilityBasic = domain.OpenAIImagesCapabilityBasic

const OpenAIImagesCapabilityForcedAPI = domain.OpenAIImagesCapabilityForcedAPI

const OpenAIImagesCapabilityNative = domain.OpenAIImagesCapabilityNative

const OpenAIImagesInsufficientBalanceCode = domain.OpenAIImagesInsufficientBalanceCode

const OpenAIImagesInsufficientBalanceMessage = domain.OpenAIImagesInsufficientBalanceMessage

const OpenAIImagesInsufficientBalanceReason = domain.OpenAIImagesInsufficientBalanceReason

type OpenAIImagesSVGUsage = domain.OpenAIImagesSVGUsage

const OpenAIOAuthSupportedModelsExtraKey = domain.OpenAIOAuthSupportedModelsExtraKey

type OpenAIResponsesImageOutputItem = domain.OpenAIResponsesImageOutputItem

type OpenAIUsage = domain.OpenAIUsage

const OpenAIWSIngressModeCtxPool = domain.OpenAIWSIngressModeCtxPool

const OpenAIWSIngressModeDedicated = domain.OpenAIWSIngressModeDedicated

const OpenAIWSIngressModeHTTPBridge = domain.OpenAIWSIngressModeHTTPBridge

const OpenAIWSIngressModeOff = domain.OpenAIWSIngressModeOff

const OpenAIWSIngressModePassthrough = domain.OpenAIWSIngressModePassthrough

const OpenAIWSIngressModeShared = domain.OpenAIWSIngressModeShared

type UpstreamFailoverError = domain.UpstreamFailoverError

type OpenAIImagesUpstreamError = domain.OpenAIImagesUpstreamError

type OpenAISessionIDRateSnapshot = domain.OpenAISessionIDRateSnapshot

type OpenAIImagesUpload = domain.OpenAIImagesUpload

type OpenAIUpstreamTransport = domain.OpenAIUpstreamTransport

type OpenAIWSPerformanceMetricsSnapshot = domain.OpenAIWSPerformanceMetricsSnapshot

type OpenAIWSPoolMetricsSnapshot = domain.OpenAIWSPoolMetricsSnapshot

type OpenAIWSProtocolDecision = domain.OpenAIWSProtocolDecision

type OpenAIWSRetryMetricsSnapshot = domain.OpenAIWSRetryMetricsSnapshot

type OpenAIAccountScheduleDecision = domain.OpenAIAccountScheduleDecision

type OpenAIAccountScheduleRequest = domain.OpenAIAccountScheduleRequest

type OpenAIAccountSchedulerMetricsSnapshot = domain.OpenAIAccountSchedulerMetricsSnapshot

type OpenAIQuotaResetCredit = domain.OpenAIQuotaResetCredit

type OpenAIQuotaResetResult = domain.OpenAIQuotaResetResult

var OpenAITokenCacheKey = domain.OpenAITokenCacheKey

type OpenAITokenInfo = domain.OpenAITokenInfo

type OpenAITokenRuntimeMetrics = domain.OpenAITokenRuntimeMetrics

type CustomModelConfig = domain.CustomModelConfig

type CustomModelRequestTemplate = domain.CustomModelRequestTemplate

type CustomModelRuntimeSnapshot = domain.CustomModelRuntimeSnapshot

type OpenAILocationOffset = domain.OpenAILocationOffset

type OpenAIOAuthGatewayRateLimitDecision = domain.OpenAIOAuthGatewayRateLimitDecision

type OpenAISessionIDAdmissionDecision = domain.OpenAISessionIDAdmissionDecision

type TestEvent = domain.TestEvent
