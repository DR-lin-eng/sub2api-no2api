<template>
  <div class="card p-5">
    <div class="mb-4 flex items-center justify-between gap-2">
      <h3 class="text-sm font-semibold text-gray-900 dark:text-white">
        {{ t('admin.affiliates.dashboard.distribution.title') }}
      </h3>
      <span class="text-xs text-gray-500 dark:text-gray-400">
        {{ t('admin.affiliates.dashboard.distribution.globalRate', { rate: globalRate.toFixed(2).replace(/\.00$/, '') }) }}
      </span>
    </div>

    <!-- Quota Breakdown Doughnut + Legend -->
    <div class="grid grid-cols-1 items-center gap-4 sm:grid-cols-2">
      <div class="mx-auto h-44 w-44">
        <Doughnut v-if="hasQuotaData && doughnutData" :data="doughnutData" :options="doughnutOptions" />
        <div
          v-else
          class="flex h-full items-center justify-center rounded-full border-2 border-dashed border-gray-200 text-xs text-gray-400 dark:border-dark-600"
        >
          {{ t('admin.affiliates.dashboard.noData') }}
        </div>
      </div>

      <div class="space-y-2.5 text-xs">
        <div
          v-for="item in quotaSegments"
          :key="item.key"
          class="flex items-center justify-between gap-2"
        >
          <div class="flex items-center gap-2">
            <span class="h-2.5 w-2.5 shrink-0 rounded-full" :style="{ backgroundColor: item.color }" />
            <span class="text-gray-600 dark:text-gray-300">{{ item.label }}</span>
          </div>
          <div class="text-right">
            <span class="font-semibold text-gray-900 dark:text-white">${{ formatUsd(item.value) }}</span>
            <span class="ml-1.5 text-gray-400">({{ item.pct.toFixed(1) }}%)</span>
          </div>
        </div>
      </div>
    </div>

    <!-- Conversion Funnel -->
    <div class="mt-6 space-y-3 border-t border-gray-100 pt-4 dark:border-dark-700">
      <h4 class="text-xs font-semibold uppercase tracking-wider text-gray-500 dark:text-gray-400">
        {{ t('admin.affiliates.dashboard.funnel.title') }}
      </h4>

      <div v-for="step in funnelSteps" :key="step.key" class="space-y-1">
        <div class="flex items-center justify-between text-xs">
          <span class="font-medium text-gray-700 dark:text-gray-300">{{ step.label }}</span>
          <span class="font-medium text-gray-900 dark:text-white">
            {{ step.count }}
            <span v-if="step.ratio !== null" class="ml-1 text-gray-400">({{ step.ratio.toFixed(1) }}%)</span>
          </span>
        </div>
        <div class="h-2 overflow-hidden rounded-full bg-gray-100 dark:bg-dark-700">
          <div
            class="h-full rounded-full transition-all duration-300"
            :class="step.barClass"
            :style="{ width: `${Math.min(100, Math.max(step.count > 0 ? 4 : 0, step.widthPct))}%` }"
          />
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  Chart as ChartJS,
  ArcElement,
  Tooltip,
  Legend,
  type ChartOptions,
} from 'chart.js'
import { Doughnut } from 'vue-chartjs'
import type { AffiliateDashboardSummary } from '@/features/affiliate/data/datasources/adminAffiliatesDatasource'

ChartJS.register(ArcElement, Tooltip, Legend)

const { t } = useI18n()

const props = defineProps<{
  summary: AffiliateDashboardSummary
  globalRate: number
}>()

function formatUsd(v: number): string {
  return Number(v || 0).toFixed(2)
}

const quotaSegments = computed(() => {
  const transferred = Math.max(0, props.summary.total_transferred_amount || 0)
  const available = Math.max(0, props.summary.total_available_quota || 0)
  const frozen = Math.max(0, props.summary.total_frozen_quota || 0)
  const refunded = Math.max(0, props.summary.total_refunded_amount || 0)
  const total = transferred + available + frozen + refunded

  const pct = (val: number) => (total > 0 ? (val * 100) / total : 0)

  return [
    {
      key: 'transferred',
      label: t('admin.affiliates.dashboard.distribution.transferred'),
      value: transferred,
      pct: pct(transferred),
      color: 'rgb(59, 130, 246)',
    },
    {
      key: 'available',
      label: t('admin.affiliates.dashboard.distribution.available'),
      value: available,
      pct: pct(available),
      color: 'rgb(16, 185, 129)',
    },
    {
      key: 'frozen',
      label: t('admin.affiliates.dashboard.distribution.frozen'),
      value: frozen,
      pct: pct(frozen),
      color: 'rgb(245, 158, 11)',
    },
    {
      key: 'refunded',
      label: t('admin.affiliates.dashboard.distribution.refunded'),
      value: refunded,
      pct: pct(refunded),
      color: 'rgb(244, 63, 94)',
    },
  ]
})

const hasQuotaData = computed(() => quotaSegments.value.some((s) => s.value > 0))

const doughnutData = computed(() => {
  if (!hasQuotaData.value) return null
  return {
    labels: quotaSegments.value.map((s) => s.label),
    datasets: [
      {
        data: quotaSegments.value.map((s) => Number(s.value.toFixed(2))),
        backgroundColor: quotaSegments.value.map((s) => s.color),
        borderWidth: 0,
      },
    ],
  }
})

const doughnutOptions = computed<ChartOptions<'doughnut'>>(() => ({
  responsive: true,
  maintainAspectRatio: false,
  cutout: '66%',
  plugins: {
    legend: { display: false },
  },
}))

const funnelSteps = computed(() => {
  const totalInvites = props.summary.total_invites || 0
  const rebated = props.summary.total_rebated_invitees || 0
  const activeInviters = props.summary.total_active_inviters || 0
  const customUsers = props.summary.custom_users_count || 0
  const base = Math.max(totalInvites, activeInviters, customUsers, 1)

  return [
    {
      key: 'invites',
      label: t('admin.affiliates.dashboard.funnel.totalInvites'),
      count: totalInvites,
      ratio: null as number | null,
      widthPct: (totalInvites / base) * 100,
      barClass: 'bg-indigo-500',
    },
    {
      key: 'rebated',
      label: t('admin.affiliates.dashboard.funnel.rebatedInvitees'),
      count: rebated,
      ratio: props.summary.rebate_conversion_rate || 0,
      widthPct: totalInvites > 0 ? (rebated / totalInvites) * 100 : 0,
      barClass: 'bg-emerald-500',
    },
    {
      key: 'inviters',
      label: t('admin.affiliates.dashboard.funnel.activeInviters'),
      count: activeInviters,
      ratio: null as number | null,
      widthPct: (activeInviters / base) * 100,
      barClass: 'bg-blue-500',
    },
    {
      key: 'custom',
      label: t('admin.affiliates.dashboard.funnel.customUsers'),
      count: customUsers,
      ratio: null as number | null,
      widthPct: (customUsers / base) * 100,
      barClass: 'bg-amber-500',
    },
  ]
})
</script>
