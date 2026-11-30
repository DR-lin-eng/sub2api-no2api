<template>
  <div class="card p-4">
    <div class="mb-4 flex flex-wrap items-center justify-between gap-2">
      <h3 class="text-sm font-semibold text-gray-900 dark:text-white">
        {{ mode === 'amounts'
          ? t('admin.affiliates.dashboard.charts.rebateAmountTitle')
          : t('admin.affiliates.dashboard.charts.rebateCountTitle') }}
      </h3>
      <div class="inline-flex rounded-lg border border-gray-200 p-0.5 dark:border-dark-600">
        <button
          type="button"
          class="rounded-md px-2.5 py-1 text-xs font-medium transition-colors"
          :class="mode === 'amounts'
            ? 'bg-primary-600 text-white'
            : 'text-gray-600 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700'"
          @click="mode = 'amounts'"
        >
          {{ t('admin.affiliates.dashboard.charts.tabAmounts') }}
        </button>
        <button
          type="button"
          class="rounded-md px-2.5 py-1 text-xs font-medium transition-colors"
          :class="mode === 'counts'
            ? 'bg-primary-600 text-white'
            : 'text-gray-600 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700'"
          @click="mode = 'counts'"
        >
          {{ t('admin.affiliates.dashboard.charts.tabCounts') }}
        </button>
      </div>
    </div>
    <div class="h-64">
      <div v-if="loading" class="flex h-full items-center justify-center">
        <LoadingSpinner size="md" />
      </div>
      <Line v-else-if="hasActivity && chartData" :data="chartData" :options="chartOptions" />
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
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  Chart as ChartJS,
  CategoryScale,
  LinearScale,
  PointElement,
  LineElement,
  Tooltip,
  Legend,
  Filler,
  type ChartOptions,
} from 'chart.js'
import { Line } from 'vue-chartjs'
import LoadingSpinner from '@/common/widgets/feedback/LoadingSpinner.vue'
import type { AffiliateDashboardDailyPoint } from '@/features/affiliate/data/datasources/adminAffiliatesDatasource'

ChartJS.register(CategoryScale, LinearScale, PointElement, LineElement, Tooltip, Legend, Filler)

const { t } = useI18n()

const props = defineProps<{
  data: AffiliateDashboardDailyPoint[]
  loading?: boolean
}>()

const mode = ref<'amounts' | 'counts'>('amounts')

const hasActivity = computed(() => {
  if (!props.data?.length) return false
  if (mode.value === 'amounts') {
    return props.data.some(
      (d) => d.rebate_amount > 0 || d.transfer_amount > 0 || d.refund_amount > 0,
    )
  }
  return props.data.some((d) => d.rebate_count > 0 || d.transfer_count > 0)
})

const chartData = computed(() => {
  if (!props.data?.length) return null
  const labels = props.data.map((d) => d.date.slice(5))

  if (mode.value === 'amounts') {
    const datasets = [
      {
        label: t('admin.affiliates.dashboard.charts.rebateAwarded'),
        data: props.data.map((d) => Number(d.rebate_amount.toFixed(2))),
        borderColor: 'rgb(16, 185, 129)',
        backgroundColor: 'rgba(16, 185, 129, 0.16)',
        fill: true,
        tension: 0.3,
        pointRadius: 2.5,
        pointHoverRadius: 5,
      },
      {
        label: t('admin.affiliates.dashboard.charts.transferred'),
        data: props.data.map((d) => Number(d.transfer_amount.toFixed(2))),
        borderColor: 'rgb(59, 130, 246)',
        backgroundColor: 'rgba(59, 130, 246, 0.12)',
        fill: true,
        tension: 0.3,
        pointRadius: 2.5,
        pointHoverRadius: 5,
      },
    ]

    if (props.data.some((d) => d.refund_amount > 0)) {
      datasets.push({
        label: t('admin.affiliates.dashboard.charts.refundReversed'),
        data: props.data.map((d) => Number(d.refund_amount.toFixed(2))),
        borderColor: 'rgb(244, 63, 94)',
        backgroundColor: 'rgba(244, 63, 94, 0.08)',
        fill: false,
        tension: 0.3,
        pointRadius: 2.5,
        pointHoverRadius: 5,
      })
    }

    return { labels, datasets }
  }

  return {
    labels,
    datasets: [
      {
        label: t('admin.affiliates.dashboard.charts.rebateOrders'),
        data: props.data.map((d) => d.rebate_count),
        borderColor: 'rgb(99, 102, 241)',
        backgroundColor: 'rgba(99, 102, 241, 0.14)',
        fill: true,
        tension: 0.3,
        pointRadius: 2.5,
        pointHoverRadius: 5,
      },
      {
        label: t('admin.affiliates.dashboard.charts.transferCount'),
        data: props.data.map((d) => d.transfer_count),
        borderColor: 'rgb(20, 184, 166)',
        backgroundColor: 'rgba(20, 184, 166, 0.12)',
        fill: true,
        tension: 0.3,
        pointRadius: 2.5,
        pointHoverRadius: 5,
      },
    ],
  }
})

const chartOptions = computed<ChartOptions<'line'>>(() => {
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
        type: 'linear',
        position: 'left',
        beginAtZero: true,
        ticks: {
          color: mutedText,
          precision: mode.value === 'counts' ? 0 : undefined,
          callback: (v) => (mode.value === 'amounts' ? `$${v}` : String(v)),
        },
        grid: { color: gridColor },
      },
    },
    plugins: {
      legend: { position: 'top', labels: { color: mutedText, usePointStyle: true, boxWidth: 8 } },
    },
  }
})
</script>
