<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import ToggleSwitch from '@/common/widgets/forms/ToggleSwitch.vue'
import type { ApiKey } from '@/types'

const props = defineProps<{
  enableRateLimit: boolean
  rateLimit5h: number | null
  rateLimit1d: number | null
  rateLimit7d: number | null
  quota: number | null
  isEditMode: boolean
  selectedKey: ApiKey | null
}>()

const emit = defineEmits<{
  (e: 'update:enableRateLimit', value: boolean): void
  (e: 'update:rateLimit5h', value: number | null): void
  (e: 'update:rateLimit1d', value: number | null): void
  (e: 'update:rateLimit7d', value: number | null): void
  (e: 'reset-rate-limit'): void
}>()

const { t } = useI18n()

type RateLimitKey = 'rate_limit_5h' | 'rate_limit_1d' | 'rate_limit_7d'
type UsageKey = 'usage_5h' | 'usage_1d' | 'usage_7d'

interface RateLimitColumn {
  field: RateLimitKey
  usageField: UsageKey
  labelKey: string
  testId: string
  getValue: () => number | null
  setValue: (val: number | null) => void
}

const columns: RateLimitColumn[] = [
  {
    field: 'rate_limit_5h',
    usageField: 'usage_5h',
    labelKey: 'keys.rateLimit5hShort',
    testId: 'key-rate-limit-5h',
    getValue: () => props.rateLimit5h,
    setValue: (val) => emit('update:rateLimit5h', val)
  },
  {
    field: 'rate_limit_1d',
    usageField: 'usage_1d',
    labelKey: 'keys.rateLimit1dShort',
    testId: 'key-rate-limit-1d',
    getValue: () => props.rateLimit1d,
    setValue: (val) => emit('update:rateLimit1d', val)
  },
  {
    field: 'rate_limit_7d',
    usageField: 'usage_7d',
    labelKey: 'keys.rateLimit7dShort',
    testId: 'key-rate-limit-7d',
    getValue: () => props.rateLimit7d,
    setValue: (val) => emit('update:rateLimit7d', val)
  }
]

const rateLimitWarnings = computed<string[]>(() => {
  const warnings: string[] = []
  const { rateLimit5h: r5, rateLimit1d: r1, rateLimit7d: r7, quota } = props
  if (r5 && r1 && r5 > r1) warnings.push(t('keys.rateLimitWarn5hGt1d'))
  if (r1 && r7 && r1 > r7) warnings.push(t('keys.rateLimitWarn1dGt7d'))
  if (quota && quota > 0 && r7 && r7 > quota) warnings.push(t('keys.rateLimitWarn7dGtQuota'))
  return warnings
})

const hasConfiguredSelectedRateLimit = computed(() => {
  const key = props.selectedKey
  if (!props.isEditMode || !key) return false
  return key.rate_limit_5h > 0 || key.rate_limit_1d > 0 || key.rate_limit_7d > 0
})

function getUsagePercent(col: RateLimitColumn): number {
  const key = props.selectedKey
  if (!key) return 0
  const limit = key[col.field]
  if (!limit || limit <= 0) return 0
  return Math.min(((key[col.usageField] || 0) / limit) * 100, 100)
}

function getUsageTextClass(col: RateLimitColumn): string {
  const pct = getUsagePercent(col)
  if (pct >= 100) return 'text-red-600 dark:text-red-400'
  if (pct >= 80) return 'text-amber-600 dark:text-amber-400'
  return 'text-gray-700 dark:text-dark-200'
}

function getUsageBarClass(col: RateLimitColumn): string {
  const pct = getUsagePercent(col)
  if (pct >= 100) return 'bg-red-500'
  if (pct >= 80) return 'bg-amber-500'
  return 'bg-emerald-500'
}

function handleNumberInput(col: RateLimitColumn, event: Event) {
  const raw = (event.target as HTMLInputElement).value.trim()
  if (raw === '') {
    col.setValue(null)
    return
  }
  const num = Number(raw)
  col.setValue(Number.isFinite(num) ? num : null)
}
</script>

<template>
  <div class="space-y-3 border-t border-gray-100 pt-4 dark:border-dark-800">
    <div class="flex items-center justify-between gap-3">
      <div>
        <span class="text-xs font-semibold text-gray-700 dark:text-dark-200">
          {{ t('keys.rateLimitWindowTitle') }}
        </span>
        <p class="text-[11px] text-gray-400 dark:text-dark-400">
          {{ t('keys.rateLimitWindowHint') }}
        </p>
      </div>
      <ToggleSwitch
        :model-value="enableRateLimit"
        :aria-label="t('keys.rateLimitSection')"
        data-test="key-rate-limit-switch"
        @update:model-value="emit('update:enableRateLimit', $event)"
      />
    </div>

    <div v-if="enableRateLimit" class="space-y-2.5">
      <div class="grid grid-cols-1 gap-2.5 sm:grid-cols-3" data-test="key-rate-limit-grid">
        <div
          v-for="col in columns"
          :key="col.field"
          class="rounded-xl border border-gray-200/80 bg-gray-50/50 p-2.5 dark:border-dark-700 dark:bg-dark-800/60"
        >
          <label
            :for="col.testId"
            class="mb-1 block text-[11px] font-medium text-gray-600 dark:text-dark-300"
          >
            {{ t(col.labelKey) }}
          </label>
          <div class="relative">
            <span class="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-[11px] text-gray-400">
              $
            </span>
            <input
              :id="col.testId"
              :value="col.getValue() ?? ''"
              type="number"
              min="0"
              step="0.01"
              placeholder="0"
              :data-test="col.testId"
              class="h-8 w-full rounded-lg border border-gray-200 bg-white pl-6 pr-2 font-mono text-xs text-gray-900 focus:border-primary-500 focus:outline-none focus:ring-2 focus:ring-primary-500/20 dark:border-dark-700 dark:bg-dark-900 dark:text-white"
              @input="handleNumberInput(col, $event)"
            />
          </div>

          <div
            v-if="isEditMode && selectedKey && selectedKey[col.field] > 0"
            class="mt-2"
          >
            <div class="flex items-center justify-between font-mono text-[10px]">
              <span :class="getUsageTextClass(col)">
                ${{ (selectedKey[col.usageField] || 0).toFixed(2) }}
              </span>
              <span class="text-gray-400">
                / ${{ Number(selectedKey[col.field]).toFixed(0) }}
              </span>
            </div>
            <div class="mt-1 h-1.5 w-full overflow-hidden rounded-full bg-gray-200 dark:bg-dark-700">
              <div
                class="h-full rounded-full transition-all"
                :class="getUsageBarClass(col)"
                :style="{ width: `${getUsagePercent(col)}%` }"
              />
            </div>
          </div>
        </div>
      </div>

      <div
        v-if="rateLimitWarnings.length > 0"
        role="status"
        data-test="key-rate-limit-warning"
        class="rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-[11px] text-amber-800 dark:border-amber-800/60 dark:bg-amber-950/40 dark:text-amber-300"
      >
        {{ t('keys.rateLimitWarnPrefix') }}{{ rateLimitWarnings.join(t('keys.rateLimitWarnSeparator')) }}{{ t('keys.rateLimitWarnSuffix') }}
      </div>

      <div v-if="hasConfiguredSelectedRateLimit" class="flex justify-end">
        <button
          type="button"
          class="rounded-lg border border-gray-200 bg-white px-2.5 py-1 text-[11px] font-medium text-gray-600 transition hover:bg-gray-50 dark:border-dark-700 dark:bg-dark-800 dark:text-dark-300 dark:hover:bg-dark-700"
          data-test="key-reset-rate-limit-btn"
          @click="emit('reset-rate-limit')"
        >
          {{ t('keys.resetRateLimitUsage') }}
        </button>
      </div>
    </div>
  </div>
</template>
