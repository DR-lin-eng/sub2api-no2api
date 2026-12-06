package service

import (
	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// Compatibility names retain the pre-migration application API.
type CreateGroupRequest = domain.CreateGroupRequest

type CreateProxyRequest = domain.CreateProxyRequest

var DomainGroupModelAllowlist = domain.DomainGroupModelAllowlist

type GroupAccountCapacityRow = domain.GroupAccountCapacityRow

type GroupCapacitySummary = domain.GroupCapacitySummary

var GroupModelAllowlistFromDomain = domain.GroupModelAllowlistFromDomain

var NormalizeGroupPlatform = domain.NormalizeGroupPlatform

var NormalizePeakRateConfig = domain.NormalizePeakRateConfig

type ProxyExitInfo = domain.ProxyExitInfo

type ProxyLatencyInfo = domain.ProxyLatencyInfo

var ResolveProxyFallbackTarget = domain.ResolveProxyFallbackTarget

type UpdateGroupRequest = domain.UpdateGroupRequest

type UpdateProxyRequest = domain.UpdateProxyRequest

var ValidatePeakRateConfig = domain.ValidatePeakRateConfig

type OpenAIMessagesDispatchModelConfig = domain.OpenAIMessagesDispatchModelConfig

type GroupModelsListConfig = domain.GroupModelsListConfig

type ReasoningEffortMapping = domain.ReasoningEffortMapping

type GroupI18n = domain.GroupI18n

type GroupLocaleText = domain.GroupLocaleText
