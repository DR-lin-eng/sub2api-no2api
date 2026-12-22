import { readVideoReadMode } from '../videoReadPolicy'
import { isCustomOpenAIBaseUrl } from '../openAIServiceTierBilling'
import { readAutoResetCredit } from '../accountAutoResetCredit'
import type { Account, OpenAICompactMode, OpenAIResponsesMode } from '@/types'
import { defaultAPIKeyBaseURL, defaultOpenCodeProtocolRules } from '@/core/constants/account'
import { OPENAI_WS_MODE_OFF, resolveOpenAIWSModeFromExtra } from '@/core/utils/openaiWsMode'
import {
  geminiExplicitCacheUpstreamFor,
  geminiExplicitCacheUpstreamMaxTTLFor,
  grokClientToolCacheEnabledFor,
} from '../accountEditorFlags'
import {
  DEFAULT_POOL_MODE_RETRY_COUNT,
  formatPoolModeRetryStatusCodes,
  isOpenAIPersonalAccessTokenCredentials,
  normalizeCodexFingerprintMode,
  normalizePoolModeRetryCount,
  parseTempUnschedRules,
  readCodexWebSearchEnabled,
  readOpenAIEndpointCapabilities,
} from '../accountFormPolicy'
import {
  HEADER_OVERRIDES_CREDENTIAL_KEY,
  HEADER_OVERRIDE_ENABLED_CREDENTIAL_KEY,
  UPSTREAM_REQUEST_ID_HEADER_EXTRA_KEY,
  isCustomGrokBaseUrl,
  isHeaderOverrideCapable,
  readPlanType,
  splitHeaderOverridesObject,
} from '../credentialsBuilder'
import { supportsAccountQuota } from '../accountQuota'
import { hydrateCNAccountEditor } from '../hydrateCNAccountEditor'
import { mediaProtocolFromCredentials } from '../seedance'
import { readOpenAIImageSizeTiers } from '../openaiImageSizeTiers'
import { splitModelMappingObject } from './useModelWhitelist'
import {
  GROK_CLIENT_TOOL_CACHE_EXTRA_KEY,
  MAX_CPA_CONCURRENCY_PER_CREDENTIAL,
  type EditAccountFormState,
} from './useEditAccountFormState'

function normalizeOpenAIResponsesMode(mode: unknown): OpenAIResponsesMode {
  if (mode === 'force_responses' || mode === 'force_chat_completions') {
    return mode
  }
  return 'auto'
}

function normalizeTLSFingerprintProfileID(value: unknown): number | null {
  if (value === null || value === undefined || value === '') return null
  const parsed = typeof value === 'number' ? value : Number(value)
  if (!Number.isInteger(parsed) || (parsed !== -1 && parsed <= 0)) return null
  return parsed
}

function loadModelRestrictionFromMapping(state: EditAccountFormState, rawMapping?: Record<string, unknown>) {
  const parsed = splitModelMappingObject(rawMapping)
  state.allowedModels.value = parsed.allowedModels
  state.modelMappings.value = parsed.modelMappings
  state.modelRestrictionMode.value =
    parsed.modelMappings.length > 0 && parsed.allowedModels.length === 0
      ? 'mapping'
      : 'whitelist'
}

function syncOpenAIFields(
  state: EditAccountFormState,
  newAccount: Account,
  credentials: Record<string, unknown> | undefined,
  extra: Record<string, unknown> | undefined,
) {
  state.openaiPassthroughEnabled.value = false
  state.openaiPassthroughModelFilterEnabled.value = false
  state.openAIImageSizeTiers.value = readOpenAIImageSizeTiers(extra)
  state.openaiFlattenNamespacesEnabled.value = false
  state.openAILongContextBillingEnabled.value = false
  state.openAIIgnoreDefaultServiceTierDowngradeEnabled.value = false
  state.editPlanType.value = ''
  state.openAICompactMode.value = 'auto'
  state.openAIResponsesMode.value = 'auto'
  state.openAIEndpointCapabilities.value = ['chat_completions', 'embeddings', 'decisions']
  state.openAIForceImageAPIEnabled.value = false
  state.codexWebSearchEnabled.value = true
  state.openAICompactModelMappings.value = []
  state.openaiOAuthResponsesWebSocketV2Mode.value = OPENAI_WS_MODE_OFF
  state.openaiAPIKeyResponsesWebSocketV2Mode.value = OPENAI_WS_MODE_OFF
  state.codexFingerprintMode.value = 'off'
  state.codexPrewarmContinuationEnabled.value = false
  state.codexCLIOnlyEnabled.value = false
  state.codexRequestCompressionEnabled.value = true
  state.codexCLIOnlyAppServerEnabled.value = false
  state.codexThinkingTagNormalizationEnabled.value = false
  const videoReadMode = readVideoReadMode(extra)
  state.videoReadMode.value = newAccount.type === 'apikey' && videoReadMode === 'inherit' ? 'disabled' : videoReadMode
  state.codexImageToolMode.value = 'inherit'

  if (
    newAccount.platform !== 'openai' ||
    (newAccount.type !== 'oauth' && newAccount.type !== 'setup-token' && newAccount.type !== 'apikey')
  ) {
    return
  }

  state.openaiPassthroughEnabled.value = extra?.openai_passthrough === true || extra?.openai_oauth_passthrough === true
  state.openaiPassthroughModelFilterEnabled.value = extra?.openai_passthrough_model_filter === true
  state.openaiFlattenNamespacesEnabled.value =
    newAccount.type === 'oauth' && extra?.openai_responses_flatten_namespaces === true
  state.openAILongContextBillingEnabled.value = extra?.openai_long_context_billing_enabled === true
  state.editPlanType.value = newAccount.type === 'oauth' ? readPlanType(credentials) : ''
  state.openAICompactMode.value = (extra?.openai_compact_mode as OpenAICompactMode) || 'auto'

  if (newAccount.type === 'apikey') {
    state.openAIResponsesMode.value = normalizeOpenAIResponsesMode(extra?.openai_responses_mode)
    state.openAIForceImageAPIEnabled.value = extra?.openai_force_image_api === true
    state.openAIEndpointCapabilities.value = readOpenAIEndpointCapabilities(credentials)
    if (!state.openAITextGenerationCapabilityEnabled.value) {
      state.openAIResponsesMode.value = 'auto'
    }
  }

  const codexImageGenerationBridgeValue = typeof extra?.codex_image_generation_bridge === 'boolean'
    ? extra.codex_image_generation_bridge
    : extra?.codex_image_generation_bridge_enabled
  if (extra?.codex_image_generation_explicit_tool_policy === 'strip') {
    state.codexImageToolMode.value = 'block'
  } else if (codexImageGenerationBridgeValue === true) {
    state.codexImageToolMode.value = 'enabled'
  } else if (codexImageGenerationBridgeValue === false) {
    state.codexImageToolMode.value = 'disabled'
  }

  state.openaiOAuthResponsesWebSocketV2Mode.value = resolveOpenAIWSModeFromExtra(extra, {
    modeKey: 'openai_oauth_responses_websockets_v2_mode',
    enabledKey: 'openai_oauth_responses_websockets_v2_enabled',
    fallbackEnabledKeys: ['responses_websockets_v2_enabled', 'openai_ws_enabled'],
    defaultMode: OPENAI_WS_MODE_OFF,
  })
  state.openaiAPIKeyResponsesWebSocketV2Mode.value = resolveOpenAIWSModeFromExtra(extra, {
    modeKey: 'openai_apikey_responses_websockets_v2_mode',
    enabledKey: 'openai_apikey_responses_websockets_v2_enabled',
    fallbackEnabledKeys: ['responses_websockets_v2_enabled', 'openai_ws_enabled'],
    defaultMode: OPENAI_WS_MODE_OFF,
  })
  state.codexFingerprintMode.value = newAccount.type === 'oauth'
    ? normalizeCodexFingerprintMode(extra?.codex_fingerprint_mode)
    : 'off'
  state.codexPrewarmContinuationEnabled.value = newAccount.type === 'oauth' && extra?.codex_prewarm_continuation_enabled === true
  state.codexThinkingTagNormalizationEnabled.value = newAccount.type === 'apikey' && extra?.codex_thinking_tag_normalization_enabled === true

  if (newAccount.type === 'oauth' || newAccount.type === 'setup-token') {
    state.codexCLIOnlyEnabled.value = extra?.codex_cli_only === true
    state.codexRequestCompressionEnabled.value = extra?.codex_request_compression_enabled !== false
    state.codexCLIOnlyAppServerEnabled.value = extra?.codex_cli_only_allow_app_server === true
  }

  const excelBpsEligible =
    newAccount.type === 'oauth' &&
    newAccount.parent_account_id == null &&
    !isOpenAIPersonalAccessTokenCredentials(credentials) &&
    credentials?.auth_mode !== 'agentIdentity' &&
    credentials?.auth_mode !== 'siwc'
  state.excelBpsEnabled.value = excelBpsEligible && (
    typeof extra?.excel_bps_enabled === 'boolean'
      ? extra.excel_bps_enabled
      : extra?.openai_excel_bps === true
  )

  if (newAccount.type === 'oauth' && isOpenAIPersonalAccessTokenCredentials(credentials)) {
    state.codexWebSearchEnabled.value = readCodexWebSearchEnabled(credentials)
  }

  const compactMappings = credentials?.compact_model_mapping as Record<string, string> | undefined
  if (compactMappings && typeof compactMappings === 'object') {
    state.openAICompactModelMappings.value = Object.entries(compactMappings).map(([from, to]) => ({ from, to }))
  }
}

function syncQuotaLimits(
  state: EditAccountFormState,
  newAccount: Account,
  extra: Record<string, unknown> | undefined,
) {
  if (supportsAccountQuota(newAccount.type)) {
    const quotaVal = extra?.quota_limit as number | undefined
    state.editQuotaLimit.value = quotaVal && quotaVal > 0 ? quotaVal : null
    const dailyVal = extra?.quota_daily_limit as number | undefined
    state.editQuotaDailyLimit.value = dailyVal && dailyVal > 0 ? dailyVal : null
    const weeklyVal = extra?.quota_weekly_limit as number | undefined
    state.editQuotaWeeklyLimit.value = weeklyVal && weeklyVal > 0 ? weeklyVal : null
    state.editDailyResetMode.value = (extra?.quota_daily_reset_mode as 'rolling' | 'fixed') || null
    state.editDailyResetHour.value = (extra?.quota_daily_reset_hour as number) ?? null
    state.editWeeklyResetMode.value = (extra?.quota_weekly_reset_mode as 'rolling' | 'fixed') || null
    state.editWeeklyResetDay.value = (extra?.quota_weekly_reset_day as number) ?? null
    state.editWeeklyResetHour.value = (extra?.quota_weekly_reset_hour as number) ?? null
    state.editResetTimezone.value = (extra?.quota_reset_timezone as string) || null
    state.loadQuotaNotifyFromExtra(extra)
    return
  }
  state.editQuotaLimit.value = null
  state.editQuotaDailyLimit.value = null
  state.editQuotaWeeklyLimit.value = null
  state.editDailyResetMode.value = null
  state.editDailyResetHour.value = null
  state.editWeeklyResetMode.value = null
  state.editWeeklyResetDay.value = null
  state.editWeeklyResetHour.value = null
  state.editResetTimezone.value = null
  state.resetQuotaNotify()
}

function syncAntigravityMappings(
  state: EditAccountFormState,
  newAccount: Account,
  credentials: Record<string, unknown> | undefined,
) {
  state.antigravityModelRestrictionMode.value = 'mapping'
  state.antigravityWhitelistModels.value = []
  if (newAccount.platform !== 'antigravity') {
    state.antigravityModelMappings.value = []
    return
  }

  const rawAgMapping = credentials?.model_mapping as Record<string, string> | undefined
  if (rawAgMapping && typeof rawAgMapping === 'object') {
    state.antigravityModelMappings.value = Object.entries(rawAgMapping).map(([from, to]) => ({ from, to }))
    return
  }

  const rawWhitelist = credentials?.model_whitelist
  if (Array.isArray(rawWhitelist) && rawWhitelist.length > 0) {
    state.antigravityModelMappings.value = rawWhitelist
      .map((v) => String(v).trim())
      .filter((v) => v.length > 0)
      .map((m) => ({ from: m, to: m }))
    return
  }
  state.antigravityModelMappings.value = []
}

function loadQuotaControlSettings(state: EditAccountFormState, account: Account) {
  const extra = account.extra as Record<string, unknown> | undefined
  state.windowCostEnabled.value = false
  state.windowCostLimit.value = null
  state.windowCostStickyReserve.value = null
  state.sessionLimitEnabled.value = false
  state.maxSessions.value = null
  state.sessionIdleTimeout.value = null
  state.rpmLimitEnabled.value = false
  state.baseRpm.value = null
  state.rpmStrategy.value = 'tiered'
  state.rpmStickyBuffer.value = null
  state.userMsgQueueMode.value = ''
  state.tlsFingerprintEnabled.value = false
  state.tlsFingerprintProfileId.value = null
  state.sessionIdMaskingEnabled.value = false
  state.cacheTTLOverrideEnabled.value = false
  state.cacheTTLOverrideTarget.value = '5m'
  state.customBaseUrlEnabled.value = false
  state.customBaseUrl.value = ''

  const oauthOrSetupEligible =
    (account.platform === 'anthropic' && (account.type === 'oauth' || account.type === 'setup-token')) ||
    (account.platform === 'openai' && account.type === 'oauth')

  if (oauthOrSetupEligible) {
    state.tlsFingerprintEnabled.value = account.enable_tls_fingerprint === true || extra?.enable_tls_fingerprint === true
    const storedProfileID = account.tls_fingerprint_profile_id ?? extra?.tls_fingerprint_profile_id
    state.tlsFingerprintProfileId.value = normalizeTLSFingerprintProfileID(storedProfileID)

    const storedCustomBaseUrlEnabled =
      account.custom_base_url_enabled === true || extra?.custom_base_url_enabled === true
    if (storedCustomBaseUrlEnabled) {
      state.customBaseUrlEnabled.value = true
      const rawCustomUrl = account.custom_base_url ?? (typeof extra?.custom_base_url === 'string' ? extra.custom_base_url : '')
      state.customBaseUrl.value = rawCustomUrl || ''
    }
  }

  if (account.platform !== 'anthropic' || (account.type !== 'oauth' && account.type !== 'setup-token')) {
    return
  }

  if (account.window_cost_limit != null && account.window_cost_limit > 0) {
    state.windowCostEnabled.value = true
    state.windowCostLimit.value = account.window_cost_limit
    state.windowCostStickyReserve.value = account.window_cost_sticky_reserve ?? 10
  }
  if (account.max_sessions != null && account.max_sessions > 0) {
    state.sessionLimitEnabled.value = true
    state.maxSessions.value = account.max_sessions
    state.sessionIdleTimeout.value = account.session_idle_timeout_minutes ?? 5
  }
  if (account.base_rpm != null && account.base_rpm > 0) {
    state.rpmLimitEnabled.value = true
    state.baseRpm.value = account.base_rpm
    state.rpmStrategy.value = (account.rpm_strategy as 'tiered' | 'sticky_exempt') || 'tiered'
    state.rpmStickyBuffer.value = account.rpm_sticky_buffer ?? null
  }
  state.userMsgQueueMode.value = account.user_msg_queue_mode ?? ''
  if (account.session_id_masking_enabled === true) {
    state.sessionIdMaskingEnabled.value = true
  }
  if (account.cache_ttl_override_enabled === true) {
    state.cacheTTLOverrideEnabled.value = true
    state.cacheTTLOverrideTarget.value = account.cache_ttl_override_target || '5m'
  }
}

function syncProviderCredentials(
  state: EditAccountFormState,
  newAccount: Account,
  credentials: Record<string, unknown> | undefined,
) {
  state.mediaProtocol.value = newAccount.platform === 'multimodal' ? mediaProtocolFromCredentials(credentials) : 'relay'
  if (newAccount.type === 'apikey' && credentials) {
    const platformDefaultUrl = defaultAPIKeyBaseURL(newAccount.platform)
    const cnState = hydrateCNAccountEditor(newAccount.platform, credentials)
    if (cnState) {
      state.editCNAccountMode.value = cnState.accountMode
  state.ollamaCloudAccountMode.value = credentials.account_mode === 'ollama_credits' ? 'ollama_credits' : 'ollama_legacy'
      state.editOpenCodeAccountMode.value = cnState.openCodeAccountMode
      state.editCNAPIProtocol.value = cnState.protocol
      state.editCNAdaptiveBaseURLs.value = cnState.adaptiveBaseURLs
      state.editOpenCodeProtocolRules.value = cnState.openCodeProtocolRules
      state.editZhipuOrganization.value = cnState.zhipuOrganization
      state.editZhipuProject.value = cnState.zhipuProject
      state.editBaseUrl.value = cnState.baseURL
    } else {
      const storedBaseUrl = typeof credentials.base_url === 'string' ? credentials.base_url.trim() : ''
      state.editBaseUrl.value = storedBaseUrl || platformDefaultUrl
    }

    loadModelRestrictionFromMapping(state, credentials.model_mapping as Record<string, unknown> | undefined)
    const legacy = newAccount.extra?.allowed_models
    if (
      (newAccount.platform === 'typesafe' || newAccount.platform === 'ollama_cloud') &&
      !state.allowedModels.value.length && !state.modelMappings.value.length &&
      Array.isArray(legacy) && legacy.every((id): id is string => typeof id === 'string')
    ) {
      state.allowedModels.value = [...new Set(legacy.map(id => id.trim()).filter(Boolean))]
    }

    state.poolModeEnabled.value = credentials.pool_mode === true
    state.poolModeRetryCount.value = normalizePoolModeRetryCount(
      Number(credentials.pool_mode_retry_count ?? DEFAULT_POOL_MODE_RETRY_COUNT)
    )
    state.poolModeRetryStatusCodesInput.value = formatPoolModeRetryStatusCodes(credentials.pool_mode_retry_status_codes)

    state.cpaModeEnabled.value = credentials.cpa_mode === true
    state.cpaUseBaseUrl.value = typeof credentials.cpa_management_url !== 'string' || !credentials.cpa_management_url.trim()
    state.cpaManagementUrl.value = state.cpaUseBaseUrl.value ? '' : (credentials.cpa_management_url as string)
    const storedCPAConcurrency = Number(credentials.cpa_concurrency_per_credential ?? 10)
    state.cpaConcurrencyPerCredential.value = Number.isInteger(storedCPAConcurrency) && storedCPAConcurrency > 0
      ? Math.min(storedCPAConcurrency, MAX_CPA_CONCURRENCY_PER_CREDENTIAL)
      : 10
    state.cpaExcludeAbnormalCredentials.value = credentials.cpa_exclude_abnormal_credentials === true
    state.cpaManagementKey.value = ''

    state.customErrorCodesEnabled.value = credentials.custom_error_codes_enabled === true
    const existingErrorCodes = credentials.custom_error_codes as number[] | undefined
    state.selectedErrorCodes.value = Array.isArray(existingErrorCodes) ? [...existingErrorCodes] : []
    return
  }

  if (newAccount.type === 'bedrock' && credentials) {
    const authMode = (credentials.auth_mode as string) || 'sigv4'
    state.editBedrockRegion.value = (credentials.aws_region as string) || ''
    state.editBedrockForceGlobal.value = (credentials.aws_force_global as string) === 'true'
    if (authMode === 'apikey') {
      state.editBedrockApiKeyValue.value = ''
    } else {
      state.editBedrockAccessKeyId.value = (credentials.aws_access_key_id as string) || ''
      state.editBedrockSecretAccessKey.value = ''
      state.editBedrockSessionToken.value = ''
    }
    state.poolModeEnabled.value = credentials.pool_mode === true
    const retryCount = credentials.pool_mode_retry_count
    state.poolModeRetryCount.value = typeof retryCount === 'number' && retryCount >= 0
      ? retryCount
      : DEFAULT_POOL_MODE_RETRY_COUNT
    state.poolModeRetryStatusCodesInput.value = formatPoolModeRetryStatusCodes(credentials.pool_mode_retry_status_codes)

    const bedrockExtra = (newAccount.extra as Record<string, unknown>) || {}
    state.editQuotaLimit.value = typeof bedrockExtra.quota_limit === 'number' ? bedrockExtra.quota_limit : null
    state.editQuotaDailyLimit.value = typeof bedrockExtra.quota_daily_limit === 'number' ? bedrockExtra.quota_daily_limit : null
    state.editQuotaWeeklyLimit.value = typeof bedrockExtra.quota_weekly_limit === 'number' ? bedrockExtra.quota_weekly_limit : null
    state.loadQuotaNotifyFromExtra(bedrockExtra)
    loadModelRestrictionFromMapping(state, credentials.model_mapping as Record<string, unknown> | undefined)
    return
  }

  if (newAccount.type === 'upstream' && credentials) {
    state.editBaseUrl.value = (credentials.base_url as string) || ''
    return
  }

  if (
    (newAccount.platform === 'gemini' || newAccount.platform === 'anthropic') &&
    newAccount.type === 'service_account' &&
    credentials
  ) {
    state.editVertexProjectId.value = (credentials.project_id as string) || ''
    state.editVertexClientEmail.value = (credentials.client_email as string) || ''
    state.editVertexLocation.value = (credentials.location as string) || (credentials.vertex_location as string) || 'us-central1'
    loadModelRestrictionFromMapping(state, credentials.model_mapping as Record<string, unknown> | undefined)
    return
  }

  state.editBaseUrl.value = defaultAPIKeyBaseURL(newAccount.platform)
  if ((newAccount.platform === 'openai' || newAccount.platform === 'grok') && credentials) {
    loadModelRestrictionFromMapping(state, credentials.model_mapping as Record<string, unknown> | undefined)
  } else {
    state.modelRestrictionMode.value = 'whitelist'
    state.modelMappings.value = []
    state.allowedModels.value = []
  }
  state.poolModeEnabled.value = false
  state.poolModeRetryCount.value = DEFAULT_POOL_MODE_RETRY_COUNT
  state.poolModeRetryStatusCodesInput.value = ''
  state.cpaModeEnabled.value = false
  state.cpaUseBaseUrl.value = true
  state.cpaManagementUrl.value = ''
  state.cpaManagementKey.value = ''
  state.cpaConcurrencyPerCredential.value = 10
  state.cpaExcludeAbnormalCredentials.value = false
  state.customErrorCodesEnabled.value = false
  state.selectedErrorCodes.value = []
}

export function syncEditAccountFormFromAccount(state: EditAccountFormState, newAccount: Account | null) {
  if (!newAccount) return

  state.antigravityMixedChannelConfirmed.value = false
  state.showMixedChannelWarning.value = false
  state.mixedChannelWarningDetails.value = null
  state.mixedChannelWarningRawMessage.value = ''
  state.mixedChannelWarningAction.value = null

  state.form.name = newAccount.name
  state.form.notes = newAccount.notes || ''
  state.form.proxy_id = newAccount.proxy_id
  state.form.concurrency = newAccount.concurrency
  state.form.load_factor = newAccount.load_factor ?? null
  state.form.priority = newAccount.priority
  state.form.rate_multiplier = newAccount.rate_multiplier ?? 1
  state.form.status =
    newAccount.status === 'active' || newAccount.status === 'inactive' || newAccount.status === 'error'
      ? newAccount.status
      : 'active'
  state.form.group_ids = newAccount.group_ids || []
  state.form.expires_at = newAccount.expires_at ?? null

  const credentials = newAccount.credentials as Record<string, unknown> | undefined
  const extra = newAccount.extra as Record<string, unknown> | undefined

  state.interceptWarmupRequests.value = credentials?.intercept_warmup_requests === true
  state.autoPauseOnExpired.value = newAccount.auto_pause_on_expired === true
  state.editVertexProjectId.value = ''
  state.editVertexClientEmail.value = ''
  state.editVertexLocation.value = 'us-central1'
  state.editZhipuOrganization.value = ''
  state.editZhipuProject.value = ''
  state.editOpenCodeProtocolRules.value = defaultOpenCodeProtocolRules('go')
  state.antigravityProjectId.value =
    newAccount.platform === 'antigravity' &&
    newAccount.type === 'oauth' &&
    typeof credentials?.antigravity_project_id === 'string'
      ? credentials.antigravity_project_id.trim()
      : ''

  state.excelBpsEnabled.value = false
  state.mixedScheduling.value = extra?.mixed_scheduling === true
  state.allowOverages.value = extra?.allow_overages === true
  state.autoResetCredit.value = readAutoResetCredit(extra)
  state.autoPause5hThreshold.value = typeof extra?.auto_pause_5h_threshold === 'number' ? extra.auto_pause_5h_threshold * 100 : null
  state.autoPause7dThreshold.value = typeof extra?.auto_pause_7d_threshold === 'number' ? extra.auto_pause_7d_threshold * 100 : null
  state.autoPause5hDisabled.value = extra?.auto_pause_5h_disabled === true
  state.autoPause7dDisabled.value = extra?.auto_pause_7d_disabled === true
  state.upstreamBillingAutoProbeEnabled.value = extra?.upstream_billing_probe_enabled === true
  state.upstreamBillingRateSyncEnabled.value =
    state.upstreamBillingAutoProbeEnabled.value && extra?.upstream_billing_rate_sync_enabled === true
  state.upstreamBillingGroupSyncEnabled.value =
    state.upstreamBillingAutoProbeEnabled.value && extra?.upstream_billing_group_sync_enabled === true
  state.autoDisableOnUpstreamInsufficientBalance.value = extra?.auto_disable_on_upstream_insufficient_balance === true

  state.anthropicPassthroughEnabled.value = false
  state.anthropicAPIKeyAuthScheme.value = 'x_api_key'
  state.webSearchEmulationMode.value = 'default'

  syncOpenAIFields(state, newAccount, credentials, extra)

  if (newAccount.platform === 'anthropic' && newAccount.type === 'apikey') {
    state.anthropicPassthroughEnabled.value = extra?.anthropic_passthrough === true
    state.anthropicAPIKeyAuthScheme.value = extra?.anthropic_apikey_auth_scheme === 'authorization_bearer'
      ? 'authorization_bearer'
      : 'x_api_key'
  }
  if ((newAccount.platform === 'anthropic' || newAccount.platform === 'openai') && newAccount.type === 'apikey') {
    const wsVal = extra?.web_search_emulation
    if (wsVal === 'enabled' || wsVal === 'disabled') {
      state.webSearchEmulationMode.value = wsVal
    } else if (wsVal === true) {
      state.webSearchEmulationMode.value = 'enabled'
    } else {
      state.webSearchEmulationMode.value = 'default'
    }
  }

  syncQuotaLimits(state, newAccount, extra)
  syncAntigravityMappings(state, newAccount, credentials)
  loadQuotaControlSettings(state, newAccount)

  state.tempUnschedEnabled.value = credentials?.temp_unschedulable_enabled === true
  state.tempUnschedRules.value = parseTempUnschedRules(credentials?.temp_unschedulable_rules)

  state.headerOverrideEnabled.value = false
  state.headerOverrideRows.value = []
  if (credentials && isHeaderOverrideCapable(newAccount.platform, newAccount.type)) {
    state.headerOverrideEnabled.value = credentials[HEADER_OVERRIDE_ENABLED_CREDENTIAL_KEY] === true
    state.headerOverrideRows.value = splitHeaderOverridesObject(credentials[HEADER_OVERRIDES_CREDENTIAL_KEY])
  }

  state.grokOAuthCustomBaseUrlEnabled.value = false
  state.grokOAuthBaseUrl.value = ''
  state.grokClientToolCacheEnabled.value = grokClientToolCacheEnabledFor(newAccount, GROK_CLIENT_TOOL_CACHE_EXTRA_KEY)
  state.geminiExplicitCacheUpstream.value = geminiExplicitCacheUpstreamFor(newAccount)
  state.geminiExplicitCacheUpstreamMaxTTL.value = geminiExplicitCacheUpstreamMaxTTLFor(newAccount)
  state.upstreamRequestIdHeader.value = typeof extra?.[UPSTREAM_REQUEST_ID_HEADER_EXTRA_KEY] === 'string'
    ? (extra[UPSTREAM_REQUEST_ID_HEADER_EXTRA_KEY] as string).trim()
    : ''
  if (newAccount.platform === 'grok' && newAccount.type === 'oauth' && credentials && isCustomGrokBaseUrl(credentials.base_url)) {
    state.grokOAuthCustomBaseUrlEnabled.value = true
    state.grokOAuthBaseUrl.value = (credentials.base_url as string).trim()
  }

  syncProviderCredentials(state, newAccount, credentials)
  state.openAIIgnoreDefaultServiceTierDowngradeEnabled.value =
    newAccount.platform === 'openai' && newAccount.type === 'apikey' &&
    isCustomOpenAIBaseUrl(state.editBaseUrl.value) && extra?.openai_ignore_default_service_tier_downgrade === true
  state.editApiKey.value = ''
}
