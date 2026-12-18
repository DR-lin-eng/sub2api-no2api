<template>
  <!-- Card 1: Connection, Relay & Fingerprint -->
  <AccountSectionCard
    icon="globe"
    :title="t('admin.accounts.providerSetup.openaiConnectionGroup')"
    :subtitle="t('admin.accounts.providerSetup.openaiConnectionGroupDesc')"
  >
    <!-- OpenAI/Codex OAuth TLS Fingerprint -->
    <div
      v-if="account?.platform === 'openai' && account?.type === 'oauth' && !isSparkShadow"
      class="rounded-lg border border-gray-200 bg-gray-50/50 p-3.5 dark:border-dark-600 dark:bg-dark-900/30"
    >
      <div class="flex items-center justify-between gap-4">
        <div class="min-w-0">
          <label class="input-label mb-0">{{ t('admin.accounts.quotaControl.tlsFingerprint.label') }}</label>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.accounts.quotaControl.tlsFingerprint.hint') }}
          </p>
        </div>
        <Toggle
          v-model="tlsFingerprintEnabled"
          data-testid="edit-openai-tls-fingerprint-toggle"
          :aria-label="t('admin.accounts.quotaControl.tlsFingerprint.label')"
        />
      </div>
      <div v-if="tlsFingerprintEnabled" class="mt-3">
        <select v-model="tlsFingerprintProfileId" class="input">
          <option :value="null">{{ t('admin.accounts.quotaControl.tlsFingerprint.defaultProfile') }}</option>
          <option v-if="tlsFingerprintProfiles.length > 0" :value="-1">{{ t('admin.accounts.quotaControl.tlsFingerprint.randomProfile') }}</option>
          <option v-for="p in tlsFingerprintProfiles" :key="p.id" :value="p.id">{{ p.name }}</option>
        </select>
      </div>
    </div>

    <!-- Codex Prewarm Continuation (OAuth) -->
    <div
      v-if="account?.platform === 'openai' && account?.type === 'oauth'"
      class="flex items-center justify-between gap-4 border-t border-gray-100 pt-4 dark:border-dark-700"
    >
      <div class="min-w-0">
        <label class="input-label mb-0">{{ t('admin.accounts.openai.codexPrewarmContinuation') }}</label>
      </div>
      <Toggle
        v-model="codexPrewarmContinuationEnabled"
        data-testid="edit-codex-prewarm-continuation"
        :aria-label="t('admin.accounts.openai.codexPrewarmContinuation')"
      />
    </div>

    <!-- Codex Fingerprint Convergence (OAuth) -->
    <div
      v-if="account?.platform === 'openai' && account?.type === 'oauth'"
      class="flex flex-col gap-3 border-t border-gray-100 pt-4 dark:border-dark-700 sm:flex-row sm:items-center sm:justify-between"
    >
      <div class="min-w-0 flex-1">
        <label class="input-label mb-0">{{ t('admin.accounts.openai.codexFingerprintMode') }}</label>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          {{ t('admin.accounts.openai.codexFingerprintModeDesc') }}
        </p>
      </div>
      <div class="w-full shrink-0 sm:w-56">
        <Select
          v-model="codexFingerprintMode"
          data-testid="edit-codex-fingerprint-mode-select"
          :options="codexFingerprintModeOptions"
        />
      </div>
    </div>

    <!-- OpenAI/Codex OAuth Custom Relay -->
    <div
      v-if="account?.platform === 'openai' && account?.type === 'oauth'"
      class="rounded-lg border border-gray-200 bg-gray-50/50 p-3.5 dark:border-dark-600 dark:bg-dark-900/30"
    >
      <div class="flex items-center justify-between gap-4">
        <div class="min-w-0">
          <label class="input-label mb-0">{{ t('admin.accounts.quotaControl.customBaseUrl.label') }}</label>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.accounts.quotaControl.customBaseUrl.openaiHint') }}
          </p>
        </div>
        <Toggle
          v-model="customBaseUrlEnabled"
          data-testid="edit-openai-custom-base-url-toggle"
          :aria-pressed="customBaseUrlEnabled"
          :aria-label="t('admin.accounts.quotaControl.customBaseUrl.label')"
        />
      </div>
      <div v-if="customBaseUrlEnabled" class="mt-3">
        <input
          v-model="customBaseUrl"
          data-testid="edit-openai-custom-base-url"
          type="url"
          class="input"
          :placeholder="t('admin.accounts.quotaControl.customBaseUrl.openaiUrlHint')"
        />
      </div>
    </div>

    <!-- OpenAI WS Mode -->
    <div
      v-if="account?.platform === 'openai' && (account?.type === 'oauth' || account?.type === 'setup-token' || account?.type === 'apikey')"
      class="flex flex-col gap-3 border-t border-gray-100 pt-4 dark:border-dark-700 sm:flex-row sm:items-center sm:justify-between"
    >
      <div class="min-w-0 flex-1">
        <label class="input-label mb-0">{{ t('admin.accounts.openai.wsMode') }}</label>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          {{ t('admin.accounts.openai.wsModeDesc') }}
        </p>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          {{ t(openAIWSModeConcurrencyHintKey) }}
        </p>
      </div>
      <div class="w-full shrink-0 sm:w-56">
        <Select v-model="openaiResponsesWebSocketV2Mode" data-testid="edit-openai-ws-mode-select" :options="openAIWSModeOptions" />
      </div>
    </div>

    <!-- OpenAI Auto Passthrough -->
    <div
      v-if="account?.platform === 'openai' && (account?.type === 'oauth' || account?.type === 'setup-token' || account?.type === 'apikey')"
      class="border-t border-gray-100 pt-4 dark:border-dark-700"
    >
      <div class="flex items-center justify-between gap-4">
        <div class="min-w-0">
          <label class="input-label mb-0">{{ t('admin.accounts.openai.oauthPassthrough') }}</label>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.accounts.openai.oauthPassthroughDesc') }}
          </p>
        </div>
        <Toggle
          v-model="openaiPassthroughEnabled"
          :aria-label="t('admin.accounts.openai.oauthPassthrough')"
        />
      </div>
      <OpenAIPassthroughModelFilterField v-if="openaiPassthroughEnabled" v-model="openaiPassthroughModelFilterEnabled" />
    </div>

    <slot name="connection-extra" />
  </AccountSectionCard>

  <!-- Card 2: Models, Images & Tool Compatibility -->
  <AccountSectionCard
    icon="sparkles"
    :title="t('admin.accounts.providerSetup.openaiModelsToolsGroup')"
    :subtitle="t('admin.accounts.providerSetup.openaiModelsToolsGroupDesc')"
  >
    <!-- Flatten Codex Namespace Tools (OAuth) -->
    <div
      v-if="account?.platform === 'openai' && account?.type === 'oauth'"
      class="flex items-center justify-between gap-4"
    >
      <div class="min-w-0">
        <label class="input-label mb-0">{{ t('admin.accounts.openai.flattenNamespaces') }}</label>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          {{ t('admin.accounts.openai.flattenNamespacesDesc') }}
        </p>
      </div>
      <Toggle
        v-model="openaiFlattenNamespacesEnabled"
        data-testid="edit-openai-flatten-namespaces-toggle"
        :aria-pressed="openaiFlattenNamespacesEnabled"
        :aria-label="t('admin.accounts.openai.flattenNamespaces')"
      />
    </div>

    <!-- Codex PAT Web Search -->
    <div
      v-if="isOpenAIPersonalAccessTokenAccount"
      class="flex items-center justify-between gap-4 border-t border-gray-100 pt-4 dark:border-dark-700"
    >
      <div class="min-w-0">
        <label class="input-label mb-0">{{ t('admin.accounts.openai.codexWebSearch') }}</label>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          {{ t('admin.accounts.openai.codexWebSearchDesc') }}
        </p>
      </div>
      <Toggle
        v-model="codexWebSearchEnabled"
        data-testid="codex-pat-web-search"
        :aria-label="t('admin.accounts.openai.codexWebSearch')"
      />
    </div>

    <!-- Normalize Codex Thinking Tags (API Key) -->
    <div
      v-if="account?.platform === 'openai' && account?.type === 'apikey'"
      class="flex items-center justify-between gap-4"
    >
      <div class="min-w-0 flex-1">
        <label class="input-label mb-0">{{ t('admin.accounts.openai.codexThinkingTagNormalization') }}</label>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          {{ t('admin.accounts.openai.codexThinkingTagNormalizationDesc') }}
        </p>
      </div>
      <Toggle
        v-model="codexThinkingTagNormalizationEnabled"
        data-testid="edit-codex-thinking-tag-normalization"
        :aria-label="t('admin.accounts.openai.codexThinkingTagNormalization')"
      />
    </div>

    <!-- Force Images API (API Key) -->
    <div
      v-if="account?.platform === 'openai' && account?.type === 'apikey'"
      class="flex items-center justify-between gap-4 border-t border-gray-100 pt-4 dark:border-dark-700"
    >
      <div class="min-w-0">
        <label class="input-label mb-0">{{ t('admin.accounts.openai.forceImageAPI') }}</label>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          {{ t('admin.accounts.openai.forceImageAPIDesc') }}
        </p>
      </div>
      <Toggle
        v-model="openAIForceImageAPIEnabled"
        data-testid="openai-force-image-api"
        :aria-label="t('admin.accounts.openai.forceImageAPI')"
      />
    </div>

    <OpenAIImageToolPolicy v-model="codexImageToolMode" />

    <VideoReadPolicy
      v-if="!isSparkShadow && (account?.type === 'apikey' || (account?.type === 'oauth' && !isOpenAIPersonalAccessTokenAccount && account.credentials?.auth_mode !== 'agentIdentity' && account.credentials?.auth_mode !== 'siwc'))"
      :api-key="account?.type === 'apikey'"
      v-model="videoReadMode"
    />
    <slot name="models-tools-extra" />

    <!-- Compact Mode & Compact Model Mapping -->
    <div
      v-if="account?.platform === 'openai' && (account?.type === 'oauth' || account?.type === 'setup-token' || account?.type === 'apikey')"
      class="space-y-4 border-t border-gray-100 pt-4 dark:border-dark-700"
    >
      <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div class="min-w-0">
          <label class="input-label mb-0">{{ t('admin.accounts.openai.compactMode') }}</label>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.accounts.openai.compactModeDesc') }}
          </p>
        </div>
        <div class="w-full shrink-0 sm:w-44">
          <Select v-model="openAICompactMode" :options="openAICompactModeOptions" />
        </div>
      </div>
      <div class="rounded-lg bg-gray-50 px-3 py-2 text-xs text-gray-600 dark:bg-dark-700 dark:text-gray-300">
        <span class="font-medium">{{ t(openAICompactStatusKey) }}</span>
        <span
          v-if="account?.extra?.openai_compact_checked_at"
          class="ml-2 text-gray-500 dark:text-gray-400"
        >
          {{ t('admin.accounts.openai.compactLastChecked') }}:
          {{ formatDateTime(new Date(String(account.extra.openai_compact_checked_at))) }}
        </span>
      </div>
      <div>
        <label class="input-label">{{ t('admin.accounts.openai.compactModelMapping') }}</label>
        <p class="input-hint">{{ t('admin.accounts.openai.compactModelMappingDesc') }}</p>
        <div v-if="openAICompactModelMappings.length > 0" class="mb-3 space-y-2">
          <div
            v-for="(mapping, index) in openAICompactModelMappings"
            :key="getOpenAICompactModelMappingKey(mapping)"
            class="flex items-center gap-2"
          >
            <input v-model="mapping.from" type="text" class="input flex-1" :placeholder="t('admin.accounts.fromModel')" />
            <span class="text-gray-400">→</span>
            <input v-model="mapping.to" type="text" class="input flex-1" :placeholder="t('admin.accounts.toModel')" />
            <button type="button" @click="removeOpenAICompactModelMapping(index)" class="text-red-500 hover:text-red-700">
              <Icon name="trash" size="sm" />
            </button>
          </div>
        </div>
        <button type="button" @click="addOpenAICompactModelMapping" class="btn btn-secondary text-sm">
          + {{ t('admin.accounts.addMapping') }}
        </button>
      </div>
    </div>
  </AccountSectionCard>

  <!-- Card 3: Quotas, Billing & Client Protection -->
  <AccountSectionCard
    icon="shield"
    :title="t('admin.accounts.providerSetup.openaiQuotaProtectionGroup')"
    :subtitle="t('admin.accounts.providerSetup.openaiQuotaProtectionGroupDesc')"
  >
    <OpenAIQuotaPauseFields
      v-model:auto-pause5h-disabled="autoPause5hDisabled"
      v-model:auto-pause7d-disabled="autoPause7dDisabled"
      v-model:auto-pause5h-threshold="autoPause5hThreshold"
      v-model:auto-pause7d-threshold="autoPause7dThreshold"
    />

    <OpenAIAutoResetCreditFields
      v-if="account?.type === 'oauth' && !isSparkShadow"
      v-model="autoResetCredit"
      :state="account.extra?.codex_auto_reset_credit_state"
    />

    <div
      v-if="account?.platform === 'openai' && account?.type === 'apikey'"
      class="flex items-center justify-between gap-4 border-t border-gray-100 pt-4 dark:border-dark-700"
    >
      <div class="min-w-0">
        <label class="input-label mb-0">{{ t('admin.accounts.openai.ignoreDefaultServiceTierDowngrade') }}</label>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.accounts.openai.ignoreDefaultServiceTierDowngradeDesc') }}</p>
      </div>
      <Toggle
        v-model="openAIIgnoreDefaultServiceTierDowngradeEnabled"
        data-testid="openai-ignore-default-service-tier-downgrade-toggle"
        :disabled="!isCustomOpenAIBaseUrl(editBaseUrl)"
        :aria-label="t('admin.accounts.openai.ignoreDefaultServiceTierDowngrade')"
      />
    </div>
    <p v-if="account?.platform === 'openai' && account?.type === 'apikey' && !isCustomOpenAIBaseUrl(editBaseUrl)" class="text-xs text-gray-500 dark:text-gray-400">
      {{ t('admin.accounts.openai.ignoreDefaultServiceTierDowngradeCustomBaseUrlHint') }}
    </p>

    <!-- Long-Context Billing -->
    <div
      v-if="account?.platform === 'openai' && !isSparkShadow && (account?.type === 'oauth' || account?.type === 'setup-token' || account?.type === 'apikey')"
      class="flex items-center justify-between gap-4 border-t border-gray-100 pt-4 dark:border-dark-700"
    >
      <div class="min-w-0">
        <label class="input-label mb-0">{{ t('admin.accounts.openai.longContextBilling') }}</label>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          {{ t('admin.accounts.openai.longContextBillingDesc') }}
        </p>
      </div>
      <Toggle
        v-model="openAILongContextBillingEnabled"
        data-testid="openai-long-context-billing-toggle"
        :aria-label="t('admin.accounts.openai.longContextBilling')"
      />
    </div>

    <!-- Codex Official CLI Only (OAuth / SetupToken) -->
    <div v-if="account?.platform === 'openai' && (account?.type === 'oauth' || account?.type === 'setup-token')" class="flex items-center justify-between gap-4 border-t border-gray-100 pt-4 dark:border-dark-700">
      <div class="min-w-0">
        <label class="input-label mb-0">{{ t('admin.accounts.openai.codexRequestCompression') }}</label>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.accounts.openai.codexRequestCompressionDesc') }}</p>
      </div>
      <Toggle v-model="codexRequestCompressionEnabled" :aria-label="t('admin.accounts.openai.codexRequestCompression')" />
    </div>

    <div
      v-if="account?.platform === 'openai' && (account?.type === 'oauth' || account?.type === 'setup-token')"
      class="border-t border-gray-100 pt-4 dark:border-dark-700"
    >
      <div class="flex items-center justify-between gap-4">
        <div class="min-w-0">
          <label class="input-label mb-0">{{ t('admin.accounts.openai.codexCLIOnly') }}</label>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.accounts.openai.codexCLIOnlyDesc') }}
          </p>
        </div>
        <Toggle
          v-model="codexCLIOnlyEnabled"
          :aria-label="t('admin.accounts.openai.codexCLIOnly')"
        />
      </div>
      <div
        v-if="codexCLIOnlyEnabled"
        class="mt-4 flex items-center justify-between gap-4 border-l-2 border-primary-200 pl-4 dark:border-primary-800"
      >
        <div class="min-w-0">
          <label class="input-label mb-0">{{ t('admin.accounts.openai.codexCLIOnlyAppServer') }}</label>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.accounts.openai.codexCLIOnlyAppServerDesc') }}
          </p>
        </div>
        <Toggle
          v-model="codexCLIOnlyAppServerEnabled"
          :aria-label="t('admin.accounts.openai.codexCLIOnlyAppServer')"
        />
      </div>
    </div>

    <!-- Plan Type Override (OAuth non-shadow) -->
    <div
      v-if="account?.platform === 'openai' && account?.type === 'oauth' && !isSparkShadow"
      class="flex flex-col gap-3 border-t border-gray-100 pt-4 dark:border-dark-700 sm:flex-row sm:items-center sm:justify-between"
    >
      <div class="min-w-0">
        <label class="input-label mb-0">{{ t('admin.accounts.openai.planType') }}</label>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          {{ t('admin.accounts.openai.planTypeDesc') }}
        </p>
      </div>
      <div class="w-full shrink-0 sm:w-44">
        <Select v-model="editPlanType" :options="planTypeOptions" />
      </div>
    </div>

    <!-- Excel BPS (OAuth non-shadow non-PAT non-agentIdentity) -->
    <div
      v-if="account?.platform === 'openai' && account?.type === 'oauth' && !isSparkShadow && !isOpenAIPersonalAccessTokenAccount && account?.credentials?.auth_mode !== 'agentIdentity'"
      class="flex items-center justify-between gap-4 border-t border-gray-100 pt-4 dark:border-dark-700"
    >
      <div class="min-w-0">
        <label class="input-label mb-0">{{ t('admin.accounts.openai.excelBpsEnabled') }}</label>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.accounts.openai.excelBpsEnabledDesc') }}</p>
      </div>
      <Toggle
        v-model="excelBpsEnabled"
        data-test="excel-bps-toggle"
        :aria-label="t('admin.accounts.openai.excelBpsEnabled')"
      />
    </div>
  </AccountSectionCard>
</template>

<script setup lang="ts">
import OpenAIAutoResetCreditFields from './OpenAIAutoResetCreditFields.vue'
import VideoReadPolicy from '../VideoReadPolicy.vue'
import OpenAIImageToolPolicy from '../OpenAIImageToolPolicy.vue'
import OpenAIPassthroughModelFilterField from '@/features/admin-accounts/presentation/widgets/OpenAIPassthroughModelFilterField.vue'
import OpenAIQuotaPauseFields from '../OpenAIQuotaPauseFields.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import Select from '@/common/widgets/forms/Select.vue'
import Toggle from '@/common/widgets/forms/Toggle.vue'
import AccountSectionCard from '../AccountSectionCard.vue'
import type {
  EditAccountAdvancedContext,
  EditAccountPolicyContext,
} from '../../accountEditorContext'
import { isCustomOpenAIBaseUrl } from '../../openAIServiceTierBilling'

const props = defineProps<{
  context: EditAccountAdvancedContext
  policy: EditAccountPolicyContext
}>()

const {
  account, editBaseUrl, openAIIgnoreDefaultServiceTierDowngradeEnabled, codexFingerprintMode, codexFingerprintModeOptions, codexPrewarmContinuationEnabled,
  codexThinkingTagNormalizationEnabled, codexCLIOnlyAppServerEnabled, codexCLIOnlyEnabled, codexRequestCompressionEnabled,
  videoReadMode, codexImageToolMode, codexWebSearchEnabled, isOpenAIPersonalAccessTokenAccount, isSparkShadow,
  openAIForceImageAPIEnabled, openAILongContextBillingEnabled, openAIWSModeConcurrencyHintKey,
  openAIWSModeOptions, openaiPassthroughEnabled, openaiPassthroughModelFilterEnabled,
  openaiFlattenNamespacesEnabled, openaiResponsesWebSocketV2Mode, t,
} = props.context

const {
  addOpenAICompactModelMapping, autoPause5hDisabled, autoPause5hThreshold,
  autoResetCredit, autoPause7dDisabled, autoPause7dThreshold, customBaseUrl, customBaseUrlEnabled, editPlanType,
  excelBpsEnabled, formatDateTime, getOpenAICompactModelMappingKey, openAICompactMode,
  openAICompactModeOptions, openAICompactModelMappings, openAICompactStatusKey, planTypeOptions,
  removeOpenAICompactModelMapping, tlsFingerprintEnabled, tlsFingerprintProfileId,
  tlsFingerprintProfiles,
} = props.policy
</script>
