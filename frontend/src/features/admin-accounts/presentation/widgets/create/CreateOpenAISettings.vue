<template>
  <!-- Card 1: Connection, Relay & Fingerprint -->
  <AccountSectionCard
    icon="globe"
    :title="t('admin.accounts.providerSetup.openaiConnectionGroup')"
    :subtitle="t('admin.accounts.providerSetup.openaiConnectionGroupDesc')"
  >
    <!-- OpenAI/Codex OAuth TLS Fingerprint (default ON) -->
    <div
      v-if="form.platform === 'openai' && accountCategory === 'oauth-based'"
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
          data-testid="create-openai-tls-fingerprint-toggle"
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

    <!-- Codex Prewarm Continuation (OAuth only, default ON) -->
    <div
      v-if="form.platform === 'openai' && form.type === 'oauth'"
      class="flex items-center justify-between gap-4 border-t border-gray-100 pt-4 dark:border-dark-700"
    >
      <div class="min-w-0">
        <label class="input-label mb-0">{{ t('admin.accounts.openai.codexPrewarmContinuation') }}</label>
      </div>
      <Toggle
        v-model="codexPrewarmContinuationEnabled"
        data-testid="create-codex-prewarm-continuation"
        :aria-label="t('admin.accounts.openai.codexPrewarmContinuation')"
      />
    </div>

    <!-- Codex Fingerprint Convergence (OAuth only, default 'full') -->
    <div
      v-if="form.platform === 'openai' && form.type === 'oauth'"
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
          data-testid="create-codex-fingerprint-mode-select"
          :options="codexFingerprintModeOptions"
        />
      </div>
    </div>

    <!-- OpenAI/Codex OAuth custom relay -->
    <div
      v-if="form.platform === 'openai' && accountCategory === 'oauth-based'"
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
          data-testid="create-openai-custom-base-url-toggle"
          :aria-pressed="customBaseUrlEnabled"
          :aria-label="t('admin.accounts.quotaControl.customBaseUrl.label')"
        />
      </div>
      <div v-if="customBaseUrlEnabled" class="mt-3">
        <input
          v-model="customBaseUrl"
          data-testid="create-openai-custom-base-url"
          type="url"
          class="input"
          :placeholder="t('admin.accounts.quotaControl.customBaseUrl.openaiUrlHint')"
        />
      </div>
    </div>

    <!-- OpenAI WS Mode -->
    <div
      v-if="form.platform === 'openai' && (accountCategory === 'oauth-based' || accountCategory === 'apikey')"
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
        <Select v-model="openaiResponsesWebSocketV2Mode" :options="openAIWSModeOptions" />
      </div>
    </div>

    <!-- OpenAI Auto Passthrough -->
    <div
      v-if="form.platform === 'openai'"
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

    <!-- OpenAI APIKey Responses API support mode & Endpoint capabilities -->
    <div
      v-if="form.platform === 'openai' && accountCategory === 'apikey'"
      class="space-y-4 border-t border-gray-100 pt-4 dark:border-dark-700"
    >
      <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div class="min-w-0 flex-1">
          <label class="input-label mb-0">{{ t('admin.accounts.openai.responsesMode') }}</label>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.accounts.openai.responsesModeDesc') }}
          </p>
        </div>
        <div class="w-full shrink-0 sm:w-56">
          <Select
            v-model="openAIResponsesMode"
            :options="openAIResponsesModeOptions"
            :disabled="!openAITextGenerationCapabilityEnabled"
            data-testid="openai-responses-mode-select"
          />
        </div>
      </div>
      <p
        v-if="!openAITextGenerationCapabilityEnabled"
        class="rounded-lg bg-amber-50 px-3 py-2 text-xs text-amber-700 dark:bg-amber-900/20 dark:text-amber-300"
        data-testid="openai-responses-mode-not-applicable"
      >
        {{ t('admin.accounts.openai.responsesModeTextDisabledHint') }}
      </p>
      <div>
        <label class="input-label mb-2 block">{{ t('admin.accounts.openai.endpointCapabilities') }}</label>
        <div class="grid grid-cols-1 gap-2 sm:grid-cols-3">
          <label
            v-for="option in openAIEndpointCapabilityOptions"
            :key="option.value"
            class="flex cursor-pointer items-center gap-2 rounded-lg border border-gray-200 px-3 py-2 text-sm dark:border-dark-600"
          >
            <input
              type="checkbox"
              class="rounded border-gray-300 text-primary-600 focus:ring-primary-500 dark:border-dark-500"
              :data-testid="`openai-endpoint-capability-${option.value}`"
              :checked="openAIEndpointCapabilities.includes(option.value)"
              @change="toggleOpenAIEndpointCapability(option.value, $event)"
            />
            <span class="text-gray-700 dark:text-gray-200">{{ option.label }}</span>
          </label>
        </div>
        <p class="input-hint">{{ t('admin.accounts.openai.endpointCapabilitiesDesc') }}</p>
      </div>
    </div>
  </AccountSectionCard>

  <!-- Card 2: Models, Images & Tool Compatibility -->
  <AccountSectionCard
    icon="sparkles"
    :title="t('admin.accounts.providerSetup.openaiModelsToolsGroup')"
    :subtitle="t('admin.accounts.providerSetup.openaiModelsToolsGroupDesc')"
  >
    <!-- Flatten Codex namespace tools (OAuth only) -->
    <div
      v-if="form.platform === 'openai' && form.type === 'oauth'"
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
        data-testid="create-openai-flatten-namespaces-toggle"
        :aria-pressed="openaiFlattenNamespacesEnabled"
        :aria-label="t('admin.accounts.openai.flattenNamespaces')"
      />
    </div>

    <!-- Normalize Codex thinking tags (API Key only) -->
    <div
      v-if="form.platform === 'openai' && form.type === 'apikey'"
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
        data-testid="create-codex-thinking-tag-normalization"
        :aria-label="t('admin.accounts.openai.codexThinkingTagNormalization')"
      />
    </div>

    <!-- Force Images API (API Key only) -->
    <div
      v-if="form.platform === 'openai' && accountCategory === 'apikey'"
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

    <!-- Image Tool Policy & Size Tiers slot -->
    <slot name="models-tools" />

    <!-- Compact Mode & Compact Model Mapping -->
    <div
      v-if="form.platform === 'openai' && (accountCategory === 'oauth-based' || accountCategory === 'apikey')"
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
    <slot name="quota-pause" />

    <div
      v-if="form.platform === 'openai' && accountCategory === 'apikey'"
      class="flex items-center justify-between gap-4 border-t border-gray-100 pt-4 dark:border-dark-700"
    >
      <div class="min-w-0">
        <label class="input-label mb-0">{{ t('admin.accounts.openai.ignoreDefaultServiceTierDowngrade') }}</label>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.accounts.openai.ignoreDefaultServiceTierDowngradeDesc') }}</p>
      </div>
      <Toggle
        v-model="openAIIgnoreDefaultServiceTierDowngradeEnabled"
        data-testid="openai-ignore-default-service-tier-downgrade-toggle"
        :disabled="!isCustomOpenAIBaseUrl(apiKeyBaseUrl)"
        :aria-label="t('admin.accounts.openai.ignoreDefaultServiceTierDowngrade')"
      />
    </div>
    <p v-if="form.platform === 'openai' && accountCategory === 'apikey' && !isCustomOpenAIBaseUrl(apiKeyBaseUrl)" class="text-xs text-gray-500 dark:text-gray-400">
      {{ t('admin.accounts.openai.ignoreDefaultServiceTierDowngradeCustomBaseUrlHint') }}
    </p>

    <!-- Long-context Billing -->
    <div
      v-if="form.platform === 'openai' && (accountCategory === 'oauth-based' || accountCategory === 'apikey')"
      class="flex items-center justify-between gap-4 border-t border-gray-100 pt-4 dark:border-dark-700"
    >
      <div class="min-w-0">
        <label class="input-label mb-0">{{ t('admin.accounts.openai.longContextBilling') }}</label>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          {{ t('admin.accounts.openai.longContextBillingDesc') }}
        </p>
      </div>
      <Toggle
        :model-value="openAILongContextBillingEnabled"
        data-testid="openai-long-context-billing-toggle"
        :aria-label="t('admin.accounts.openai.longContextBilling')"
        @update:model-value="toggleOpenAILongContextBilling"
      />
    </div>

    <!-- Codex Official CLI Only (OAuth) -->
    <div v-if="form.platform === 'openai' && accountCategory === 'oauth-based'" class="flex items-center justify-between gap-4 border-t border-gray-100 pt-4 dark:border-dark-700">
      <div class="min-w-0">
        <label class="input-label mb-0">{{ t('admin.accounts.openai.codexRequestCompression') }}</label>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.accounts.openai.codexRequestCompressionDesc') }}</p>
      </div>
      <Toggle v-model="codexRequestCompressionEnabled" :aria-label="t('admin.accounts.openai.codexRequestCompression')" />
    </div>

    <div
      v-if="form.platform === 'openai' && accountCategory === 'oauth-based'"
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

    <slot name="oauth-extra" />
  </AccountSectionCard>
</template>

<script setup lang="ts">
import OpenAIPassthroughModelFilterField from '@/features/admin-accounts/presentation/widgets/OpenAIPassthroughModelFilterField.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import Select from '@/common/widgets/forms/Select.vue'
import Toggle from '@/common/widgets/forms/Toggle.vue'
import AccountSectionCard from '../AccountSectionCard.vue'
import type { CreateAccountAdvancedContext } from '../../accountEditorContext'
import { isCustomOpenAIBaseUrl } from '../../openAIServiceTierBilling'

const props = defineProps<{ context: CreateAccountAdvancedContext }>()
const {
  accountCategory, addOpenAICompactModelMapping, apiKeyBaseUrl, openAIIgnoreDefaultServiceTierDowngradeEnabled, codexFingerprintMode, codexFingerprintModeOptions,
  codexPrewarmContinuationEnabled, codexThinkingTagNormalizationEnabled,
  codexCLIOnlyAppServerEnabled, codexCLIOnlyEnabled, codexRequestCompressionEnabled, customBaseUrl, customBaseUrlEnabled, form,
  getOpenAICompactModelMappingKey, openAICompactMode, openAICompactModeOptions,
  openAICompactModelMappings, openAIEndpointCapabilities, openAIEndpointCapabilityOptions,
  openAIForceImageAPIEnabled, openAILongContextBillingEnabled, openAIResponsesMode,
  openAIResponsesModeOptions, openAITextGenerationCapabilityEnabled, openAIWSModeConcurrencyHintKey,
  openAIWSModeOptions, openaiPassthroughEnabled, openaiPassthroughModelFilterEnabled,
  openaiFlattenNamespacesEnabled, openaiResponsesWebSocketV2Mode, removeOpenAICompactModelMapping,
  t, tlsFingerprintEnabled, tlsFingerprintProfileId, tlsFingerprintProfiles,
  toggleOpenAIEndpointCapability, toggleOpenAILongContextBilling,
} = props.context
</script>
