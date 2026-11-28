<template>
  <div class="grid gap-4 sm:grid-cols-2">
    <div class="space-y-3 rounded-lg border border-gray-200 bg-gray-50/50 p-3.5 dark:border-dark-600 dark:bg-dark-900/30">
      <div class="flex items-start justify-between gap-3">
        <div class="min-w-0">
          <label class="input-label mb-0">{{ t('admin.accounts.autoPause5hDisabled') }}</label>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.accounts.autoPauseDisabledHint') }}</p>
        </div>
        <Toggle
          v-model="autoPause5hDisabled"
          :aria-label="t('admin.accounts.autoPause5hDisabled')"
          :aria-pressed="autoPause5hDisabled"
          data-testid="auto-pause-5h-disabled"
        />
      </div>
      <div>
        <label class="input-label">{{ t('admin.accounts.autoPause5hThreshold') }}</label>
        <input
          v-model.number="autoPause5hThreshold"
          type="number"
          min="0"
          max="100"
          step="0.1"
          class="input disabled:cursor-not-allowed disabled:opacity-50"
          :disabled="autoPause5hDisabled"
          data-testid="auto-pause-5h-threshold"
        />
        <p class="input-hint">{{ t('admin.accounts.autoPauseThresholdHint') }}</p>
      </div>
    </div>

    <div class="space-y-3 rounded-lg border border-gray-200 bg-gray-50/50 p-3.5 dark:border-dark-600 dark:bg-dark-900/30">
      <div class="flex items-start justify-between gap-3">
        <div class="min-w-0">
          <label class="input-label mb-0">{{ t('admin.accounts.autoPause7dDisabled') }}</label>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.accounts.autoPauseDisabledHint') }}</p>
        </div>
        <Toggle
          v-model="autoPause7dDisabled"
          :aria-label="t('admin.accounts.autoPause7dDisabled')"
          :aria-pressed="autoPause7dDisabled"
          data-testid="auto-pause-7d-disabled"
        />
      </div>
      <div>
        <label class="input-label">{{ t('admin.accounts.autoPause7dThreshold') }}</label>
        <input
          v-model.number="autoPause7dThreshold"
          type="number"
          min="0"
          max="100"
          step="0.1"
          class="input disabled:cursor-not-allowed disabled:opacity-50"
          :disabled="autoPause7dDisabled"
          data-testid="auto-pause-7d-threshold"
        />
        <p class="input-hint">{{ t('admin.accounts.autoPauseThresholdHint') }}</p>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Toggle from '@/common/widgets/forms/Toggle.vue'

const { t } = useI18n()
const autoPause5hDisabled = defineModel<boolean>('autoPause5hDisabled', { required: true })
const autoPause7dDisabled = defineModel<boolean>('autoPause7dDisabled', { required: true })
const autoPause5hThreshold = defineModel<number | null>('autoPause5hThreshold', { required: true })
const autoPause7dThreshold = defineModel<number | null>('autoPause7dThreshold', { required: true })
</script>
