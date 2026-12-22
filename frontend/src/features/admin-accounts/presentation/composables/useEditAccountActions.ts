import type { ComputedRef } from 'vue'
import type { useI18n } from 'vue-i18n'
import type { Account, AdminGroup, OllamaCloudUsageState, OpenAIEndpointCapability, Proxy } from '@/types'
import { VERTEX_LOCATION_OPTIONS } from '@/core/constants/account'
import { formatDateTime } from '@/core/utils/format'
import type {
  EditAccountAdvancedContext,
  EditAccountCredentialContext,
  EditAccountPolicyContext,
} from '../accountEditorContext'
import {
  DEFAULT_POOL_MODE_RETRY_COUNT,
  DEFAULT_POOL_MODE_RETRY_STATUS_CODES,
  MAX_POOL_MODE_RETRY_COUNT,
  addEmptyModelMapping,
  addPresetModelMapping,
  buildTempUnschedRules,
  createTempUnschedRule,
  moveTempUnschedRule as moveTempUnschedRuleInPlace,
  normalizeOpenAIEndpointCapabilities,
  removeModelMapping as removeModelMappingAt,
  type TempUnschedRuleForm,
} from '../accountFormPolicy'
import {
  buildModelMappingObject,
  commonErrorCodes,
  isValidWildcardPattern,
} from './useModelWhitelist'
import {
  CPA_SNAPSHOT_INTERVAL_SECONDS,
  GROK_CLIENT_TOOL_CACHE_EXTRA_KEY,
  MAX_CPA_CONCURRENCY_PER_CREDENTIAL,
  type EditAccountFormState,
} from './useEditAccountFormState'
import type { EditAccountSubmissionContext } from './useEditAccountSubmission'

export interface UseEditAccountActionsOptions {
  state: EditAccountFormState
  account: () => Account | null
  activeAccount: ComputedRef<Account>
  availableGroups: ComputedRef<AdminGroup[]>
  availableProxies: ComputedRef<Proxy[]>
  isSimpleMode: ComputedRef<boolean>
  t: ReturnType<typeof useI18n>['t']
  notifications: {
    showError: (message: string) => void
    showSuccess: (message: string) => void
    showInfo: (message: string) => void
  }
  syncUpstreamModels: (accountId: number) => Promise<{ models: string[] }>
  onClose: () => void
  onUpdated: (account: Account) => void
}

export function useEditAccountActions(options: UseEditAccountActionsOptions) {
  const {
    state,
    account,
    activeAccount,
    availableGroups,
    availableProxies,
    isSimpleMode,
    t,
    notifications,
    syncUpstreamModels,
    onClose,
    onUpdated,
  } = options

  const buildModelRestrictionMapping = () =>
    buildModelMappingObject('combined', state.allowedModels.value, state.modelMappings.value)

  const applyOpenAIModelMappingCredentials = (credentials: Record<string, unknown>) => {
    if (!state.isOpenAIModelRestrictionDisabled.value) {
      const modelMapping = buildModelRestrictionMapping()
      if (modelMapping) {
        credentials.model_mapping = modelMapping
      } else {
        delete credentials.model_mapping
      }
    } else if (!credentials.model_mapping) {
      delete credentials.model_mapping
    }

    const compactModelMapping = buildModelMappingObject('mapping', [], state.openAICompactModelMappings.value)
    if (compactModelMapping) {
      credentials.compact_model_mapping = compactModelMapping
    } else {
      delete credentials.compact_model_mapping
    }
  }

  const applyCodexWebSearchCapability = (credentials: Record<string, unknown>) => {
    if (state.codexWebSearchEnabled.value) {
      delete credentials.openai_capabilities
      return
    }
    credentials.openai_capabilities = ['chat_completions']
  }

  const toggleOpenAIEndpointCapability = (capability: OpenAIEndpointCapability, event?: Event) => {
    if (state.openAIEndpointCapabilities.value.includes(capability)) {
      if (state.openAIEndpointCapabilities.value.length <= 1) {
        const input = event?.target as HTMLInputElement | null
        if (input) input.checked = true
        return
      }
      state.openAIEndpointCapabilities.value = state.openAIEndpointCapabilities.value.filter(
        (value) => value !== capability
      )
      if (!state.openAITextGenerationCapabilityEnabled.value) {
        state.openAIResponsesMode.value = 'auto'
      }
      return
    }
    state.openAIEndpointCapabilities.value = normalizeOpenAIEndpointCapabilities([
      ...state.openAIEndpointCapabilities.value,
      capability,
    ])
  }

  const applyOpenAIEndpointCapabilities = (credentials: Record<string, unknown>) => {
    const capabilities = normalizeOpenAIEndpointCapabilities(state.openAIEndpointCapabilities.value)
    if (capabilities.length === 3) {
      delete credentials.openai_capabilities
      return
    }
    credentials.openai_capabilities = capabilities
  }

  // Model mapping helpers
  const addModelMapping = () => addEmptyModelMapping(state.modelMappings.value)
  const removeModelMapping = (index: number) => removeModelMappingAt(state.modelMappings.value, index)
  const addPresetMapping = (from: string, to: string) => {
    if (!addPresetModelMapping(state.modelMappings.value, from, to)) {
      notifications.showInfo(t('admin.accounts.mappingExists', { model: from }))
    }
  }
  const addAntigravityModelMapping = () => addEmptyModelMapping(state.antigravityModelMappings.value)
  const removeAntigravityModelMapping = (index: number) => removeModelMappingAt(state.antigravityModelMappings.value, index)
  const addAntigravityPresetMapping = (from: string, to: string) => {
    if (!addPresetModelMapping(state.antigravityModelMappings.value, from, to)) {
      notifications.showInfo(t('admin.accounts.mappingExists', { model: from }))
    }
  }
  const addOpenAICompactModelMapping = () => addEmptyModelMapping(state.openAICompactModelMappings.value)
  const removeOpenAICompactModelMapping = (index: number) => removeModelMappingAt(state.openAICompactModelMappings.value, index)

  const syncAntigravityUpstreamModels = async () => {
    const current = account()
    if (!current?.id || state.isSyncingAntigravityUpstream.value) return

    state.isSyncingAntigravityUpstream.value = true
    try {
      const result = await syncUpstreamModels(current.id)
      const upstreamModels = result.models.map((model) => model.trim()).filter(Boolean)
      if (upstreamModels.length === 0) {
        notifications.showInfo(t('admin.accounts.syncUpstreamModelsEmpty'))
        return
      }
      let addedCount = 0
      for (const model of upstreamModels) {
        if (!state.antigravityModelMappings.value.some((mapping) => mapping.from === model)) {
          state.antigravityModelMappings.value.push({ from: model, to: model })
          addedCount += 1
        }
      }
      if (addedCount > 0) {
        notifications.showSuccess(t('admin.accounts.syncUpstreamModelsSuccess', { count: addedCount, total: upstreamModels.length }))
      } else {
        notifications.showInfo(t('admin.accounts.syncUpstreamModelsNoChanges', { count: upstreamModels.length }))
      }
    } catch (error) {
      const message = error instanceof Error ? error.message : t('admin.accounts.syncUpstreamModelsFailed')
      notifications.showError(t('admin.accounts.syncUpstreamModelsError', { message }))
    } finally {
      state.isSyncingAntigravityUpstream.value = false
    }
  }

  // Error code helpers
  const confirmSensitiveErrorCode = (code: number) => {
    if (code === 429) return confirm(t('admin.accounts.customErrorCodes429Warning'))
    if (code === 529) return confirm(t('admin.accounts.customErrorCodes529Warning'))
    return true
  }

  const toggleErrorCode = (code: number) => {
    const index = state.selectedErrorCodes.value.indexOf(code)
    if (index === -1) {
      if (!confirmSensitiveErrorCode(code)) return
      state.selectedErrorCodes.value.push(code)
    } else {
      state.selectedErrorCodes.value.splice(index, 1)
    }
  }

  const addCustomErrorCode = () => {
    const code = state.customErrorCodeInput.value
    if (code === null || code < 100 || code > 599) {
      notifications.showError(t('admin.accounts.invalidErrorCode'))
      return
    }
    if (state.selectedErrorCodes.value.includes(code)) {
      notifications.showInfo(t('admin.accounts.errorCodeExists'))
      return
    }
    if (!confirmSensitiveErrorCode(code)) return
    state.selectedErrorCodes.value.push(code)
    state.customErrorCodeInput.value = null
  }

  const removeErrorCode = (code: number) => {
    const index = state.selectedErrorCodes.value.indexOf(code)
    if (index !== -1) state.selectedErrorCodes.value.splice(index, 1)
  }

  // Temp unschedulable rule helpers
  const addTempUnschedRule = (preset?: TempUnschedRuleForm) => {
    state.tempUnschedRules.value.push(createTempUnschedRule(preset))
  }
  const removeTempUnschedRule = (index: number) => {
    removeModelMappingAt(state.tempUnschedRules.value, index)
  }
  const moveTempUnschedRule = (index: number, direction: number) => {
    moveTempUnschedRuleInPlace(state.tempUnschedRules.value, index, direction)
  }
  const applyTempUnschedConfig = (credentials: Record<string, unknown>) => {
    if (!state.tempUnschedEnabled.value) {
      delete credentials.temp_unschedulable_enabled
      delete credentials.temp_unschedulable_rules
      return true
    }
    const rules = buildTempUnschedRules(state.tempUnschedRules.value)
    if (rules.length === 0) {
      notifications.showError(t('admin.accounts.tempUnschedulable.rulesInvalid'))
      return false
    }
    credentials.temp_unschedulable_enabled = true
    credentials.temp_unschedulable_rules = rules
    return true
  }

  const handleOllamaCloudUsageUpdated = (usage: OllamaCloudUsageState) => {
    const current = account()
    if (current) onUpdated({ ...current, ollama_cloud_usage: usage })
  }

  const submissionContext: EditAccountSubmissionContext = {
    account,
    allowOverages: state.allowOverages,
    anthropicAPIKeyAuthScheme: state.anthropicAPIKeyAuthScheme,
    anthropicPassthroughEnabled: state.anthropicPassthroughEnabled,
    antigravityMixedChannelConfirmed: state.antigravityMixedChannelConfirmed,
    antigravityModelMappings: state.antigravityModelMappings,
    antigravityProjectId: state.antigravityProjectId,
    applyCodexWebSearchCapability,
    applyOpenAIEndpointCapabilities,
    applyOpenAIModelMappingCredentials,
    applyTempUnschedConfig,
    autoDisableOnUpstreamInsufficientBalance: state.autoDisableOnUpstreamInsufficientBalance,
    autoResetCredit: state.autoResetCredit,
    autoPause5hDisabled: state.autoPause5hDisabled,
    autoPause5hThreshold: state.autoPause5hThreshold,
    autoPause7dDisabled: state.autoPause7dDisabled,
    autoPause7dThreshold: state.autoPause7dThreshold,
    autoPauseOnExpired: state.autoPauseOnExpired,
    baseRpm: state.baseRpm,
    buildModelRestrictionMapping,
    cacheTTLOverrideEnabled: state.cacheTTLOverrideEnabled,
    cacheTTLOverrideTarget: state.cacheTTLOverrideTarget,
    codexCLIOnlyAppServerEnabled: state.codexCLIOnlyAppServerEnabled,
    codexCLIOnlyEnabled: state.codexCLIOnlyEnabled,
    codexRequestCompressionEnabled: state.codexRequestCompressionEnabled,
    codexFingerprintMode: state.codexFingerprintMode,
    videoReadMode: state.videoReadMode,
    codexImageToolMode: state.codexImageToolMode,
    codexPrewarmContinuationEnabled: state.codexPrewarmContinuationEnabled,
    codexThinkingTagNormalizationEnabled: state.codexThinkingTagNormalizationEnabled,
    cpaConcurrencyPerCredential: state.cpaConcurrencyPerCredential,
    cpaExcludeAbnormalCredentials: state.cpaExcludeAbnormalCredentials,
    cpaManagementKey: state.cpaManagementKey,
    cpaManagementUrl: state.cpaManagementUrl,
    cpaModeEnabled: state.cpaModeEnabled,
    cpaUseBaseUrl: state.cpaUseBaseUrl,
    customBaseUrl: state.customBaseUrl,
    customBaseUrlEnabled: state.customBaseUrlEnabled,
    customErrorCodesEnabled: state.customErrorCodesEnabled,
    defaultBaseUrl: state.defaultBaseUrl,
    editApiKey: state.editApiKey,
    editBaseUrl: state.editBaseUrl,
    mediaProtocol: state.mediaProtocol,
    editBedrockAccessKeyId: state.editBedrockAccessKeyId,
    editBedrockApiKeyValue: state.editBedrockApiKeyValue,
    editBedrockForceGlobal: state.editBedrockForceGlobal,
    editBedrockRegion: state.editBedrockRegion,
    editBedrockSecretAccessKey: state.editBedrockSecretAccessKey,
    editBedrockSessionToken: state.editBedrockSessionToken,
    editCNAccountMode: state.editCNAccountMode,
    ollamaCloudAccountMode: state.ollamaCloudAccountMode,
    editCNAPIProtocol: state.editCNAPIProtocol,
    editCNAdaptiveBaseURLs: state.editCNAdaptiveBaseURLs,
    editDailyResetHour: state.editDailyResetHour,
    editDailyResetMode: state.editDailyResetMode,
    editOpenCodeAccountMode: state.editOpenCodeAccountMode,
    editOpenCodeProtocolRules: state.editOpenCodeProtocolRules,
    editPlanType: state.editPlanType,
    editQuotaDailyLimit: state.editQuotaDailyLimit,
    editQuotaLimit: state.editQuotaLimit,
    editQuotaWeeklyLimit: state.editQuotaWeeklyLimit,
    editResetTimezone: state.editResetTimezone,
    editVertexClientEmail: state.editVertexClientEmail,
    editVertexLocation: state.editVertexLocation,
    editVertexProjectId: state.editVertexProjectId,
    editWeeklyResetDay: state.editWeeklyResetDay,
    editWeeklyResetHour: state.editWeeklyResetHour,
    editWeeklyResetMode: state.editWeeklyResetMode,
    editZhipuOrganization: state.editZhipuOrganization,
    editZhipuProject: state.editZhipuProject,
    excelBpsEnabled: state.excelBpsEnabled,
    form: state.form,
    geminiExplicitCacheUpstream: state.geminiExplicitCacheUpstream,
    geminiExplicitCacheUpstreamMaxTTL: state.geminiExplicitCacheUpstreamMaxTTL,
    grokClientToolCacheEnabled: state.grokClientToolCacheEnabled,
    grokClientToolCacheExtraKey: GROK_CLIENT_TOOL_CACHE_EXTRA_KEY,
    grokOAuthBaseUrl: state.grokOAuthBaseUrl,
    grokOAuthCustomBaseUrlEnabled: state.grokOAuthCustomBaseUrlEnabled,
    headerOverrideEnabled: state.headerOverrideEnabled,
    headerOverrideRows: state.headerOverrideRows,
    interceptWarmupRequests: state.interceptWarmupRequests,
    isBedrockAPIKeyMode: state.isBedrockAPIKeyMode,
    isOpenAIPersonalAccessTokenAccount: state.isOpenAIPersonalAccessTokenAccount,
    isSparkShadow: state.isSparkShadow,
    maxCPAConcurrencyPerCredential: MAX_CPA_CONCURRENCY_PER_CREDENTIAL,
    maxSessions: state.maxSessions,
    mixedChannelWarningAction: state.mixedChannelWarningAction,
    mixedChannelWarningDetails: state.mixedChannelWarningDetails,
    mixedChannelWarningRawMessage: state.mixedChannelWarningRawMessage,
    mixedScheduling: state.mixedScheduling,
    notifications,
    onClose,
    onUpdated,
    openAICompactMode: state.openAICompactMode,
    openAICompactModelMappings: state.openAICompactModelMappings,
    openAIForceImageAPIEnabled: state.openAIForceImageAPIEnabled,
    openAIIgnoreDefaultServiceTierDowngradeEnabled: state.openAIIgnoreDefaultServiceTierDowngradeEnabled,
    openAIImageSizeTiers: state.openAIImageSizeTiers,
    openAILongContextBillingEnabled: state.openAILongContextBillingEnabled,
    openAIResponsesMode: state.openAIResponsesMode,
    openAITextGenerationCapabilityEnabled: state.openAITextGenerationCapabilityEnabled,
    openaiAPIKeyResponsesWebSocketV2Mode: state.openaiAPIKeyResponsesWebSocketV2Mode,
    openaiFlattenNamespacesEnabled: state.openaiFlattenNamespacesEnabled,
    openaiOAuthResponsesWebSocketV2Mode: state.openaiOAuthResponsesWebSocketV2Mode,
    openaiPassthroughEnabled: state.openaiPassthroughEnabled,
    openaiPassthroughModelFilterEnabled: state.openaiPassthroughModelFilterEnabled,
    poolModeEnabled: state.poolModeEnabled,
    poolModeRetryCount: state.poolModeRetryCount,
    poolModeRetryStatusCodesInput: state.poolModeRetryStatusCodesInput,
    rpmLimitEnabled: state.rpmLimitEnabled,
    rpmStickyBuffer: state.rpmStickyBuffer,
    rpmStrategy: state.rpmStrategy,
    selectedErrorCodes: state.selectedErrorCodes,
    sessionIdMaskingEnabled: state.sessionIdMaskingEnabled,
    sessionIdleTimeout: state.sessionIdleTimeout,
    sessionLimitEnabled: state.sessionLimitEnabled,
    showMixedChannelWarning: state.showMixedChannelWarning,
    submitting: state.submitting,
    t,
    tlsFingerprintEnabled: state.tlsFingerprintEnabled,
    tlsFingerprintProfileId: state.tlsFingerprintProfileId,
    upstreamBillingAutoProbeEnabled: state.upstreamBillingAutoProbeEnabled,
    upstreamBillingGroupSyncEnabled: state.upstreamBillingGroupSyncEnabled,
    upstreamBillingRateSyncEnabled: state.upstreamBillingRateSyncEnabled,
    upstreamRequestIdHeader: state.upstreamRequestIdHeader,
    userMsgQueueMode: state.userMsgQueueMode,
    webSearchEmulationMode: state.webSearchEmulationMode,
    windowCostEnabled: state.windowCostEnabled,
    windowCostLimit: state.windowCostLimit,
    windowCostStickyReserve: state.windowCostStickyReserve,
    writeQuotaNotifyToExtra: state.writeQuotaNotifyToExtra,
  }

  const editAccountCredentialContext = {
    CPA_SNAPSHOT_INTERVAL_SECONDS,
    DEFAULT_POOL_MODE_RETRY_COUNT,
    DEFAULT_POOL_MODE_RETRY_STATUS_CODES,
    MAX_CPA_CONCURRENCY_PER_CREDENTIAL,
    MAX_POOL_MODE_RETRY_COUNT,
    VERTEX_LOCATION_OPTIONS,
    account: activeAccount,
    addAntigravityModelMapping,
    addAntigravityPresetMapping,
    addCustomErrorCode,
    addModelMapping,
    addPresetMapping,
    allowedModels: state.allowedModels,
    antigravityModelMappings: state.antigravityModelMappings,
    antigravityPresetMappings: state.antigravityPresetMappings,
    antigravityProjectId: state.antigravityProjectId,
    autoDisableOnUpstreamInsufficientBalance: state.autoDisableOnUpstreamInsufficientBalance,
    baseUrlHint: state.baseUrlHint,
    bedrockPresets: state.bedrockPresets,
    commonErrorCodes,
    cpaConcurrencyPerCredential: state.cpaConcurrencyPerCredential,
    cpaExcludeAbnormalCredentials: state.cpaExcludeAbnormalCredentials,
    cpaManagementKey: state.cpaManagementKey,
    cpaManagementUrl: state.cpaManagementUrl,
    cpaModeEnabled: state.cpaModeEnabled,
    cpaUseBaseUrl: state.cpaUseBaseUrl,
    customErrorCodeInput: state.customErrorCodeInput,
    customErrorCodesEnabled: state.customErrorCodesEnabled,
    editApiKey: state.editApiKey,
    editBaseUrl: state.editBaseUrl,
    mediaProtocol: state.mediaProtocol,
    editBedrockAccessKeyId: state.editBedrockAccessKeyId,
    editBedrockApiKeyValue: state.editBedrockApiKeyValue,
    editBedrockForceGlobal: state.editBedrockForceGlobal,
    editBedrockRegion: state.editBedrockRegion,
    editBedrockSecretAccessKey: state.editBedrockSecretAccessKey,
    editBedrockSessionToken: state.editBedrockSessionToken,
    editCNAccountMode: state.editCNAccountMode,
    ollamaCloudAccountMode: state.ollamaCloudAccountMode,
    editCNAPIProtocol: state.editCNAPIProtocol,
    editCNAdaptiveBaseURLs: state.editCNAdaptiveBaseURLs,
    editOpenCodeAccountMode: state.editOpenCodeAccountMode,
    editOpenCodeProtocolRules: state.editOpenCodeProtocolRules,
    editVertexLocation: state.editVertexLocation,
    editVertexProjectId: state.editVertexProjectId,
    editZhipuOrganization: state.editZhipuOrganization,
    editZhipuProject: state.editZhipuProject,
    form: state.form,
    geminiExplicitCacheUpstream: state.geminiExplicitCacheUpstream,
    geminiExplicitCacheUpstreamMaxTTL: state.geminiExplicitCacheUpstreamMaxTTL,
    getAntigravityModelMappingKey: state.getAntigravityModelMappingKey,
    getModelMappingKey: state.getModelMappingKey,
    grokClientToolCacheEnabled: state.grokClientToolCacheEnabled,
    grokOAuthBaseUrl: state.grokOAuthBaseUrl,
    grokOAuthCustomBaseUrlEnabled: state.grokOAuthCustomBaseUrlEnabled,
    headerOverrideCapable: state.headerOverrideCapable,
    headerOverrideEnabled: state.headerOverrideEnabled,
    headerOverrideRows: state.headerOverrideRows,
    isBedrockAPIKeyMode: state.isBedrockAPIKeyMode,
    isOpenAIModelRestrictionDisabled: state.isOpenAIModelRestrictionDisabled,
    isSyncingAntigravityUpstream: state.isSyncingAntigravityUpstream,
    isTestingCPA: state.isTestingCPA,
    isValidWildcardPattern,
    modelMappings: state.modelMappings,
    modelRestrictionMode: state.modelRestrictionMode,
    poolModeEnabled: state.poolModeEnabled,
    poolModeRetryCount: state.poolModeRetryCount,
    poolModeRetryStatusCodesInput: state.poolModeRetryStatusCodesInput,
    presetMappings: state.presetMappings,
    removeAntigravityModelMapping,
    removeErrorCode,
    removeModelMapping,
    selectedErrorCodes: state.selectedErrorCodes,
    syncAntigravityUpstreamModels,
    t,
    testCPAConnection: state.testCPAConnection,
    toggleErrorCode,
  } satisfies EditAccountCredentialContext

  const editAccountAdvancedContext = {
    account: activeAccount,
    addTempUnschedRule,
    anthropicAPIKeyAuthScheme: state.anthropicAPIKeyAuthScheme,
    anthropicPassthroughEnabled: state.anthropicPassthroughEnabled,
    codexCLIOnlyAppServerEnabled: state.codexCLIOnlyAppServerEnabled,
    codexCLIOnlyEnabled: state.codexCLIOnlyEnabled,
    codexRequestCompressionEnabled: state.codexRequestCompressionEnabled,
    codexFingerprintMode: state.codexFingerprintMode,
    codexFingerprintModeOptions: state.codexFingerprintModeOptions,
    videoReadMode: state.videoReadMode,
    codexImageToolMode: state.codexImageToolMode,
    codexPrewarmContinuationEnabled: state.codexPrewarmContinuationEnabled,
    codexThinkingTagNormalizationEnabled: state.codexThinkingTagNormalizationEnabled,
    codexWebSearchEnabled: state.codexWebSearchEnabled,
    editDailyResetHour: state.editDailyResetHour,
    editDailyResetMode: state.editDailyResetMode,
    editQuotaDailyLimit: state.editQuotaDailyLimit,
    editQuotaLimit: state.editQuotaLimit,
    editQuotaWeeklyLimit: state.editQuotaWeeklyLimit,
    editResetTimezone: state.editResetTimezone,
    editWeeklyResetDay: state.editWeeklyResetDay,
    editWeeklyResetHour: state.editWeeklyResetHour,
    editWeeklyResetMode: state.editWeeklyResetMode,
    expiresAtInput: state.expiresAtInput,
    form: state.form,
    getTempUnschedRuleKey: state.getTempUnschedRuleKey,
    handleOllamaCloudUsageUpdated,
    interceptWarmupRequests: state.interceptWarmupRequests,
    isOpenAIPersonalAccessTokenAccount: state.isOpenAIPersonalAccessTokenAccount,
    isSparkShadow: state.isSparkShadow,
    moveTempUnschedRule,
    openAIEndpointCapabilities: state.openAIEndpointCapabilities,
    openAIEndpointCapabilityOptions: state.openAIEndpointCapabilityOptions,
    openAIForceImageAPIEnabled: state.openAIForceImageAPIEnabled,
    editBaseUrl: state.editBaseUrl,
    openAILongContextBillingEnabled: state.openAILongContextBillingEnabled,
    openAIIgnoreDefaultServiceTierDowngradeEnabled: state.openAIIgnoreDefaultServiceTierDowngradeEnabled,
    openAIResponsesMode: state.openAIResponsesMode,
    openAIResponsesModeOptions: state.openAIResponsesModeOptions,
    openAIResponsesStatusKey: state.openAIResponsesStatusKey,
    openAITextGenerationCapabilityEnabled: state.openAITextGenerationCapabilityEnabled,
    openAIWSModeConcurrencyHintKey: state.openAIWSModeConcurrencyHintKey,
    openAIWSModeOptions: state.openAIWSModeOptions,
    openaiFlattenNamespacesEnabled: state.openaiFlattenNamespacesEnabled,
    openaiPassthroughEnabled: state.openaiPassthroughEnabled,
    openaiPassthroughModelFilterEnabled: state.openaiPassthroughModelFilterEnabled,
    openaiResponsesWebSocketV2Mode: state.openaiResponsesWebSocketV2Mode,
    proxies: availableProxies,
    quotaNotifyGlobalEnabled: state.quotaNotifyGlobalEnabled,
    quotaNotifyState: state.quotaNotifyState,
    removeTempUnschedRule,
    t,
    tempUnschedEnabled: state.tempUnschedEnabled,
    tempUnschedPresets: state.tempUnschedPresets,
    tempUnschedRules: state.tempUnschedRules,
    toggleOpenAIEndpointCapability,
    upstreamBillingAutoProbeEnabled: state.upstreamBillingAutoProbeEnabled,
    upstreamBillingGroupSyncEnabled: state.upstreamBillingGroupSyncEnabled,
    upstreamBillingRateSyncEnabled: state.upstreamBillingRateSyncEnabled,
    upstreamRequestIdHeader: state.upstreamRequestIdHeader,
    webSearchEmulationMode: state.webSearchEmulationMode,
    webSearchGlobalEnabled: state.webSearchGlobalEnabled,
  } satisfies EditAccountAdvancedContext

  const editAccountPolicyContext = {
    account: activeAccount,
    addOpenAICompactModelMapping,
    allowOverages: state.allowOverages,
    autoResetCredit: state.autoResetCredit,
    autoPause5hDisabled: state.autoPause5hDisabled,
    autoPause5hThreshold: state.autoPause5hThreshold,
    autoPause7dDisabled: state.autoPause7dDisabled,
    autoPause7dThreshold: state.autoPause7dThreshold,
    autoPauseOnExpired: state.autoPauseOnExpired,
    baseRpm: state.baseRpm,
    cacheTTLOverrideEnabled: state.cacheTTLOverrideEnabled,
    cacheTTLOverrideTarget: state.cacheTTLOverrideTarget,
    customBaseUrl: state.customBaseUrl,
    customBaseUrlEnabled: state.customBaseUrlEnabled,
    editPlanType: state.editPlanType,
    excelBpsEnabled: state.excelBpsEnabled,
    form: state.form,
    formatDateTime,
    getOpenAICompactModelMappingKey: state.getOpenAICompactModelMappingKey,
    groups: availableGroups,
    isOpenAIPersonalAccessTokenAccount: state.isOpenAIPersonalAccessTokenAccount,
    isSimpleMode,
    isSparkShadow: state.isSparkShadow,
    maxSessions: state.maxSessions,
    mixedScheduling: state.mixedScheduling,
    openAICompactMode: state.openAICompactMode,
    openAICompactModeOptions: state.openAICompactModeOptions,
    openAICompactModelMappings: state.openAICompactModelMappings,
    openAICompactStatusKey: state.openAICompactStatusKey,
    planTypeOptions: state.planTypeOptions,
    removeOpenAICompactModelMapping,
    rpmLimitEnabled: state.rpmLimitEnabled,
    rpmStickyBuffer: state.rpmStickyBuffer,
    rpmStrategy: state.rpmStrategy,
    sessionIdMaskingEnabled: state.sessionIdMaskingEnabled,
    sessionIdleTimeout: state.sessionIdleTimeout,
    sessionLimitEnabled: state.sessionLimitEnabled,
    statusOptions: state.statusOptions,
    t,
    tlsFingerprintEnabled: state.tlsFingerprintEnabled,
    tlsFingerprintProfileId: state.tlsFingerprintProfileId,
    tlsFingerprintProfiles: state.tlsFingerprintProfiles,
    umqModeOptions: state.umqModeOptions,
    userMsgQueueMode: state.userMsgQueueMode,
    windowCostEnabled: state.windowCostEnabled,
    windowCostLimit: state.windowCostLimit,
    windowCostStickyReserve: state.windowCostStickyReserve,
  } satisfies EditAccountPolicyContext

  return {
    submissionContext,
    editAccountCredentialContext,
    editAccountAdvancedContext,
    editAccountPolicyContext,
  }
}
