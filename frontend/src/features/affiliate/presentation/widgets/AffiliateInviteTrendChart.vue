<template>
  <div class="card p-4">
    <div class="mb-4 flex flex-wrap items-center justify-between gap-2">
      <h3 class="text-sm font-semibold text-gray-900 dark:text-white">
        {{ t('admin.affiliates.dashboard.charts.inviteTrendTitle') }}
      </h3>
      <span class="text-xs text-gray-500 dark:text-gray-400">
        {{ t('admin.affiliates.dashboard.charts.inviteTrendSubtitle') }}
      </span>
    </div>
    <div class="h-64">
      <div v-if="loading" class="flex h-full items-center justify-center">
        <LoadingSpinner size="md" />
      </div>
      <Bar v-else-if="hasActivity && chartData" :data="chartData" :options="chartOptions" />
      <div
        v-else
        class="flex h-full items-center justify-center text-sm text-gray-500 dark:text-gray-400"
      >
        {{ t('admin.affiliates.dashboard.noData') }}
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  Chart as ChartJS,
  CategoryScale,
  LinearScale,
  BarElement,
  Tooltip,
  Legend,
  type ChartOptions,
} from 'chart.js'
import { Bar } from 'vue-chartjs'
import LoadingSpinner from '@/common/widgets/feedback/LoadingSpinner.vue'
import type { AffiliateDashboardDailyPoint } from '@/features/affiliate/data/datasources/adminAffiliatesDatasource'

ChartJS.register(CategoryScale, LinearScale, BarElement, Tooltip, Legend)

const { t } = useI18n()

const props = defineProps<{
  data: AffiliateDashboardDailyPoint[]
  loading?: boolean
}>()

const hasActivity = computed(() =>
  Boolean(props.data?.some((d) => d.invite_count > 0 || d.rebate_count > 0)),
)

const chartData = computed(() => {
  if (!props.data?.length) return null
  return {
    labels: props.data.map((d) => d.date.slice(5)),
    datasets: [
      {
        label: t('admin.affiliates.dashboard.charts.newInvites'),
        data: props.data.map((d) => d.invite_count),
        backgroundColor: 'rgba(99, 102, 241, 0.78)',
        borderRadius: 4,
        maxBarThickness: 22,
      },
      {
        label: t('admin.affiliates.dashboard.charts.rebateOrders'),
        data: props.data.map((d) => d.rebate_count),
        backgroundColor: 'rgba(16, 185, 129, 0.78)',
        borderRadius: 4,
        maxBarThickness: 22,
      },
    ],
  }
})

const chartOptions = computed<ChartOptions<'bar'>>(() => {
  const mutedText = '#94a3b8'
  const gridColor = 'rgba(148, 163, 184, 0.14)'

  return {
    responsive: true,
    maintainAspectRatio: false,
    interaction: { mode: 'index', intersect: false },
    scales: {
      x: {
        ticks: { color: mutedText, maxTicksLimit: 10 },
        grid: { display: false },
      },
      y: {
        beginAtZero: true,
        ticks: { color: mutedText, precision: 0 },
        grid: { color: gridColor },
      },
    },
    plugins: {
      legend: { position: 'top', labels: { color: mutedText, usePointStyle: true, boxWidth: 8 } },
    },
  }
})
</script>
