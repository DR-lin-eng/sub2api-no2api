<template>
  <div class="space-y-3 border-t border-gray-100 pt-4 dark:border-dark-700" data-testid="auto-reset-credit-settings">
    <div class="flex items-center justify-between gap-4">
      <div class="min-w-0">
        <label class="input-label mb-0">{{ t('admin.accounts.autoResetCredit.title') }}</label>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.accounts.autoResetCredit.hint') }}</p>
      </div>
      <Toggle :model-value="modelValue.enabled" :aria-label="t('admin.accounts.autoResetCredit.title')" @update:model-value="update({ enabled: $event })" />
    </div>
    <div class="grid gap-4 sm:grid-cols-2">
      <div v-for="window in windows" :key="window.name" class="space-y-2">
        <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
          <input type="checkbox" :checked="modelValue[window.selected]" :disabled="!modelValue.enabled" :data-testid="`auto-reset-credit-${window.name}-condition`" @change="update({ [window.selected]: ($event.target as HTMLInputElement).checked })" />
          {{ t(window.conditionLabel) }}
        </label>
        <label class="input-label" :for="`auto-reset-${window.name}`">{{ t(window.thresholdLabel) }}</label>
        <input :id="`auto-reset-${window.name}`" type="number" min="0.1" max="100" step="0.1" class="input" :value="modelValue[window.threshold]" :disabled="!modelValue.enabled || !modelValue[window.selected]" :data-testid="`auto-reset-credit-${window.name}-threshold`" @input="update({ [window.threshold]: Number(($event.target as HTMLInputElement).value) })" />
      </div>
    </div>
    <p v-if="state?.status" class="text-xs text-gray-500 dark:text-gray-400" data-testid="auto-reset-credit-state">
      {{ t('admin.accounts.autoResetCredit.statusLabel') }}: {{ t(statusLabels[state.status] || 'admin.accounts.autoResetCredit.status.failed') }}
      <span v-if="state.trigger_window"> ({{ state.trigger_window }})</span>
    </p>
  </div>
</template>
<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Toggle from '@/common/widgets/forms/Toggle.vue'
import type { AutoResetCreditDraft } from '../../accountAutoResetCredit'
const props = defineProps<{ modelValue: AutoResetCreditDraft; state?: { status?: string; trigger_window?: string } }>()
const emit = defineEmits<{ 'update:modelValue': [value: AutoResetCreditDraft] }>()
const { t } = useI18n()
const statusLabels: Record<string, string> = { checking: 'admin.accounts.autoResetCredit.status.checking', available: 'admin.accounts.autoResetCredit.status.available', resetting: 'admin.accounts.autoResetCredit.status.resetting', success: 'admin.accounts.autoResetCredit.status.success', no_credit: 'admin.accounts.autoResetCredit.status.no_credit', failed: 'admin.accounts.autoResetCredit.status.failed' }
const windows = [
  { name: '5h', selected: 'selected5h', threshold: 'threshold5h', conditionLabel: 'admin.accounts.autoResetCredit.condition5h', thresholdLabel: 'admin.accounts.autoResetCredit.threshold5h' },
  { name: '7d', selected: 'selected7d', threshold: 'threshold7d', conditionLabel: 'admin.accounts.autoResetCredit.condition7d', thresholdLabel: 'admin.accounts.autoResetCredit.threshold7d' },
] as const
function update(patch: Partial<AutoResetCreditDraft>) { emit('update:modelValue', { ...props.modelValue, ...patch }) }
</script>
