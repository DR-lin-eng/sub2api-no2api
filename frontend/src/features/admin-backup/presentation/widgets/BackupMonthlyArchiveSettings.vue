<template>
  <div class="rounded-lg border border-gray-100 p-4 dark:border-dark-700" data-testid="backup-monthly-archive-settings">
    <label class="flex items-center gap-2 text-sm font-medium text-gray-900 dark:text-white">
      <input type="checkbox" :checked="model.enabled" data-testid="backup-monthly-archive-enabled" @change="update({ enabled: ($event.target as HTMLInputElement).checked })" />
      <span>{{ t('admin.backup.archive.enabled') }}</span>
    </label>
    <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.backup.archive.description') }}</p>
    <div v-if="model.enabled" class="mt-3 space-y-3">
      <div>
        <div class="mb-1 text-xs font-medium text-gray-600 dark:text-gray-400">{{ t('admin.backup.archive.days') }}</div>
        <div class="flex flex-wrap gap-1">
          <button
            v-for="day in allDays"
            :key="day"
            type="button"
            class="h-7 w-7 rounded text-xs"
            :class="model.days.includes(day) ? 'bg-primary-500 text-white' : 'bg-gray-100 text-gray-700 dark:bg-dark-700 dark:text-gray-300'"
            :aria-pressed="model.days.includes(day)"
            @click="toggleDay(day)"
          >
            {{ day }}
          </button>
        </div>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.backup.archive.daysHint') }}</p>
      </div>
      <label class="flex items-center gap-2 text-sm">
        <input type="checkbox" :checked="model.include_month_end" @change="update({ include_month_end: ($event.target as HTMLInputElement).checked })" />
        <span>{{ t('admin.backup.archive.includeMonthEnd') }}</span>
      </label>
      <div class="max-w-xs">
        <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">{{ t('admin.backup.archive.retainCount') }}</label>
        <input :value="model.retain_count" type="number" min="0" class="input w-full" @input="update({ retain_count: Math.max(0, Number(($event.target as HTMLInputElement).value) || 0) })" />
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.backup.archive.retainCountHint') }}</p>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { BackupMonthlyArchiveConfig } from '@/features/admin-backup/data/datasources/adminBackupDatasource'

const model = defineModel<BackupMonthlyArchiveConfig>({ required: true })
const { t } = useI18n()
const allDays = Array.from({ length: 31 }, (_, index) => index + 1)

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
