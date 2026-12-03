<template>
  <div class="space-y-5">
    <div class="grid grid-cols-1 gap-5 lg:grid-cols-2">
      <div class="flex items-center justify-between rounded-lg border border-gray-100 p-4 dark:border-dark-700">
        <div>
          <p class="text-sm font-medium text-gray-900 dark:text-white">{{ t('admin.riskControl.enabled') }}</p>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.riskControl.enabledHint') }}</p>
        </div>
        <Toggle v-model="draftForm.enabled" />
      </div>
      <div>
        <label class="input-label">{{ t('admin.riskControl.mode') }}</label>
        <Select v-model="draftForm.mode" :options="modeOptions" />
        <p class="mt-2 text-xs leading-5 text-gray-500 dark:text-gray-400">{{ modeDescription(draftForm.mode) }}</p>
      </div>
      <div class="space-y-2">
        <ModerationEngineSelect
          :model-value="draftForm.engine"
          @update:model-value="emit('switch-engine', $event)"
        />
        <div
          v-if="draftForm.engine === 'typesafe'"
          class="flex items-start gap-2 rounded-lg border border-sky-200 bg-sky-50 px-3 py-2 text-xs text-sky-700 dark:border-sky-800 dark:bg-sky-900/20 dark:text-sky-300"
          data-testid="typesafe-text-only-notice"
        >
          <Icon name="infoCircle" size="sm" class="mt-0.5 flex-shrink-0 text-sky-500" />
          <span>{{ t('admin.riskControl.engineTypeSafeImagesNotice') }}</span>
        </div>
      </div>
      <div>
        <label class="input-label">{{ t('admin.riskControl.baseUrl') }}</label>
        <input
          v-model.trim="draftForm.base_url"
          type="url"
          class="input"
          :class="fieldErrors.base_url ? 'border-red-500 focus:border-red-500 focus:ring-red-500/20' : ''"
          :placeholder="activeEngineDefaults.base_url"
        />
        <p v-if="fieldErrors.base_url" class="mt-1 text-xs text-red-600 dark:text-red-400" data-testid="error-base-url">
          {{ fieldErrors.base_url }}
        </p>
      </div>
      <div>
        <label class="input-label">{{ t('admin.riskControl.model') }}</label>
        <input v-model.trim="draftForm.model" type="text" class="input" :placeholder="activeEngineDefaults.model" />
      </div>
      <div>
        <label class="input-label">{{ t('admin.riskControl.proxy') }}</label>
        <ProxySelector v-model="draftForm.proxy_id" :proxies="proxies" />
      </div>
      <div>
        <label class="input-label">{{ t('admin.riskControl.timeoutMs') }}</label>
        <input
          v-model.number="draftForm.timeout_ms"
          type="number"
          min="500"
          max="30000"
          class="input"
          :class="fieldErrors.timeout_ms ? 'border-red-500 focus:border-red-500 focus:ring-red-500/20' : ''"
        />
        <p v-if="fieldErrors.timeout_ms" class="mt-1 text-xs text-red-600 dark:text-red-400" data-testid="error-timeout-ms">
          {{ fieldErrors.timeout_ms }}
        </p>
      </div>
      <div>
        <label class="input-label">{{ t('admin.riskControl.retryCount') }}</label>
        <input
          v-model.number="draftForm.retry_count"
          type="number"
          min="0"
          max="5"
          class="input"
          :class="fieldErrors.retry_count ? 'border-red-500 focus:border-red-500 focus:ring-red-500/20' : ''"
        />
        <p v-if="fieldErrors.retry_count" class="mt-1 text-xs text-red-600 dark:text-red-400" data-testid="error-retry-count">
          {{ fieldErrors.retry_count }}
        </p>
      </div>
      <div>
        <label class="input-label">{{ t('admin.riskControl.sampleRate') }}</label>
        <div class="relative">
          <input
            v-model.number="draftForm.sample_rate"
            type="number"
            min="0"
            max="100"
            step="1"
            class="input pr-8"
            :class="fieldErrors.sample_rate ? 'border-red-500 focus:border-red-500 focus:ring-red-500/20' : ''"
          />
          <span class="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-gray-400">%</span>
        </div>
        <p v-if="fieldErrors.sample_rate" class="mt-1 text-xs text-red-600 dark:text-red-400" data-testid="error-sample-rate">
          {{ fieldErrors.sample_rate }}
        </p>
      </div>
    </div>

    <ApiKeyPoolPanel
      v-model:draft-form="draftForm"
      :api-key-testing="apiKeyTesting"
      :input-api-key-count="inputApiKeyCount"
      :effective-stored-api-key-count="effectiveStoredApiKeyCount"
      :pending-deleted-api-key-count="pendingDeletedApiKeyCount"
      :stored-api-key-test-button-text="storedApiKeyTestButtonText"
      :api-keys-placeholder="apiKeysPlaceholder"
      :api-keys-mode-hint="apiKeysModeHint"
      :api-key-rows="apiKeyRows"
      :visible-api-key-rows="visibleApiKeyRows"
      :hidden-api-key-row-count="hiddenApiKeyRowCount"
      :can-toggle-api-key-rows="canToggleApiKeyRows"
      :api-key-rows-expanded="apiKeyRowsExpanded"
      :is-stored-api-key-pending-delete="isStoredApiKeyPendingDelete"
      :field-error="fieldErrors.api_keys_text"
      @test-api-keys="emit('test-api-keys', $event)"
      @toggle-clear-api-key="emit('toggle-clear-api-key')"
      @set-api-keys-mode="emit('set-api-keys-mode', $event)"
      @toggle-delete-stored-api-key="emit('toggle-delete-stored-api-key', $event)"
      @toggle-expand-rows="emit('toggle-expand-rows')"
    />
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import Select from '@/common/widgets/forms/Select.vue'
import Toggle from '@/common/widgets/forms/Toggle.vue'
import ProxySelector from '@/common/widgets/data/ProxySelector.vue'
import ModerationEngineSelect from '@/features/admin-risk-control/presentation/widgets/ModerationEngineSelect.vue'
import ApiKeyPoolPanel from '@/features/admin-risk-control/presentation/widgets/settings/ApiKeyPoolPanel.vue'
import type {
  ContentModerationAPIKeyStatus,
  ModerationEngine,
  ModerationMode,
} from '@/features/admin-risk-control/data/datasources/adminRiskControlDatasource'
import type { RiskControlDraftForm } from '@/features/admin-risk-control/presentation/composables/useRiskControlConfig'
import type { RiskControlFieldErrors } from '@/features/admin-risk-control/presentation/composables/riskControlValidation'
import type { APIKeysWriteMode } from '@/features/admin-risk-control/presentation/composables/useRiskControlApiKeys'
import type { Proxy, SelectOption } from '@/types'

const { t } = useI18n()

const draftForm = defineModel<RiskControlDraftForm>('draftForm', { required: true })

defineProps<{
  modeOptions: SelectOption[]
  proxies: Proxy[]
  activeEngineDefaults: { base_url: string; model: string }
  fieldErrors: RiskControlFieldErrors
  apiKeyTesting: boolean
  inputApiKeyCount: number
  effectiveStoredApiKeyCount: number
  pendingDeletedApiKeyCount: number
  storedApiKeyTestButtonText: string
  apiKeysPlaceholder: string
  apiKeysModeHint: string
  apiKeyRows: ContentModerationAPIKeyStatus[]
  visibleApiKeyRows: ContentModerationAPIKeyStatus[]
  hiddenApiKeyRowCount: number
  canToggleApiKeyRows: boolean
  apiKeyRowsExpanded: boolean
  isStoredApiKeyPendingDelete: (row: ContentModerationAPIKeyStatus) => boolean
}>()

const emit = defineEmits<{
  (e: 'switch-engine', engine: ModerationEngine): void
  (e: 'test-api-keys', useInputKeys: boolean): void
  (e: 'toggle-clear-api-key'): void
  (e: 'set-api-keys-mode', mode: APIKeysWriteMode): void
  (e: 'toggle-delete-stored-api-key', row: ContentModerationAPIKeyStatus): void
  (e: 'toggle-expand-rows'): void
}>()

function modeDescription(mode: ModerationMode): string {
  const descriptions: Record<ModerationMode, string> = {
    pre_block: t('admin.riskControl.modePreBlockDesc'),
    observe: t('admin.riskControl.modeObserveDesc'),
    off: t('admin.riskControl.modeOffDesc'),
  }
  return descriptions[mode] ?? ''
}
</script>
