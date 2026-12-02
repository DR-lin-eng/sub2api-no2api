import { OPENAI_WS_MODE_OFF, type OpenAIWSMode } from '@/core/utils/openaiWsMode'
import type { AccountFormTab } from './composables/useAccountFormTab'
import type { CodexFingerprintMode } from './accountFormPolicy'
import type { CodexImageToolMode } from './accountEditorContext'

export interface AccountFormBadgesInput {
  platform: string
  type: string
  tlsFingerprintEnabled: boolean
  codexPrewarmContinuationEnabled: boolean
  codexFingerprintMode: CodexFingerprintMode
  customBaseUrlEnabled: boolean
  openaiFlattenNamespacesEnabled: boolean
  codexCLIOnlyEnabled: boolean
  planType: string
  excelBpsEnabled: boolean
  codexThinkingTagNormalizationEnabled: boolean
  openAIForceImageAPIEnabled: boolean
  openAIResponsesMode: string
  openAIEndpointCapabilitiesCount: number
  openaiPassthroughEnabled: boolean
  openaiResponsesWebSocketV2Mode: OpenAIWSMode
  openAILongContextBillingEnabled: boolean
  openAICompactMode: string
  codexImageToolMode: CodexImageToolMode
  autoPause5hDisabled: boolean
  autoPause5hThreshold: number | null
  autoPause7dDisabled: boolean
  autoPause7dThreshold: number | null
  tempUnschedEnabled: boolean
  poolModeEnabled: boolean
  cpaModeEnabled?: boolean
  customErrorCodesEnabled: boolean
  headerOverrideEnabled: boolean
  interceptWarmupRequests: boolean
  anthropicPassthroughEnabled: boolean
  hasQuotaLimit: boolean
  hasAnthropicQuotaControl: boolean
  hasUpstreamRequestIdHeader?: boolean
}

export function computeAccountFormBadges(
  input: AccountFormBadgesInput
): Partial<Record<AccountFormTab, { count?: number }>> {
  let openaiCount = 0
  if (input.platform === 'openai') {
    if (input.type === 'oauth') {
      if (input.tlsFingerprintEnabled) openaiCount++
      if (input.codexPrewarmContinuationEnabled) openaiCount++
      if (input.codexFingerprintMode !== 'off') openaiCount++
      if (input.customBaseUrlEnabled) openaiCount++
      if (input.openaiFlattenNamespacesEnabled) openaiCount++
      if (input.planType) openaiCount++
      if (input.excelBpsEnabled) openaiCount++
    } else if (input.type === 'apikey') {
      if (input.codexThinkingTagNormalizationEnabled) openaiCount++
      if (input.openAIForceImageAPIEnabled) openaiCount++
      if (input.openAIResponsesMode !== 'auto') openaiCount++
      if (input.openAIEndpointCapabilitiesCount < 3) openaiCount++
    }
    if (input.openaiPassthroughEnabled) openaiCount++
    if (input.openaiResponsesWebSocketV2Mode !== OPENAI_WS_MODE_OFF) openaiCount++
    if (input.openAILongContextBillingEnabled) openaiCount++
    if (input.codexCLIOnlyEnabled) openaiCount++
    if (input.openAICompactMode !== 'auto') openaiCount++
    if (input.codexImageToolMode !== 'inherit') openaiCount++
    if (input.autoPause5hDisabled || input.autoPause5hThreshold != null) openaiCount++
    if (input.autoPause7dDisabled || input.autoPause7dThreshold != null) openaiCount++
  }

  let policyCount = 0
  if (input.tempUnschedEnabled) policyCount++
  if (input.poolModeEnabled) policyCount++
  if (input.cpaModeEnabled) policyCount++
  if (input.customErrorCodesEnabled) policyCount++
  if (input.headerOverrideEnabled) policyCount++
  if (input.interceptWarmupRequests) policyCount++
  if (input.anthropicPassthroughEnabled) policyCount++
  if (input.hasQuotaLimit) policyCount++
  if (input.hasAnthropicQuotaControl) policyCount++
  if (input.hasUpstreamRequestIdHeader) policyCount++

  return {
    openai: { count: openaiCount },
    scheduling: { count: policyCount },
  }
}
