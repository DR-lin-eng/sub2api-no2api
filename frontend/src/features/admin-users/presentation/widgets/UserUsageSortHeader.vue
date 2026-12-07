<template>
  <div class="flex items-center gap-1.5">
    <span>{{ label }}</span>
    <div class="usage-sort-trigger relative">
      <button
        type="button"
        class="flex items-center gap-1 rounded px-1 py-0.5 transition-colors hover:bg-gray-200 dark:hover:bg-dark-700"
        :class="isCurrentColumnActive
          ? 'text-primary-600 dark:text-primary-400'
          : 'text-gray-400 dark:text-dark-500'"
        :title="t('admin.users.sortBy')"
        :aria-expanded="isMenuOpen"
        aria-haspopup="menu"
        :data-test="`usage-sort-trigger-${usageKey}`"
        @click.stop="emit('toggle-menu', usageKey)"
      >
        <span
          v-if="isCurrentColumnActive && usageSort"
          class="text-[10px] font-medium normal-case tracking-normal"
        >{{ usageSort.metric === 'today' ? t('admin.users.today') : t('admin.users.total') }}</span>
        <svg
          v-if="isCurrentColumnActive && usageSort"
          class="h-3.5 w-3.5"
          :class="{ 'rotate-180': usageSort.order === 'desc' }"
          fill="currentColor"
          viewBox="0 0 20 20"
        >
          <path
            fill-rule="evenodd"
            d="M14.707 12.707a1 1 0 01-1.414 0L10 9.414l-3.293 3.293a1 1 0 01-1.414-1.414l4-4a1 1 0 011.414 0l4 4a1 1 0 010 1.414z"
            clip-rule="evenodd"
          />
        </svg>
        <svg v-else class="h-3.5 w-3.5" fill="currentColor" viewBox="0 0 20 20">
          <path d="M10 3l-4 5h8l-4-5zM10 17l4-5H6l4 5z" />
        </svg>
      </button>

      <div
        v-if="isMenuOpen"
        role="menu"
        class="absolute right-0 top-full z-50 mt-1 min-w-[120px] rounded-lg border border-gray-200 bg-white py-1 shadow-lg dark:border-dark-600 dark:bg-dark-800"
      >
        <button
          v-for="metric in METRICS"
          :key="metric"
          type="button"
          role="menuitem"
          class="flex w-full items-center justify-between gap-3 px-3 py-1.5 text-left text-xs normal-case tracking-normal hover:bg-gray-100 dark:hover:bg-dark-700"
          :class="isMetricActive(metric)
            ? 'font-medium text-primary-600 dark:text-primary-400'
            : 'text-gray-700 dark:text-gray-300'"
          :data-test="`usage-sort-${usageKey}-${metric}`"
          @click.stop="emit('toggle-sort', usageKey, metric)"
        >
          <span>{{ metric === 'today' ? t('admin.users.today') : t('admin.users.total') }}</span>
          <svg
            v-if="getMetricOrder(metric)"
            class="h-3 w-3"
            :class="{ 'rotate-180': getMetricOrder(metric) === 'desc' }"
            fill="currentColor"
            viewBox="0 0 20 20"
          >
            <path
              fill-rule="evenodd"
              d="M14.707 12.707a1 1 0 01-1.414 0L10 9.414l-3.293 3.293a1 1 0 01-1.414-1.414l4-4a1 1 0 011.414 0l4 4a1 1 0 010 1.414z"
              clip-rule="evenodd"
            />
          </svg>
        </button>
        <div class="mt-1 border-t border-gray-100 px-3 py-1 text-[10px] normal-case tracking-normal text-gray-400 dark:border-dark-700 dark:text-dark-500">
          {{ t('admin.users.sortAllMatchingUsers') }}
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { UsageMetric, UsageSortState } from '../composables/useUsersUsageSort'

const METRICS: readonly UsageMetric[] = ['today', 'total']

const props = defineProps<{
  usageKey: string
  label: string
  usageSort: UsageSortState
  isMenuOpen: boolean
}>()

const emit = defineEmits<{
  'toggle-menu': [key: string]
  'toggle-sort': [key: string, metric: UsageMetric]
}>()

const { t } = useI18n()

const isCurrentColumnActive = computed(
  () => !!props.usageSort && props.usageSort.key === props.usageKey
)

const isMetricActive = (metric: UsageMetric) =>
  isCurrentColumnActive.value && props.usageSort?.metric === metric

const getMetricOrder = (metric: UsageMetric): 'asc' | 'desc' | null =>
  isMetricActive(metric) ? (props.usageSort?.order ?? null) : null
</script>
