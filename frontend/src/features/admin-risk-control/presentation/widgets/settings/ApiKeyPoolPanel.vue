<template>
  <div class="overflow-hidden rounded-xl border border-gray-100 bg-white shadow-sm dark:border-dark-700 dark:bg-dark-800">
    <div class="flex flex-col gap-4 border-b border-gray-100 bg-gray-50 px-4 py-4 dark:border-dark-700 dark:bg-dark-800/60 lg:flex-row lg:items-center lg:justify-between">
      <div class="flex items-start gap-3">
        <span class="mt-0.5 flex h-10 w-10 flex-shrink-0 items-center justify-center rounded-lg bg-primary-50 text-primary-600 dark:bg-primary-900/30 dark:text-primary-300">
          <Icon name="key" size="md" />
        </span>
        <div>
          <label class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('admin.riskControl.apiKeys') }}</label>
          <p class="mt-1 max-w-3xl text-xs leading-5 text-gray-500 dark:text-gray-400">
            {{ t('admin.riskControl.apiKeysHint', { count: draftForm.api_key_count }) }}
          </p>
        </div>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <button
          type="button"
          class="btn btn-secondary inline-flex items-center gap-2"
          :disabled="apiKeyTesting || inputApiKeyCount === 0 || draftForm.clear_api_key"
          @click="emit('test-api-keys', true)"
        >
          <Icon name="beaker" size="sm" :class="apiKeyTesting ? 'animate-pulse' : ''" />
          {{ apiKeyTesting ? t('admin.riskControl.testingApiKeys') : t('admin.riskControl.testInputApiKeys') }}
        </button>
        <button
          type="button"
          class="btn btn-secondary inline-flex items-center gap-2"
          :disabled="apiKeyTesting || effectiveStoredApiKeyCount === 0 || pendingDeletedApiKeyCount > 0 || draftForm.clear_api_key || draftForm.api_keys_mode === 'replace'"
          @click="emit('test-api-keys', false)"
        >
          <Icon name="shield" size="sm" />
          {{ storedApiKeyTestButtonText }}
        </button>
        <button
          v-if="draftForm.api_key_configured"
          type="button"
          class="btn btn-secondary inline-flex items-center gap-2"
          @click="emit('toggle-clear-api-key')"
        >
          <Icon :name="draftForm.clear_api_key ? 'x' : 'trash'" size="sm" />
          {{ draftForm.clear_api_key ? t('admin.riskControl.keepApiKey') : t('admin.riskControl.clearApiKey') }}
        </button>
      </div>
    </div>

    <div class="grid grid-cols-1 gap-4 p-4 xl:grid-cols-[minmax(0,1fr)_minmax(360px,440px)]">
      <div class="space-y-3">
        <div class="flex flex-col gap-2 rounded-lg border border-gray-100 bg-gray-50 p-2 dark:border-dark-700 dark:bg-dark-900/30 sm:flex-row sm:items-center sm:justify-between">
          <div class="text-xs leading-5 text-gray-500 dark:text-gray-400">
            <span class="font-medium text-gray-700 dark:text-gray-200">{{ t('admin.riskControl.apiKeysWriteMode') }}</span>
            <span class="ml-2">{{ apiKeysModeHint }}</span>
          </div>
          <div class="inline-flex rounded-lg bg-white p-1 shadow-sm dark:bg-dark-800">
            <button
              type="button"
              class="rounded-md px-3 py-1.5 text-xs font-medium transition-colors"
              :class="draftForm.api_keys_mode === 'append' ? 'bg-primary-500 text-white shadow-sm' : 'text-gray-600 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700'"
              :disabled="draftForm.clear_api_key"
              @click="emit('set-api-keys-mode', 'append')"
            >
              {{ t('admin.riskControl.apiKeysModeAppend') }}
            </button>
            <button
              type="button"
              class="rounded-md px-3 py-1.5 text-xs font-medium transition-colors"
              :class="draftForm.api_keys_mode === 'replace' ? 'bg-amber-500 text-white shadow-sm' : 'text-gray-600 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700'"
              :disabled="draftForm.clear_api_key"
              @click="emit('set-api-keys-mode', 'replace')"
            >
              {{ t('admin.riskControl.apiKeysModeReplace') }}
            </button>
          </div>
        </div>
        <textarea
          v-model="draftForm.api_keys_text"
          class="input min-h-40 resize-y font-mono text-sm"
          :class="fieldError ? 'border-red-500 focus:border-red-500 focus:ring-red-500/20' : ''"
          :placeholder="apiKeysPlaceholder"
          autocomplete="new-password"
          :disabled="draftForm.clear_api_key"
        ></textarea>
        <p v-if="fieldError" class="text-xs text-red-600 dark:text-red-400" data-testid="error-api-keys-text">
          {{ fieldError }}
        </p>
        <div class="flex flex-wrap items-center gap-2 text-xs text-gray-500 dark:text-gray-400">
          <span class="inline-flex rounded-md bg-gray-100 px-2 py-1 dark:bg-dark-700">
            {{ t('admin.riskControl.inputApiKeyCount', { count: inputApiKeyCount }) }}
          </span>
          <span v-if="draftForm.api_key_configured" class="inline-flex rounded-md bg-gray-100 px-2 py-1 dark:bg-dark-700">
            {{ t('admin.riskControl.storedApiKeyCount', { count: draftForm.api_key_count }) }}
          </span>
          <span v-if="draftForm.clear_api_key" class="inline-flex rounded-md bg-red-50 px-2 py-1 text-red-700 dark:bg-red-900/20 dark:text-red-300">
            {{ t('admin.riskControl.apiKeyWillClear') }}
          </span>
          <span v-else-if="pendingDeletedApiKeyCount > 0" class="inline-flex rounded-md bg-amber-50 px-2 py-1 text-amber-700 dark:bg-amber-900/20 dark:text-amber-300">
            {{ t('admin.riskControl.apiKeyPendingDeleteCount', { count: pendingDeletedApiKeyCount }) }}
          </span>
          <span v-if="draftForm.api_keys_mode === 'replace'" class="inline-flex rounded-md bg-amber-50 px-2 py-1 text-amber-700 dark:bg-amber-900/20 dark:text-amber-300">
            {{ t('admin.riskControl.apiKeysReplaceWarning') }}
          </span>
        </div>
      </div>

      <div class="rounded-lg border border-gray-100 bg-gray-50 p-3 dark:border-dark-700 dark:bg-dark-900/30">
        <div class="mb-3 flex items-start justify-between gap-3">
          <div class="min-w-0">
            <p class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('admin.riskControl.apiKeyHealth') }}</p>
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.riskControl.apiKeyFreezeRule') }}</p>
          </div>
          <span class="inline-flex shrink-0 items-center whitespace-nowrap rounded-full bg-white px-2 py-0.5 text-[11px] font-medium leading-5 text-gray-600 shadow-sm dark:bg-dark-800 dark:text-gray-300">
            {{ t('admin.riskControl.apiKeyRows', { count: apiKeyRows.length }) }}
          </span>
        </div>

        <div v-if="apiKeyRows.length === 0" class="flex min-h-32 flex-col items-center justify-center rounded-lg border border-dashed border-gray-200 bg-white px-4 py-6 text-center dark:border-dark-700 dark:bg-dark-800">
          <Icon name="infoCircle" size="lg" class="text-gray-300 dark:text-dark-500" />
          <p class="mt-2 text-sm font-medium text-gray-700 dark:text-gray-200">{{ t('admin.riskControl.apiKeyHealthEmpty') }}</p>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.riskControl.apiKeyHealthEmptyHint') }}</p>
        </div>
        <div v-else class="space-y-2">
          <div class="space-y-2" :class="apiKeyRowsExpanded ? 'max-h-72 overflow-y-auto pr-1' : ''">
            <div
              v-for="(row, index) in visibleApiKeyRows"
              :key="apiKeyRowKey(row, index)"
              class="rounded-lg border bg-white p-2.5 shadow-sm dark:bg-dark-800"
              :class="isStoredApiKeyPendingDelete(row) ? 'border-amber-200 opacity-70 dark:border-amber-800/60' : 'border-gray-100 dark:border-dark-700'"
            >
              <div class="flex items-start justify-between gap-2">
                <div class="min-w-0">
                  <div class="flex min-w-0 flex-wrap items-center gap-2">
                    <span class="truncate font-mono text-sm font-semibold text-gray-900 dark:text-white">{{ row.masked || '-' }}</span>
                    <span
                      class="inline-flex rounded-md px-1.5 py-0.5 text-[11px] font-medium"
                      :class="row.configured ? 'bg-primary-50 text-primary-700 dark:bg-primary-900/30 dark:text-primary-300' : 'bg-purple-50 text-purple-700 dark:bg-purple-900/30 dark:text-purple-300'"
                    >
                      {{ isStoredApiKeyPendingDelete(row) ? t('admin.riskControl.apiKeyPendingDelete') : row.configured ? t('admin.riskControl.apiKeyConfigured') : t('admin.riskControl.apiKeyTemporary') }}
                    </span>
                  </div>
                  <p class="mt-1 text-xs leading-5 text-gray-500 dark:text-gray-400">{{ apiKeyStatusMeta(row) }}</p>
                </div>
                <div class="flex flex-shrink-0 items-center gap-1.5">
                  <span class="inline-flex items-center gap-1.5 whitespace-nowrap rounded-full px-2 py-0.5 text-xs font-medium" :class="apiKeyStatusBadgeClass(row.status)">
                    <span class="h-1.5 w-1.5 rounded-full" :class="apiKeyStatusDotClass(row.status)"></span>
                    {{ getApiKeyStatusLabel(row.status, t) }}
                  </span>
                  <button
                    v-if="row.configured && !draftForm.clear_api_key"
                    type="button"
                    class="inline-flex h-7 w-7 items-center justify-center rounded-md text-gray-400 transition-colors hover:bg-gray-100 hover:text-gray-700 focus:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40 dark:hover:bg-dark-700 dark:hover:text-gray-200"
                    :title="isStoredApiKeyPendingDelete(row) ? t('admin.riskControl.undoDeleteApiKey') : t('admin.riskControl.deleteApiKey')"
                    :aria-label="isStoredApiKeyPendingDelete(row) ? t('admin.riskControl.undoDeleteApiKey') : t('admin.riskControl.deleteApiKey')"
                    @click="emit('toggle-delete-stored-api-key', row)"
                  >
                    <Icon :name="isStoredApiKeyPendingDelete(row) ? 'refresh' : 'trash'" size="xs" />
                  </button>
                </div>
              </div>
              <p v-if="row.last_error" class="mt-1.5 rounded-md bg-amber-50 px-2 py-1.5 text-xs leading-5 text-amber-700 dark:bg-amber-900/20 dark:text-amber-300">
                {{ row.last_error }}
              </p>
            </div>
          </div>

          <div v-if="canToggleApiKeyRows" class="flex items-center justify-between gap-3 rounded-lg border border-dashed border-gray-200 bg-white px-3 py-2 text-xs text-gray-500 dark:border-dark-700 dark:bg-dark-800 dark:text-gray-400">
            <span class="min-w-0 truncate">
              {{ apiKeyRowsExpanded ? t('admin.riskControl.apiKeyRowsExpanded', { count: apiKeyRows.length }) : t('admin.riskControl.apiKeyRowsCollapsed', { count: hiddenApiKeyRowCount }) }}
            </span>
            <button
              type="button"
              class="inline-flex shrink-0 items-center gap-1 rounded-md px-2 py-1 font-medium text-primary-600 transition-colors hover:bg-primary-50 hover:text-primary-700 dark:text-primary-300 dark:hover:bg-primary-900/20"
              @click="emit('toggle-expand-rows')"
            >
              <Icon :name="apiKeyRowsExpanded ? 'chevronUp' : 'chevronDown'" size="xs" />
              {{ apiKeyRowsExpanded ? t('admin.riskControl.collapseApiKeyRows') : t('admin.riskControl.expandApiKeyRows') }}
            </button>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import type { ContentModerationAPIKeyStatus } from '@/features/admin-risk-control/data/datasources/adminRiskControlDatasource'
import type { RiskControlDraftForm } from '@/features/admin-risk-control/presentation/composables/useRiskControlConfig'
import {
  getApiKeyStatusLabel,
  type APIKeysWriteMode,
} from '@/features/admin-risk-control/presentation/composables/useRiskControlApiKeys'
import {
  apiKeyStatusBadgeClass,
  apiKeyStatusDotClass,
} from '@/features/admin-risk-control/presentation/composables/riskControlFormResolvers'
import { formatDateTime as formatDateTimeValue } from '@/core/utils/format'

const { t } = useI18n()

const draftForm = defineModel<RiskControlDraftForm>('draftForm', { required: true })

defineProps<{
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
  fieldError?: string
}>()

const emit = defineEmits<{
  (e: 'test-api-keys', useInputKeys: boolean): void
  (e: 'toggle-clear-api-key'): void
  (e: 'set-api-keys-mode', mode: APIKeysWriteMode): void
  (e: 'toggle-delete-stored-api-key', row: ContentModerationAPIKeyStatus): void
  (e: 'toggle-expand-rows'): void
}>()

function apiKeyRowKey(row: ContentModerationAPIKeyStatus, index: number): string {
  return `${row.configured ? 'saved' : 'test'}-${row.key_hash || index}`
}

function apiKeyStatusMeta(row: ContentModerationAPIKeyStatus): string {
  const parts: string[] = []
  parts.push(t('admin.riskControl.apiKeyFailureCount', { count: row.failure_count || 0 }))
  if (row.last_latency_ms > 0) {
    parts.push(t('admin.riskControl.apiKeyLatency', { ms: row.last_latency_ms }))
  }
  if (row.last_http_status > 0) {
    parts.push(t('admin.riskControl.apiKeyHTTPStatus', { status: row.last_http_status }))
  }
  if (row.frozen_until) {
    parts.push(t('admin.riskControl.apiKeyFrozenUntil', { time: formatDateTimeValue(row.frozen_until) || '-' }))
  } else if (row.last_checked_at) {
    parts.push(t('admin.riskControl.apiKeyLastChecked', { time: formatDateTimeValue(row.last_checked_at) || '-' }))
  } else {
    parts.push(t('admin.riskControl.apiKeyNotTested'))
  }
  return parts.join(' / ')
}
</script>
