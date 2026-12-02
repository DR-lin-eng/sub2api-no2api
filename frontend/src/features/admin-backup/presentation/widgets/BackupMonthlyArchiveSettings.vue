<template>
  <div
    class="rounded-lg border border-gray-100 p-4 dark:border-dark-700"
    data-testid="backup-monthly-archive-settings"
  >
    <div class="flex items-center justify-between gap-4">
      <div>
        <div class="text-sm font-medium text-gray-900 dark:text-white">
          {{ t('admin.backup.archive.enabled') }}
        </div>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          {{ t('admin.backup.archive.description') }}
        </p>
      </div>
      <Toggle
        :model-value="model.enabled"
        data-testid="backup-monthly-archive-enabled"
        @update:model-value="update({ enabled: $event })"
      />
    </div>

    <div v-if="model.enabled" class="mt-3 space-y-3 border-t border-gray-100 pt-3 dark:border-dark-700">
      <div
        v-if="!scheduleEnabled"
        class="rounded-lg border border-sky-200 bg-sky-50 px-3 py-2 text-xs text-sky-700 dark:border-sky-800 dark:bg-sky-900/20 dark:text-sky-300"
        data-testid="backup-monthly-archive-schedule-hint"
      >
        {{ t('admin.backup.archive.scheduleDisabledHint') }}
      </div>

      <div>
        <div class="mb-1 text-xs font-medium text-gray-600 dark:text-gray-400">
          {{ t('admin.backup.archive.days') }}
        </div>
        <div class="flex flex-wrap gap-1">
          <button
            v-for="day in allDays"
            :key="day"
            type="button"
            class="h-7 w-7 rounded text-xs transition-colors"
            :class="
              model.days.includes(day)
                ? 'bg-primary-500 text-white'
                : 'bg-gray-100 text-gray-700 hover:bg-gray-200 dark:bg-dark-700 dark:text-gray-300 dark:hover:bg-dark-600'
            "
            :aria-pressed="model.days.includes(day)"
            :data-testid="`backup-monthly-archive-day-${day}`"
            @click="toggleDay(day)"
          >
            {{ day }}
          </button>
        </div>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          {{ t('admin.backup.archive.daysHint') }}
        </p>
      </div>

      <label class="flex cursor-pointer items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
        <input
          type="checkbox"
          class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500 dark:border-dark-500 dark:bg-dark-700"
          :checked="model.include_month_end"
          data-testid="backup-monthly-archive-month-end"
          @change="update({ include_month_end: ($event.target as HTMLInputElement).checked })"
        />
        <span>{{ t('admin.backup.archive.includeMonthEnd') }}</span>
      </label>

      <div
        v-if="hasNoSelectedDates"
        class="rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-700 dark:border-amber-800 dark:bg-amber-900/20 dark:text-amber-300"
        data-testid="backup-monthly-archive-empty-warning"
      >
        {{ t('admin.backup.archive.selectDateRequired') }}
      </div>

      <div class="max-w-xs">
        <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">
          {{ t('admin.backup.archive.retainCount') }}
        </label>
        <input
          :value="model.retain_count"
          type="number"
          min="0"
          class="input w-full"
          @input="update({ retain_count: Math.max(0, Number(($event.target as HTMLInputElement).value) || 0) })"
        />
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          {{ t('admin.backup.archive.retainCountHint') }}
        </p>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Toggle from '@/common/widgets/forms/Toggle.vue'
import type { BackupMonthlyArchiveConfig } from '@/features/admin-backup/data/datasources/adminBackupDatasource'

withDefaults(
  defineProps<{
    scheduleEnabled?: boolean
  }>(),
  {
    scheduleEnabled: true,
  },
)

const model = defineModel<BackupMonthlyArchiveConfig>({ required: true })
const { t } = useI18n()
const allDays = Array.from({ length: 31 }, (_, index) => index + 1)

const hasNoSelectedDates = computed(
  () => model.value.enabled && model.value.days.length === 0 && !model.value.include_month_end,
)

function update(patch: Partial<BackupMonthlyArchiveConfig>) {
  model.value = { ...model.value, ...patch }
}

function toggleDay(day: number) {
  const days = model.value.days.includes(day)
    ? model.value.days.filter((item) => item !== day)
    : [...model.value.days, day].sort((a, b) => a - b)
  update({ days })
}
</script>
