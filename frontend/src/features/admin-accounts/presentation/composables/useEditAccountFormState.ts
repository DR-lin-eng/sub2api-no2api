import { readAutoResetCredit } from '../accountAutoResetCredit'
import type { MediaProtocol } from '../seedance'
import { computed, reactive, ref, watch } from 'vue'
import type { useI18n } from 'vue-i18n'
import type {
  Account,
  OpenAICompactMode,
  OpenAIEndpointCapability,
  OpenAIResponsesMode,
} from '@/types'
import {
  CN_ACCOUNT_PLATFORM_LABELS,
  defaultAPIKeyBaseURL,
  defaultCNAdaptiveBaseURLs,
  defaultOpenCodeProtocolRules,
  isCNAccountPlatform,
  type CNAdaptiveBaseURLs,
  type OpenCodeProtocolRule,
} from '@/core/constants/account'
import { formatDateTimeLocalInput, parseDateTimeLocalInput } from '@/core/utils/format'
import {
  OPENAI_WS_MODE_CTX_POOL,
  OPENAI_WS_MODE_HTTP_BRIDGE,
  OPENAI_WS_MODE_OFF,
  OPENAI_WS_MODE_PASSTHROUGH,
  resolveOpenAIWSModeConcurrencyHintKey,
  type OpenAIWSMode,
} from '@/core/utils/openaiWsMode'
import { createStableObjectKeyResolver } from '@/core/utils/stableObjectKey'
import type { NumericInputValue } from '@/core/utils/numberInput'
import { computeAccountFormBadges } from '../accountFormBadges'
import {
  DEFAULT_POOL_MODE_RETRY_COUNT,
  getCodexFingerprintModeOptions,
  isOpenAIPersonalAccessTokenCredentials,
  type CodexFingerprintMode,
  type ModelMapping,
  type TempUnschedRuleForm,
} from '../accountFormPolicy'
import type { CodexImageToolMode } from '../accountEditorContext'
import {
  buildPlanTypeOptions,
  isHeaderOverrideCapable,
  type HeaderOverrideRow,
} from '../credentialsBuilder'
import { OPENAI_IMAGE_SIZE_TIERS, type OpenAIImageSizeTier } from '../openaiImageSizeTiers'
import { useCPATestConnection } from './useCPATestConnection'
import { getPresetMappingsByPlatform } from './useModelWhitelist'
import { useQuotaNotifyState } from './useQuotaNotifyState'

export const CPA_SNAPSHOT_INTERVAL_SECONDS = 90
export const MAX_CPA_CONCURRENCY_PER_CREDENTIAL = 10000
export const GROK_CLIENT_TOOL_CACHE_EXTRA_KEY = 'grok_client_tool_cache_enabled'

export type AnthropicAPIKeyAuthScheme = 'x_api_key' | 'authorization_bearer'

export interface UseEditAccountFormStateOptions {
  account: () => Account | null
  t: ReturnType<typeof useI18n>['t']
  notifications: {
    showError: (message: string) => void
    showSuccess: (message: string) => void
  }
}

export function useEditAccountFormState(options: UseEditAccountFormStateOptions) {
  const { account, t, notifications } = options

  const isSparkShadow = computed(() => account()?.parent_account_id != null)

  const baseUrlHint = computed(() => {
    const current = account()
    if (!current) return t('admin.accounts.baseUrlHint')
    if (current.platform === 'openai') return t('admin.accounts.openai.baseUrlHint')
    if (current.platform === 'gemini') return t('admin.accounts.gemini.baseUrlHint')
    if (current.platform === 'grok') return ''
    if (current.platform === 'multimodal') return t('admin.accounts.multimodal.baseUrlHint')
    if (isCNAccountPlatform(current.platform)) {
      return t('admin.accounts.cnProvider.baseUrlHint', {
        provider: CN_ACCOUNT_PLATFORM_LABELS[current.platform],
      })
    }
    return t('admin.accounts.baseUrlHint')
  })

  const antigravityPresetMappings = computed(() => getPresetMappingsByPlatform('antigravity'))
  const bedrockPresets = computed(() => getPresetMappingsByPlatform('bedrock'))

  // Core & credential state
  const submitting = ref(false)
  const editBaseUrl = ref('https://api.anthropic.com')
  const mediaProtocol = ref<MediaProtocol>('relay')
  const editApiKey = ref('')
  const editCNAccountMode = ref<'payg' | 'coding'>('payg')
const ollamaCloudAccountMode = ref<'ollama_legacy' | 'ollama_credits'>('ollama_legacy')
  const editCNAPIProtocol = ref<'chat_completions' | 'adaptive' | 'anthropic' | 'responses'>('chat_completions')
  const editOpenCodeAccountMode = ref<'zen' | 'go'>('go')
  const editCNAdaptiveBaseURLs = ref<CNAdaptiveBaseURLs>(defaultCNAdaptiveBaseURLs('kimi', 'payg'))
  const editOpenCodeProtocolRules = ref<OpenCodeProtocolRule[]>(defaultOpenCodeProtocolRules('go'))
  const editZhipuOrganization = ref('')
  const editZhipuProject = ref('')

  // Bedrock & Vertex credentials
  const editBedrockAccessKeyId = ref('')
  const editBedrockSecretAccessKey = ref('')
  const editBedrockSessionToken = ref('')
  const editBedrockRegion = ref('')
  const editBedrockForceGlobal = ref(false)
  const editBedrockApiKeyValue = ref('')
  const editVertexProjectId = ref('')
  const editVertexClientEmail = ref('')
  const editVertexLocation = ref('us-central1')
  const isBedrockAPIKeyMode = computed(() =>
    account()?.type === 'bedrock' &&
    (account()?.credentials as Record<string, unknown>)?.auth_mode === 'apikey'
  )

  // Model mapping, pool mode, CPA mode
  const modelMappings = ref<ModelMapping[]>([])
  const openAICompactModelMappings = ref<ModelMapping[]>([])
  const modelRestrictionMode = ref<'whitelist' | 'mapping'>('whitelist')
  const allowedModels = ref<string[]>([])
  const poolModeEnabled = ref(false)
  const poolModeRetryCount = ref(DEFAULT_POOL_MODE_RETRY_COUNT)
  const poolModeRetryStatusCodesInput = ref('')
  const cpaModeEnabled = ref(false)
  const cpaUseBaseUrl = ref(true)
  const cpaManagementUrl = ref('')
  const cpaManagementKey = ref('')
  const cpaConcurrencyPerCredential = ref(10)
  const cpaExcludeAbnormalCredentials = ref(false)
  const { isTestingCPA, testCPAConnection } = useCPATestConnection({
    account,
    cpaConcurrencyPerCredential,
    cpaExcludeAbnormalCredentials,
    cpaManagementKey,
    cpaManagementUrl,
    cpaUseBaseUrl,
    editBaseUrl,
    notifications,
    t,
  })

  // Error codes & header override
  const customErrorCodesEnabled = ref(false)
  const selectedErrorCodes = ref<number[]>([])
  const customErrorCodeInput = ref<number | null>(null)
  const headerOverrideEnabled = ref(false)
  const headerOverrideRows = ref<HeaderOverrideRow[]>([])
  const headerOverrideCapable = computed(
    () => !!account() && isHeaderOverrideCapable(account()!.platform, account()!.type)
  )

  // Provider-specific toggles & billing probe
  const grokOAuthCustomBaseUrlEnabled = ref(false)
  const grokOAuthBaseUrl = ref('')
  const grokClientToolCacheEnabled = ref(true)
  const geminiExplicitCacheUpstream = ref(false)
  const geminiExplicitCacheUpstreamMaxTTL = ref('')
  const upstreamRequestIdHeader = ref('')
  const interceptWarmupRequests = ref(false)
  const autoPauseOnExpired = ref(false)
  const autoResetCredit = ref(readAutoResetCredit())
  const autoPause5hThreshold = ref<number | null>(null)
  const autoPause7dThreshold = ref<number | null>(null)
  const autoPause5hDisabled = ref(false)
  const autoPause7dDisabled = ref(false)
  const upstreamBillingAutoProbeEnabled = ref(false)
  const upstreamBillingRateSyncEnabled = ref(false)
  const upstreamBillingGroupSyncEnabled = ref(false)
  const autoDisableOnUpstreamInsufficientBalance = ref(false)

  watch(upstreamBillingRateSyncEnabled, (enabled) => {
    if (enabled) upstreamBillingAutoProbeEnabled.value = true
  })
  watch(upstreamBillingAutoProbeEnabled, (enabled) => {
    if (!enabled) upstreamBillingRateSyncEnabled.value = upstreamBillingGroupSyncEnabled.value = false
  })

  // Antigravity & temp unschedulable
  const mixedScheduling = ref(false)
  const allowOverages = ref(false)
  const antigravityProjectId = ref('')
  const antigravityModelRestrictionMode = ref<'whitelist' | 'mapping'>('whitelist')
  const antigravityWhitelistModels = ref<string[]>([])
  const antigravityModelMappings = ref<ModelMapping[]>([])
  const isSyncingAntigravityUpstream = ref(false)
  const tempUnschedEnabled = ref(false)
  const tempUnschedRules = ref<TempUnschedRuleForm[]>([])
  const getModelMappingKey = createStableObjectKeyResolver<ModelMapping>('edit-model-mapping')
  const getOpenAICompactModelMappingKey = createStableObjectKeyResolver<ModelMapping>('edit-openai-compact-model-mapping')
  const getAntigravityModelMappingKey = createStableObjectKeyResolver<ModelMapping>('edit-antigravity-model-mapping')
  const getTempUnschedRuleKey = createStableObjectKeyResolver<TempUnschedRuleForm>('edit-temp-unsched-rule')

  // Mixed channel warning dialog state
  const showMixedChannelWarning = ref(false)
  const mixedChannelWarningDetails = ref<{ groupName: string; currentPlatform: string; otherPlatform: string } | null>(null)
  const mixedChannelWarningRawMessage = ref('')
  const mixedChannelWarningAction = ref<(() => Promise<void>) | null>(null)
  const antigravityMixedChannelConfirmed = ref(false)

  // Quota control & TLS / relay
  const windowCostEnabled = ref(false)
  const windowCostLimit = ref<number | null>(null)
  const windowCostStickyReserve = ref<number | null>(null)
  const sessionLimitEnabled = ref(false)
  const maxSessions = ref<number | null>(null)
  const sessionIdleTimeout = ref<number | null>(null)
  const rpmLimitEnabled = ref(false)
  const baseRpm = ref<number | null>(null)
  const rpmStrategy = ref<'tiered' | 'sticky_exempt'>('tiered')
  const rpmStickyBuffer = ref<number | null>(null)
  const userMsgQueueMode = ref('')
  const umqModeOptions = computed(() => [
    { value: '', label: t('admin.accounts.quotaControl.rpmLimit.umqModeOff') },
    { value: 'throttle', label: t('admin.accounts.quotaControl.rpmLimit.umqModeThrottle') },
    { value: 'serialize', label: t('admin.accounts.quotaControl.rpmLimit.umqModeSerialize') },
  ])
  const tlsFingerprintEnabled = ref(false)
  const tlsFingerprintProfileId = ref<number | null>(null)
  const tlsFingerprintProfiles = ref<{ id: number; name: string }[]>([])
  const sessionIdMaskingEnabled = ref(false)
  const cacheTTLOverrideEnabled = ref(false)
  const cacheTTLOverrideTarget = ref<string>('5m')
  const customBaseUrlEnabled = ref(false)
  const customBaseUrl = ref('')

  // OpenAI & Anthropic settings
  const openaiPassthroughEnabled = ref(false)
  const openaiPassthroughModelFilterEnabled = ref(false)
  const openAIImageSizeTiers = ref<OpenAIImageSizeTier[]>([...OPENAI_IMAGE_SIZE_TIERS])
  const openaiFlattenNamespacesEnabled = ref(false)
  const openAILongContextBillingEnabled = ref(false)
  const openAIIgnoreDefaultServiceTierDowngradeEnabled = ref(false)
  watch(editBaseUrl, () => {
    openAIIgnoreDefaultServiceTierDowngradeEnabled.value = false
  }, { flush: 'sync' })
  const editPlanType = ref<string>('')
  const openAICompactMode = ref<OpenAICompactMode>('auto')
  const excelBpsEnabled = ref(false)
  const openAIResponsesMode = ref<OpenAIResponsesMode>('auto')
  const openAIEndpointCapabilities = ref<OpenAIEndpointCapability[]>(['chat_completions', 'embeddings', 'decisions'])
  const openAIForceImageAPIEnabled = ref(false)
  const codexWebSearchEnabled = ref(true)
  const openaiOAuthResponsesWebSocketV2Mode = ref<OpenAIWSMode>(OPENAI_WS_MODE_OFF)
  const openaiAPIKeyResponsesWebSocketV2Mode = ref<OpenAIWSMode>(OPENAI_WS_MODE_OFF)
  const codexFingerprintMode = ref<CodexFingerprintMode>('off')
  const codexPrewarmContinuationEnabled = ref(false)
  const codexThinkingTagNormalizationEnabled = ref(false)
  const codexCLIOnlyEnabled = ref(false)
const codexRequestCompressionEnabled = ref(true)
  const codexCLIOnlyAppServerEnabled = ref(false)
  const videoReadMode = ref<import('../videoReadPolicy').VideoReadMode>('inherit')
  const codexImageToolMode = ref<CodexImageToolMode>('inherit')
  const anthropicPassthroughEnabled = ref(false)
  const anthropicAPIKeyAuthScheme = ref<AnthropicAPIKeyAuthScheme>('x_api_key')
  const webSearchEmulationMode = ref('default')
  const webSearchGlobalEnabled = ref(false)

  const {
    globalEnabled: quotaNotifyGlobalEnabled,
    state: quotaNotifyState,
    loadGlobalState: loadQuotaNotifyGlobal,
    loadFromExtra: loadQuotaNotifyFromExtra,
    writeToExtra: writeQuotaNotifyToExtra,
    reset: resetQuotaNotify,
  } = useQuotaNotifyState()

  // API key / bedrock quota limits
  const editQuotaLimit = ref<number | null>(null)
  const editQuotaDailyLimit = ref<number | null>(null)
  const editQuotaWeeklyLimit = ref<number | null>(null)
  const editDailyResetMode = ref<'rolling' | 'fixed' | null>(null)
  const editDailyResetHour = ref<number | null>(null)
  const editWeeklyResetMode = ref<'rolling' | 'fixed' | null>(null)
  const editWeeklyResetDay = ref<number | null>(null)
  const editWeeklyResetHour = ref<number | null>(null)
  const editResetTimezone = ref<string | null>(null)

  // Computed OpenAI options & status keys
  const openAIWSModeOptions = computed<Array<{ value: OpenAIWSMode; label: string }>>(() => [
    { value: OPENAI_WS_MODE_OFF, label: t('admin.accounts.openai.wsModeOff') },
    { value: OPENAI_WS_MODE_CTX_POOL, label: t('admin.accounts.openai.wsModeCtxPool') },
    { value: OPENAI_WS_MODE_PASSTHROUGH, label: t('admin.accounts.openai.wsModePassthrough') },
    { value: OPENAI_WS_MODE_HTTP_BRIDGE, label: t('admin.accounts.openai.wsModeHttpBridge') },
  ])
  const codexFingerprintModeOptions = computed(() => getCodexFingerprintModeOptions(t))
  const openaiResponsesWebSocketV2Mode = computed({
    get: () => (account()?.type === 'apikey' ? openaiAPIKeyResponsesWebSocketV2Mode.value : openaiOAuthResponsesWebSocketV2Mode.value),
    set: (mode: OpenAIWSMode) => {
      if (account()?.type === 'apikey') {
        openaiAPIKeyResponsesWebSocketV2Mode.value = mode
        return
      }
      openaiOAuthResponsesWebSocketV2Mode.value = mode
    },
  })
  const openAIWSModeConcurrencyHintKey = computed(() =>
    resolveOpenAIWSModeConcurrencyHintKey(openaiResponsesWebSocketV2Mode.value)
  )
  const openAICompactModeOptions = computed<Array<{ value: OpenAICompactMode; label: string }>>(() => [
    { value: 'auto', label: t('admin.accounts.openai.compactModeAuto') },
    { value: 'force_on', label: t('admin.accounts.openai.compactModeForceOn') },
    { value: 'force_off', label: t('admin.accounts.openai.compactModeForceOff') },
  ])
  const planTypeOptions = computed(() =>
    buildPlanTypeOptions(editPlanType.value, t('admin.accounts.openai.planTypeClear'))
  )
  const openAIResponsesModeOptions = computed<Array<{ value: OpenAIResponsesMode; label: string }>>(() => [
    { value: 'auto', label: t('admin.accounts.openai.responsesModeAuto') },
    { value: 'force_responses', label: t('admin.accounts.openai.responsesModeForceResponses') },
    { value: 'force_chat_completions', label: t('admin.accounts.openai.responsesModeForceChatCompletions') },
  ])
  const openAITextEndpointCapabilityLabel = computed(() => {
    if (openAIResponsesMode.value === 'force_responses') return t('admin.accounts.openai.capabilityResponses')
    if (openAIResponsesMode.value === 'force_chat_completions') return t('admin.accounts.openai.capabilityChatCompletions')
    const extra = account()?.extra as Record<string, unknown> | undefined
    if (extra?.openai_responses_supported === true) return t('admin.accounts.openai.capabilityResponsesAuto')
    if (extra?.openai_responses_supported === false) return t('admin.accounts.openai.capabilityChatCompletionsAuto')
    return t('admin.accounts.openai.capabilityTextAuto')
  })
  const openAIEndpointCapabilityOptions = computed<{ value: OpenAIEndpointCapability; label: string }[]>(() => [
    { value: 'chat_completions', label: openAITextEndpointCapabilityLabel.value },
    { value: 'embeddings', label: t('admin.accounts.openai.capabilityEmbeddings') },
    { value: 'decisions', label: t('admin.accounts.openai.capabilityDecisions') },
  ])
  const openAITextGenerationCapabilityEnabled = computed(() =>
    openAIEndpointCapabilities.value.includes('chat_completions')
  )
  const isOpenAIPersonalAccessTokenAccount = computed(() => {
    const current = account()
    return current?.platform === 'openai' &&
      current?.type === 'oauth' &&
      isOpenAIPersonalAccessTokenCredentials(current.credentials as Record<string, unknown> | undefined)
  })
  const isOpenAIModelRestrictionDisabled = computed(() =>
    account()?.platform === 'openai' && openaiPassthroughEnabled.value && !openaiPassthroughModelFilterEnabled.value
  )
  const openAIResponsesStatusKey = computed(() => {
    if (openAIResponsesMode.value === 'force_responses') return 'admin.accounts.openai.responsesStatusForcedResponses'
    if (openAIResponsesMode.value === 'force_chat_completions') return 'admin.accounts.openai.responsesStatusForcedChatCompletions'
    const extra = account()?.extra as Record<string, unknown> | undefined
    if (extra?.openai_responses_supported === true) return 'admin.accounts.openai.responsesStatusAutoSupported'
    if (extra?.openai_responses_supported === false) return 'admin.accounts.openai.responsesStatusAutoUnsupported'
    return 'admin.accounts.openai.responsesStatusAutoUnknown'
  })
  const openAICompactStatusKey = computed(() => {
    const current = account()
    const extra = current?.extra as Record<string, unknown> | undefined
    if (!current || current.platform !== 'openai') return ''
    const mode = typeof extra?.openai_compact_mode === 'string' ? extra.openai_compact_mode : 'auto'
    if (mode === 'force_on') return 'admin.accounts.openai.compactSupported'
    if (mode === 'force_off') return 'admin.accounts.openai.compactUnsupported'
    if (typeof extra?.openai_compact_supported === 'boolean') {
      return extra.openai_compact_supported
        ? 'admin.accounts.openai.compactSupported'
        : 'admin.accounts.openai.compactUnsupported'
    }
    return 'admin.accounts.openai.compactAuto'
  })

  // Presets & base form
  const presetMappings = computed(() => getPresetMappingsByPlatform(account()?.platform || 'anthropic'))
  const tempUnschedPresets = computed(() => [
    {
      label: t('admin.accounts.tempUnschedulable.presets.overloadLabel'),
      rule: {
        error_code: 529,
        keywords: 'overloaded, too many',
        duration_minutes: 60,
        description: t('admin.accounts.tempUnschedulable.presets.overloadDesc'),
      },
    },
    {
      label: t('admin.accounts.tempUnschedulable.presets.rateLimitLabel'),
      rule: {
        error_code: 429,
        keywords: 'rate limit, too many requests',
        duration_minutes: 10,
        description: t('admin.accounts.tempUnschedulable.presets.rateLimitDesc'),
      },
    },
    {
      label: t('admin.accounts.tempUnschedulable.presets.unavailableLabel'),
      rule: {
        error_code: 503,
        keywords: 'unavailable, maintenance',
        duration_minutes: 30,
        description: t('admin.accounts.tempUnschedulable.presets.unavailableDesc'),
      },
    },
  ])
  const defaultBaseUrl = computed(() => {
    const current = account()
    return current ? defaultAPIKeyBaseURL(current.platform) : 'https://api.anthropic.com'
  })
  const mixedChannelWarningMessageText = computed(() => {
    if (mixedChannelWarningDetails.value) {
      return t('admin.accounts.mixedChannelWarning', mixedChannelWarningDetails.value)
    }
    return mixedChannelWarningRawMessage.value
  })

  const form = reactive({
    name: '',
    notes: '',
    proxy_id: null as number | null,
    concurrency: 1 as NumericInputValue,
    load_factor: null as NumericInputValue,
    priority: 1 as NumericInputValue,
    rate_multiplier: 1 as NumericInputValue,
    status: 'active' as 'active' | 'inactive' | 'error',
    group_ids: [] as number[],
    expires_at: null as number | null,
  })

  const statusOptions = computed<Array<{ value: Account['status']; label: string }>>(() => {
    const items: Array<{ value: Account['status']; label: string }> = [
      { value: 'active', label: t('common.active') },
      { value: 'inactive', label: t('common.inactive') },
    ]
    if (form.status === 'error') {
      items.push({ value: 'error', label: t('admin.accounts.status.error') })
    }
    return items
  })

  const expiresAtInput = computed({
    get: () => formatDateTimeLocalInput(form.expires_at),
    set: (value: string) => {
      form.expires_at = parseDateTimeLocalInput(value)
    },
  })

  const tabBadges = computed(() => {
    const acct = account()
    if (!acct) return {}
    return computeAccountFormBadges({
      platform: acct.platform,
      type: acct.type,
      tlsFingerprintEnabled: tlsFingerprintEnabled.value,
      codexPrewarmContinuationEnabled: codexPrewarmContinuationEnabled.value,
      codexFingerprintMode: codexFingerprintMode.value,
      customBaseUrlEnabled: customBaseUrlEnabled.value,
      openaiFlattenNamespacesEnabled: openaiFlattenNamespacesEnabled.value,
      codexCLIOnlyEnabled: codexCLIOnlyEnabled.value,
      planType: editPlanType.value,
      excelBpsEnabled: excelBpsEnabled.value,
      codexThinkingTagNormalizationEnabled: codexThinkingTagNormalizationEnabled.value,
      openAIForceImageAPIEnabled: openAIForceImageAPIEnabled.value,
      openAIResponsesMode: openAIResponsesMode.value,
      openAIEndpointCapabilitiesCount: openAIEndpointCapabilities.value.length,
      openaiPassthroughEnabled: openaiPassthroughEnabled.value,
      openaiResponsesWebSocketV2Mode: openaiResponsesWebSocketV2Mode.value,
      openAILongContextBillingEnabled: openAILongContextBillingEnabled.value,
      openAICompactMode: openAICompactMode.value,
      codexImageToolMode: codexImageToolMode.value,
      autoPause5hDisabled: autoPause5hDisabled.value,
      autoPause5hThreshold: autoPause5hThreshold.value,
      autoPause7dDisabled: autoPause7dDisabled.value,
      autoPause7dThreshold: autoPause7dThreshold.value,
      tempUnschedEnabled: tempUnschedEnabled.value,
      poolModeEnabled: poolModeEnabled.value,
      cpaModeEnabled: cpaModeEnabled.value,
      customErrorCodesEnabled: customErrorCodesEnabled.value,
      headerOverrideEnabled: headerOverrideEnabled.value,
      interceptWarmupRequests: interceptWarmupRequests.value,
      anthropicPassthroughEnabled: anthropicPassthroughEnabled.value,
      hasQuotaLimit: Boolean(editQuotaLimit.value || editQuotaDailyLimit.value || editQuotaWeeklyLimit.value),
      hasAnthropicQuotaControl: Boolean(windowCostEnabled.value || sessionLimitEnabled.value || rpmLimitEnabled.value || sessionIdMaskingEnabled.value || cacheTTLOverrideEnabled.value),
      hasUpstreamRequestIdHeader: Boolean(upstreamRequestIdHeader.value.trim()),
    })
  })

  return {
    allowOverages,
    allowedModels,
    anthropicAPIKeyAuthScheme,
    anthropicPassthroughEnabled,
    antigravityMixedChannelConfirmed,
    antigravityModelMappings,
    antigravityModelRestrictionMode,
    antigravityPresetMappings,
    antigravityProjectId,
    antigravityWhitelistModels,
    autoDisableOnUpstreamInsufficientBalance,
    autoResetCredit,
    autoPause5hDisabled,
    autoPause5hThreshold,
    autoPause7dDisabled,
    autoPause7dThreshold,
    autoPauseOnExpired,
    baseRpm,
    baseUrlHint,
    bedrockPresets,
    cacheTTLOverrideEnabled,
    cacheTTLOverrideTarget,
    codexCLIOnlyAppServerEnabled,
    codexCLIOnlyEnabled, codexRequestCompressionEnabled,
    codexFingerprintMode,
    codexFingerprintModeOptions,
    videoReadMode,
    codexImageToolMode,
    codexPrewarmContinuationEnabled,
    codexThinkingTagNormalizationEnabled,
    codexWebSearchEnabled,
    cpaConcurrencyPerCredential,
    cpaExcludeAbnormalCredentials,
    cpaManagementKey,
    cpaManagementUrl,
    cpaModeEnabled,
    cpaUseBaseUrl,
    customBaseUrl,
    customBaseUrlEnabled,
    customErrorCodeInput,
    customErrorCodesEnabled,
    defaultBaseUrl,
    editApiKey,
    editBaseUrl,
    mediaProtocol,
    editBedrockAccessKeyId,
    editBedrockApiKeyValue,
    editBedrockForceGlobal,
    editBedrockRegion,
    editBedrockSecretAccessKey,
    editBedrockSessionToken,
    editCNAccountMode, ollamaCloudAccountMode,
    editCNAPIProtocol,
    editCNAdaptiveBaseURLs,
    editDailyResetHour,
    editDailyResetMode,
    editOpenCodeAccountMode,
    editOpenCodeProtocolRules,
    editPlanType,
    editQuotaDailyLimit,
    editQuotaLimit,
    editQuotaWeeklyLimit,
    editResetTimezone,
    editVertexClientEmail,
    editVertexLocation,
    editVertexProjectId,
    editWeeklyResetDay,
    editWeeklyResetHour,
    editWeeklyResetMode,
    editZhipuOrganization,
    editZhipuProject,
    excelBpsEnabled,
    expiresAtInput,
    form,
    geminiExplicitCacheUpstream,
    geminiExplicitCacheUpstreamMaxTTL,
    getAntigravityModelMappingKey,
    getModelMappingKey,
    getOpenAICompactModelMappingKey,
    getTempUnschedRuleKey,
    grokClientToolCacheEnabled,
    grokOAuthBaseUrl,
    grokOAuthCustomBaseUrlEnabled,
    headerOverrideCapable,
    headerOverrideEnabled,
    headerOverrideRows,
    interceptWarmupRequests,
    isBedrockAPIKeyMode,
    isOpenAIModelRestrictionDisabled,
    isOpenAIPersonalAccessTokenAccount,
    isSparkShadow,
    isSyncingAntigravityUpstream,
    isTestingCPA,
    loadQuotaNotifyFromExtra,
    loadQuotaNotifyGlobal,
    maxSessions,
    mixedChannelWarningAction,
    mixedChannelWarningDetails,
    mixedChannelWarningMessageText,
    mixedChannelWarningRawMessage,
    mixedScheduling,
    modelMappings,
    modelRestrictionMode,
    openAICompactMode,
    openAICompactModeOptions,
    openAICompactModelMappings,
    openAICompactStatusKey,
    openAIEndpointCapabilities,
    openAIEndpointCapabilityOptions,
    openAIForceImageAPIEnabled,
    openAIImageSizeTiers,
    openAILongContextBillingEnabled,
    openAIIgnoreDefaultServiceTierDowngradeEnabled,
    openAIResponsesMode,
    openAIResponsesModeOptions,
    openAIResponsesStatusKey,
    openAITextGenerationCapabilityEnabled,
    openAIWSModeConcurrencyHintKey,
    openAIWSModeOptions,
    openaiAPIKeyResponsesWebSocketV2Mode,
    openaiFlattenNamespacesEnabled,
    openaiOAuthResponsesWebSocketV2Mode,
    openaiPassthroughEnabled,
    openaiPassthroughModelFilterEnabled,
    openaiResponsesWebSocketV2Mode,
    planTypeOptions,
    poolModeEnabled,
    poolModeRetryCount,
    poolModeRetryStatusCodesInput,
    presetMappings,
    quotaNotifyGlobalEnabled,
    quotaNotifyState,
    resetQuotaNotify,
    rpmLimitEnabled,
    rpmStickyBuffer,
    rpmStrategy,
    selectedErrorCodes,
    sessionIdMaskingEnabled,
    sessionIdleTimeout,
    sessionLimitEnabled,
    showMixedChannelWarning,
    statusOptions,
    submitting,
    tabBadges,
    tempUnschedEnabled,
    tempUnschedPresets,
    tempUnschedRules,
    testCPAConnection,
    tlsFingerprintEnabled,
    tlsFingerprintProfileId,
    tlsFingerprintProfiles,
    umqModeOptions,
    upstreamBillingAutoProbeEnabled,
    upstreamBillingGroupSyncEnabled,
    upstreamBillingRateSyncEnabled,
    upstreamRequestIdHeader,
    userMsgQueueMode,
    webSearchEmulationMode,
    webSearchGlobalEnabled,
    windowCostEnabled,
    windowCostLimit,
    windowCostStickyReserve,
    writeQuotaNotifyToExtra,
  }
}

export type EditAccountFormState = ReturnType<typeof useEditAccountFormState>
