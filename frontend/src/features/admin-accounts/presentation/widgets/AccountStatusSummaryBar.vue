<template>
  <div
    class="grid grid-cols-2 gap-2 sm:grid-cols-3 lg:grid-cols-6"
    role="tablist"
    :aria-label="t('admin.accounts.columns.status')"
    data-test="account-status-summary-bar"
  >
    <button
      v-for="item in cards"
      :key="item.key"
      type="button"
      role="tab"
      :aria-selected="isActive(item.status)"
      :data-test="`status-kpi-${item.key}`"
      :class="[
        'group flex items-center justify-between gap-2 rounded-xl border px-3 py-2 text-left transition-all duration-150 focus:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40',
        isActive(item.status)
          ? item.activeClass
          : 'border-gray-200/90 bg-white hover:border-gray-300 hover:bg-gray-50/80 dark:border-dark-700 dark:bg-dark-800/80 dark:hover:border-dark-600 dark:hover:bg-dark-800'
      ]"
      @click="handleSelect(item.status)"
    >
      <div class="min-w-0 flex items-center gap-2">
        <span :class="['h-2 w-2 flex-shrink-0 rounded-full', item.dotClass]" />
        <span
          :class="[
            'truncate text-xs font-medium',
            isActive(item.status)
              ? item.activeLabelClass
              : 'text-gray-600 group-hover:text-gray-900 dark:text-gray-300 dark:group-hover:text-white'
          ]"
        >
          {{ item.label }}
        </span>
      </div>
      <span
        v-if="loading && !summary"
        class="h-4 w-8 animate-pulse rounded bg-gray-200 dark:bg-dark-700"
      />
      <span
        v-else
        :class="[
          'font-mono text-sm font-semibold tabular-nums',
          isActive(item.status)
            ? item.activeCountClass
            : item.count > 0
              ? item.nonZeroCountClass
              : 'text-gray-400 dark:text-dark-500'
        ]"
      >
        {{ item.count }}
      </span>
    </button>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AccountStatusSummary } from '@/features/admin-accounts/data/datasources/adminAccountQueries'

const props = withDefaults(defineProps<{
  summary: AccountStatusSummary | null
  activeStatus: string
  loading?: boolean
}>(), {
  loading: false
})

const emit = defineEmits<{
  select: [status: string]
}>()

const { t } = useI18n()

const isActive = (status: string) => (props.activeStatus || '') === status

const handleSelect = (status: string) => {
  if (status !== '' && isActive(status)) {
    emit('select', '')
    return
  }
  emit('select', status)
}

const cards = computed(() => [
  {
    key: 'all',
    status: '',
    label: t('admin.accounts.statusSummary.all'),
    count: props.summary?.total ?? 0,
    dotClass: 'bg-primary-500',
    activeClass: 'border-primary-500/70 bg-primary-50/80 shadow-sm dark:border-primary-500/60 dark:bg-primary-900/20',
    activeLabelClass: 'text-primary-800 dark:text-primary-200',
    activeCountClass: 'text-primary-700 dark:text-primary-300',
    nonZeroCountClass: 'text-gray-900 dark:text-white'
  },
  {
    key: 'active',
    status: 'active',
    label: t('admin.accounts.statusSummary.active'),
    count: props.summary?.active ?? 0,
    dotClass: 'bg-emerald-500',
    activeClass: 'border-emerald-500/70 bg-emerald-50/80 shadow-sm dark:border-emerald-500/60 dark:bg-emerald-900/20',
    activeLabelClass: 'text-emerald-800 dark:text-emerald-200',
    activeCountClass: 'text-emerald-700 dark:text-emerald-300',
    nonZeroCountClass: 'text-emerald-700 dark:text-emerald-400'
  },
  {
    key: 'rate_limited',
    status: 'rate_limited',
    label: t('admin.accounts.statusSummary.rateLimited'),
    count: props.summary?.rate_limited ?? 0,
    dotClass: 'bg-amber-500',
    activeClass: 'border-amber-500/70 bg-amber-50/80 shadow-sm dark:border-amber-500/60 dark:bg-amber-900/20',
    activeLabelClass: 'text-amber-800 dark:text-amber-200',
    activeCountClass: 'text-amber-700 dark:text-amber-300',
    nonZeroCountClass: 'text-amber-700 dark:text-amber-400'
  },
  {
    key: 'temp_unschedulable',
    status: 'temp_unschedulable',
    label: t('admin.accounts.statusSummary.tempUnschedulable'),
    count: props.summary?.temp_unschedulable ?? 0,
    dotClass: 'bg-orange-500',
    activeClass: 'border-orange-500/70 bg-orange-50/80 shadow-sm dark:border-orange-500/60 dark:bg-orange-900/20',
    activeLabelClass: 'text-orange-800 dark:text-orange-200',
    activeCountClass: 'text-orange-700 dark:text-orange-300',
    nonZeroCountClass: 'text-orange-700 dark:text-orange-400'
  },
  {
    key: 'error',
    status: 'error',
    label: t('admin.accounts.statusSummary.error'),
    count: props.summary?.error ?? 0,
    dotClass: 'bg-rose-500',
    activeClass: 'border-rose-500/70 bg-rose-50/80 shadow-sm dark:border-rose-500/60 dark:bg-rose-900/20',
    activeLabelClass: 'text-rose-800 dark:text-rose-200',
    activeCountClass: 'text-rose-700 dark:text-rose-300',
    nonZeroCountClass: 'text-rose-700 dark:text-rose-400'
  },
  {
    key: 'unschedulable',
    status: 'unschedulable',
    label: t('admin.accounts.statusSummary.unschedulable'),
    count: props.summary?.unschedulable ?? 0,
    dotClass: 'bg-slate-400 dark:bg-slate-500',
    activeClass: 'border-slate-400 bg-slate-100/90 shadow-sm dark:border-slate-500 dark:bg-slate-800',
    activeLabelClass: 'text-slate-800 dark:text-slate-200',
    activeCountClass: 'text-slate-900 dark:text-white',
    nonZeroCountClass: 'text-slate-700 dark:text-slate-300'
  }
])
</script>
