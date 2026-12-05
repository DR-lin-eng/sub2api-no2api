<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import EmptyState from '@/common/widgets/feedback/EmptyState.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import { formatDateTime } from '@/core/utils/format'
import { usageErrorCategoryLabel } from '@/core/utils/usageLocale'
import type { UserErrorRequest } from '@/types'

defineProps<{
  rows: UserErrorRequest[]
  loading: boolean
  statusClass: (code: number) => string
}>()

const emit = defineEmits<{
  select: [id: number]
}>()

const { t } = useI18n()
</script>

<template>
  <div data-testid="mobile-error-requests-list" class="w-full min-w-0 space-y-3 overflow-x-hidden p-3">
    <div v-if="loading" data-testid="mobile-error-requests-loading" class="space-y-3">
      <div
        v-for="idx in 4"
        :key="idx"
        class="w-full min-w-0 animate-pulse rounded-xl border border-gray-200 bg-white p-3.5 dark:border-dark-700 dark:bg-dark-800/80"
      >
        <div class="flex items-center justify-between gap-2">
          <div class="flex items-center gap-2">
            <div class="h-5 w-12 rounded bg-gray-200 dark:bg-dark-700" />
            <div class="h-4 w-24 rounded bg-gray-200 dark:bg-dark-700" />
          </div>
          <div class="h-3.5 w-24 rounded bg-gray-200 dark:bg-dark-700" />
        </div>
        <div class="mt-2.5 h-4 w-48 rounded bg-gray-200 dark:bg-dark-700" />
        <div class="mt-2.5 h-14 w-full rounded-lg bg-gray-200 dark:bg-dark-700" />
      </div>
    </div>

    <div
      v-else-if="rows.length === 0"
      data-testid="mobile-error-requests-empty"
      class="py-4"
    >
      <EmptyState :title="t('usage.errors.empty')" />
    </div>

    <button
      v-for="row in rows"
      v-else
      :key="row.id"
      type="button"
      data-testid="mobile-error-card"
      class="block w-full min-w-0 overflow-x-hidden rounded-xl border border-gray-200 bg-white p-3.5 text-left transition-colors hover:border-primary-300 active:bg-gray-50 dark:border-dark-700 dark:bg-dark-800/80 dark:hover:border-primary-500/50 dark:active:bg-dark-700/60"
      @click="emit('select', row.id)"
    >
      <!-- Top Bar -->
      <div class="flex min-w-0 items-center justify-between gap-2">
        <div class="flex min-w-0 flex-1 items-center gap-2">
          <span
            class="inline-flex shrink-0 items-center rounded px-2 py-0.5 text-xs font-medium"
            :class="statusClass(row.status_code)"
          >
            {{ row.status_code || '-' }}
          </span>
          <span class="min-w-0 truncate text-xs font-medium text-gray-900 dark:text-white">
            {{ usageErrorCategoryLabel(t, row.category) }}
          </span>
        </div>
        <span class="shrink-0 text-[11px] tabular-nums text-gray-500 dark:text-gray-400">
          {{ formatDateTime(row.created_at) }}
        </span>
      </div>

      <!-- Context Row -->
      <div class="mt-2 flex min-w-0 flex-wrap items-center gap-1.5 text-xs">
        <span class="max-w-full truncate font-mono font-medium text-gray-900 dark:text-white">
          {{ row.model || '-' }}
        </span>
        <span class="text-gray-300 dark:text-dark-600">·</span>
        <span class="inline-flex min-w-0 items-center gap-1 text-gray-600 dark:text-gray-300">
          <span class="max-w-[10rem] truncate">{{ row.key_name || '-' }}</span>
          <span
            v-if="row.key_deleted"
            class="inline-flex shrink-0 items-center rounded bg-rose-100 px-1 py-px text-[10px] font-medium leading-tight text-rose-600 ring-1 ring-inset ring-rose-200 dark:bg-rose-500/20 dark:text-rose-400 dark:ring-rose-500/30"
          >
            {{ t('usage.errors.keyDeleted') }}
          </span>
        </span>
        <span
          v-if="row.group_name"
          class="inline-flex max-w-full items-center truncate rounded bg-indigo-100 px-2 py-0.5 text-[11px] font-medium text-indigo-800 dark:bg-indigo-900 dark:text-indigo-200"
        >
          {{ row.group_name }}
        </span>
      </div>

      <!-- Error Summary Box -->
      <div class="mt-2.5 min-w-0 rounded-lg bg-gray-50 p-2.5 dark:bg-dark-900/70">
        <p class="line-clamp-2 break-words font-mono text-xs leading-relaxed text-gray-700 dark:text-gray-300">
          {{ row.message || '-' }}
        </p>
        <div class="mt-1.5 flex justify-end">
          <span class="inline-flex items-center gap-1 text-[11px] font-medium text-primary-600 dark:text-primary-400">
            <span>{{ t('usage.detail.viewDetails') }}</span>
            <Icon name="arrowRight" size="xs" />
          </span>
        </div>
      </div>
    </button>
  </div>
</template>
