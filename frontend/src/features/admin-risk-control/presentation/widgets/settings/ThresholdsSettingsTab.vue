<template>
  <div class="space-y-5">
    <div class="flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
      <div>
        <div class="flex flex-wrap items-center gap-2">
          <h3 class="text-base font-semibold text-gray-900 dark:text-white">{{ t('admin.riskControl.riskThresholds') }}</h3>
          <span
            v-if="customizedCount > 0"
            class="inline-flex rounded-full bg-primary-50 px-2 py-0.5 text-xs font-medium text-primary-700 dark:bg-primary-900/30 dark:text-primary-300"
            data-testid="risk-threshold-customized-count"
          >
            {{ t('admin.riskControl.riskThresholdCustomizedCount', { count: customizedCount }) }}
          </span>
        </div>
        <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('admin.riskControl.riskThresholdsHint') }}</p>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <div class="inline-flex rounded-lg bg-gray-100 p-1 dark:bg-dark-700" role="group" :aria-label="t('admin.riskControl.riskThresholdPresetsLabel')">
          <button
            v-for="preset in presetItems"
            :key="preset.id"
            type="button"
            class="rounded-md px-2.5 py-1 text-xs font-medium transition-colors"
            :class="activePreset === preset.id
              ? 'bg-white text-primary-700 shadow-sm dark:bg-dark-800 dark:text-primary-300'
              : 'text-gray-600 hover:text-gray-900 dark:text-gray-300 dark:hover:text-white'"
            :data-testid="`threshold-preset-${preset.id}`"
            @click="emit('apply-preset', preset.id)"
          >
            {{ preset.label }}
          </button>
        </div>
        <button
          type="button"
          class="btn btn-secondary inline-flex items-center justify-center gap-2"
          @click="emit('reset-all')"
        >
          <Icon name="refresh" size="sm" />
          {{ t('admin.riskControl.riskThresholdReset') }}
        </button>
      </div>
    </div>

    <div class="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3">
      <div
        v-for="row in rows"
        :key="row.category"
        class="rounded-lg border p-4 transition-colors"
        :class="row.customized
          ? 'border-primary-300 bg-primary-50/40 dark:border-primary-700/70 dark:bg-primary-900/15'
          : 'border-gray-100 bg-gray-50 dark:border-dark-700 dark:bg-dark-900/30'"
        :data-customized="row.customized ? 'true' : 'false'"
      >
        <div class="flex items-start justify-between gap-3">
          <div class="min-w-0">
            <div class="flex items-center gap-1.5">
              <label class="block truncate text-sm font-semibold text-gray-900 dark:text-white" :for="`risk-threshold-${row.category}`">
                {{ row.category }}
              </label>
              <span
                v-if="row.customized"
                class="inline-flex shrink-0 rounded bg-primary-100 px-1.5 py-0.5 text-[10px] font-medium text-primary-700 dark:bg-primary-900/40 dark:text-primary-300"
              >
                {{ t('admin.riskControl.riskThresholdCustomizedBadge') }}
              </span>
            </div>
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.riskControl.riskThresholdDefault', { value: formatThresholdPercent(row.defaultValue) }) }}
            </p>
          </div>
          <div class="flex shrink-0 items-center gap-1">
            <span class="inline-flex rounded-md bg-white px-2 py-1 font-mono text-xs font-medium text-gray-600 shadow-sm dark:bg-dark-800 dark:text-gray-300">
              {{ formatThresholdPercent(row.value) }}
            </span>
            <button
              v-if="row.customized"
              type="button"
              class="inline-flex h-6 w-6 items-center justify-center rounded-md text-gray-400 hover:bg-white hover:text-gray-700 focus:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40 dark:hover:bg-dark-800 dark:hover:text-gray-200"
              :title="t('admin.riskControl.riskThresholdResetSingle')"
              :aria-label="t('admin.riskControl.riskThresholdResetSingle')"
              @click="emit('reset-single', row.category)"
            >
              <Icon name="refresh" size="xs" />
            </button>
          </div>
        </div>
        <div class="mt-3">
          <label class="sr-only" :for="`risk-threshold-${row.category}`">
            {{ t('admin.riskControl.riskThresholdPercent') }}
          </label>
          <div class="relative">
            <input
              :id="`risk-threshold-${row.category}`"
              v-model.number="draftForm.thresholds[row.category]"
              :data-test="`risk-threshold-${row.category}`"
              type="number"
              min="0"
              max="100"
              step="0.1"
              class="input pr-8 font-mono"
              :class="fieldErrors[`threshold:${row.category}`] ? 'border-red-500 focus:border-red-500 focus:ring-red-500/20' : ''"
            />
            <span class="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-gray-400">%</span>
          </div>
          <p v-if="fieldErrors[`threshold:${row.category}`]" class="mt-1 text-xs text-red-600 dark:text-red-400">
            {{ fieldErrors[`threshold:${row.category}`] }}
          </p>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import type { RiskControlDraftForm } from '@/features/admin-risk-control/presentation/composables/useRiskControlConfig'
import {
  formatThresholdPercent,
  riskThresholdCategories,
  riskThresholdDefaults,
} from '@/features/admin-risk-control/presentation/composables/riskControlFormResolvers'
import {
  riskThresholdPresets,
  type RiskControlFieldErrors,
  type RiskThresholdPreset,
} from '@/features/admin-risk-control/presentation/composables/riskControlValidation'

const { t } = useI18n()

const draftForm = defineModel<RiskControlDraftForm>('draftForm', { required: true })

defineProps<{
  fieldErrors: RiskControlFieldErrors
}>()

const emit = defineEmits<{
  (e: 'reset-all'): void
  (e: 'reset-single', category: string): void
  (e: 'apply-preset', preset: RiskThresholdPreset): void
}>()

const presetItems = computed<Array<{ id: RiskThresholdPreset; label: string }>>(() => [
  { id: 'strict', label: t('admin.riskControl.riskThresholdPresetStrict') },
  { id: 'balanced', label: t('admin.riskControl.riskThresholdPresetBalanced') },
  { id: 'relaxed', label: t('admin.riskControl.riskThresholdPresetRelaxed') },
])

const rows = computed(() =>
  riskThresholdCategories.map((category) => {
    const value = draftForm.value.thresholds[category] ?? riskThresholdDefaults[category]
    const defaultValue = riskThresholdDefaults[category]
    return {
      category,
      value,
      defaultValue,
      customized: Number(value) !== Number(defaultValue),
    }
  }),
)

const customizedCount = computed(() => rows.value.filter((row) => row.customized).length)

const activePreset = computed<RiskThresholdPreset | null>(() => {
  for (const preset of ['strict', 'balanced', 'relaxed'] as RiskThresholdPreset[]) {
    const target = riskThresholdPresets[preset]
    const matches = riskThresholdCategories.every(
      (category) => Number(draftForm.value.thresholds[category]) === Number(target[category]),
    )
    if (matches) return preset
  }
  return null
})
</script>
