package service

import (
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
)

// Compatibility names retain the pre-migration application API.
type ClaudeCodeValidator = gatewaycore.ClaudeCodeValidator

var GetClaudeCodeVersion = gatewaycore.GetClaudeCodeVersion

var NewClaudeCodeValidator = gatewaycore.NewClaudeCodeValidator

var SetClaudeCodeClient = gatewaycore.SetClaudeCodeClient

var SetClaudeCodeVersion = gatewaycore.SetClaudeCodeVersion

var PopulateWebSearchUsage = gatewaycore.PopulateWebSearchUsage

var ResetWebSearchUsage = gatewaycore.ResetWebSearchUsage

var SanitizeWebSearchConfig = gatewaycore.SanitizeWebSearchConfig

var TestWebSearch = gatewaycore.TestWebSearch

type WebSearchTestResult = gatewaycore.WebSearchTestResult

var MarkMultimodalArkNativeTask = gatewaycore.MarkMultimodalArkNativeTask

var NormalizeArkNativeVideoTaskRequest = gatewaycore.NormalizeArkNativeVideoTaskRequest

var RequestSchedulingTierFromContext = gatewaycore.RequestSchedulingTierFromContext

var SortedImageBillingBreakdownKeys = gatewaycore.SortedImageBillingBreakdownKeys
