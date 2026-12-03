<template>
  <div class="grid grid-cols-1 gap-5 lg:grid-cols-2">
    <div>
      <label class="input-label">{{ t('admin.riskControl.workerCount') }}</label>
      <input
        v-model.number="draftForm.worker_count"
        type="number"
        min="1"
        max="32"
        class="input"
        :class="fieldErrors.worker_count ? 'border-red-500 focus:border-red-500 focus:ring-red-500/20' : ''"
      />
      <p v-if="fieldErrors.worker_count" class="mt-1 text-xs text-red-600 dark:text-red-400" data-testid="error-worker-count">
        {{ fieldErrors.worker_count }}
      </p>
    </div>
    <div>
      <label class="input-label">{{ t('admin.riskControl.queueSize') }}</label>
      <input
        v-model.number="draftForm.queue_size"
        type="number"
        min="100"
        max="100000"
        class="input"
        :class="fieldErrors.queue_size ? 'border-red-500 focus:border-red-500 focus:ring-red-500/20' : ''"
      />
      <p v-if="fieldErrors.queue_size" class="mt-1 text-xs text-red-600 dark:text-red-400" data-testid="error-queue-size">
        {{ fieldErrors.queue_size }}
      </p>
    </div>
    <div class="flex items-center justify-between rounded-lg border border-gray-100 p-4 dark:border-dark-700 lg:col-span-2">
      <div>
        <p class="text-sm font-medium text-gray-900 dark:text-white">{{ t('admin.riskControl.recordNonHits') }}</p>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.riskControl.recordNonHitsHint') }}</p>
      </div>
      <Toggle v-model="draftForm.record_non_hits" />
    </div>
    <div class="space-y-4 rounded-lg border border-gray-100 p-4 dark:border-dark-700 lg:col-span-2">
      <div class="flex items-center justify-between gap-4">
        <div>
          <p class="text-sm font-medium text-gray-900 dark:text-white">{{ t('admin.riskControl.preHashCheck') }}</p>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.riskControl.preHashCheckHint') }}</p>
        </div>
        <Toggle v-model="draftForm.pre_hash_check_enabled" />
      </div>
      <div class="rounded-lg bg-gray-50 p-3 dark:bg-dark-900/30">
        <div class="flex flex-col gap-3 xl:flex-row xl:items-center xl:justify-between">
          <div>
            <p class="text-sm font-medium text-gray-900 dark:text-white">
              {{ t('admin.riskControl.flaggedHashCount', { count: formatRiskNumber(status?.flagged_hash_count ?? 0) }) }}
            </p>
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.riskControl.flaggedHashHint') }}</p>
          </div>
          <button
            type="button"
            class="btn btn-secondary inline-flex items-center justify-center gap-2 text-red-600 hover:text-red-700 dark:text-red-300"
            data-testid="clear-flagged-hashes-btn"
            :disabled="hashActionLoading || (status?.flagged_hash_count ?? 0) === 0"
            @click="emit('request-clear-hashes')"
          >
            <Icon name="trash" size="sm" :class="hashActionLoading ? 'animate-pulse' : ''" />
            {{ t('admin.riskControl.clearFlaggedHashes') }}
          </button>
        </div>
        <div class="mt-3 flex flex-col gap-2 sm:flex-row">
          <input
            :value="flaggedHashInput"
            type="text"
            class="input font-mono text-sm"
            :placeholder="t('admin.riskControl.flaggedHashPlaceholder')"
            @input="emit('update:flaggedHashInput', ($event.target as HTMLInputElement).value.trim())"
          />
          <button
            type="button"
            class="btn btn-secondary inline-flex items-center justify-center gap-2"
            :disabled="hashActionLoading || !isFlaggedHashInputValid"
            @click="emit('delete-hash')"
          >
            <Icon name="trash" size="sm" />
            {{ t('admin.riskControl.deleteFlaggedHash') }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import Toggle from '@/common/widgets/forms/Toggle.vue'
import type { ContentModerationRuntimeStatus } from '@/features/admin-risk-control/data/datasources/adminRiskControlDatasource'
import type { RiskControlDraftForm } from '@/features/admin-risk-control/presentation/composables/useRiskControlConfig'
import type { RiskControlFieldErrors } from '@/features/admin-risk-control/presentation/composables/riskControlValidation'
import { formatRiskNumber } from '@/features/admin-risk-control/presentation/composables/riskControlFormResolvers'

const { t } = useI18n()

const draftForm = defineModel<RiskControlDraftForm>('draftForm', { required: true })

defineProps<{
  status: ContentModerationRuntimeStatus | null
  fieldErrors: RiskControlFieldErrors
  flaggedHashInput: string
  isFlaggedHashInputValid: boolean
  hashActionLoading: boolean
}>()

const emit = defineEmits<{
  (e: 'update:flaggedHashInput', value: string): void
  (e: 'delete-hash'): void
  (e: 'request-clear-hashes'): void
}>()
</script>
