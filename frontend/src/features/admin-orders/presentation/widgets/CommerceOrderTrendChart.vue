<template>
  <div class="card p-4">
    <div class="mb-4 flex flex-wrap items-center justify-between gap-2">
      <h3 class="text-sm font-semibold text-gray-900 dark:text-white">
        {{ mode === 'orders' ? t('admin.commerce.charts.orderTrendTitle') : t('admin.commerce.charts.revenueTrendTitle') }}
      </h3>
      <div class="inline-flex rounded-lg border border-gray-200 p-0.5 dark:border-dark-600">
        <button
          type="button"
          class="rounded-md px-2.5 py-1 text-xs font-medium transition-colors"
          :class="mode === 'orders'
            ? 'bg-primary-600 text-white'
            : 'text-gray-600 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700'"
          @click="mode = 'orders'"
        >
          {{ t('admin.commerce.charts.tabOrders') }}
        </button>
        <button
          type="button"
          class="rounded-md px-2.5 py-1 text-xs font-medium transition-colors"
          :class="mode === 'revenue'
            ? 'bg-primary-600 text-white'
            : 'text-gray-600 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700'"
          @click="mode = 'revenue'"
        >
          {{ t('admin.commerce.charts.tabRevenue') }}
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
        {{ t('admin.commerce.charts.noData') }}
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
import type { CommerceDailyOrderStat } from '@/features/admin-orders/data/dtos/adminPaymentDtos'

ChartJS.register(CategoryScale, LinearScale, PointElement, LineElement, Tooltip, Legend, Filler)

const { t } = useI18n()

const props = defineProps<{
  data: CommerceDailyOrderStat[]
  loading?: boolean
}>()

const mode = ref<'orders' | 'revenue'>('orders')

const currencyPalette: [string, string][] = [
  ['rgb(59, 130, 246)', 'rgba(59, 130, 246, 0.14)'],
  ['rgb(168, 85, 247)', 'rgba(168, 85, 247, 0.14)'],
  ['rgb(245, 158, 11)', 'rgba(245, 158, 11, 0.14)'],
  ['rgb(20, 184, 166)', 'rgba(20, 184, 166, 0.14)'],
]

const hasActivity = computed(() => {
  if (!props.data?.length) return false
  if (mode.value === 'orders') {
    return props.data.some((d) => d.created_count > 0 || d.completed_count > 0)
  }
  return props.data.some((d) => Object.values(d.paid_amount_by_currency || {}).some((v) => v > 0))
})

const chartData = computed(() => {
  if (!props.data?.length) return null
  const labels = props.data.map((d) => d.date.slice(5))
  if (mode.value === 'orders') {
    return {
      labels,
      datasets: [
        {
          label: t('admin.commerce.charts.completedOrders'),
          data: props.data.map((d) => d.completed_count),
          borderColor: 'rgb(16, 185, 129)',
          backgroundColor: 'rgba(16, 185, 129, 0.16)',
          fill: true,
          tension: 0.3,
          pointRadius: 2.5,
          pointHoverRadius: 5,
          yAxisID: 'y',
        },
        {
          label: t('admin.commerce.charts.uncompletedOrders'),
          data: props.data.map((d) => d.uncompleted_count),
          borderColor: 'rgb(245, 158, 11)',
          backgroundColor: 'rgba(245, 158, 11, 0.10)',
          fill: true,
          tension: 0.3,
          pointRadius: 2.5,
          pointHoverRadius: 5,
          yAxisID: 'y',
        },
        {
          label: t('admin.commerce.charts.completionRateAxis'),
          data: props.data.map((d) => d.completion_rate),
          borderColor: 'rgb(59, 130, 246)',
          backgroundColor: 'rgba(59, 130, 246, 0.08)',
          borderDash: [5, 4],
          fill: false,
          tension: 0.3,
          pointRadius: 2.5,
          pointHoverRadius: 5,
          yAxisID: 'y1',
        },
      ],
    }
  }

  const currencies = [
    ...new Set(props.data.flatMap((d) => Object.keys(d.paid_amount_by_currency || {}))),
  ].sort()

  return {
    labels,
    datasets: currencies.map((currency, idx) => {
      const [borderColor, backgroundColor] = currencyPalette[idx % currencyPalette.length]
      return {
        label: `${currency}`,
        data: props.data.map((d) => d.paid_amount_by_currency?.[currency] || 0),
        borderColor,
        backgroundColor,
        fill: true,
        tension: 0.3,
        pointRadius: 2.5,
        pointHoverRadius: 5,
        yAxisID: 'y',
      }
    }),
  }
})

const chartOptions = computed<ChartOptions<'line'>>(() => {
  const mutedText = '#94a3b8'
  const gridColor = 'rgba(148, 163, 184, 0.14)'

  if (mode.value === 'orders') {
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
          ticks: { color: mutedText, precision: 0 },
          grid: { color: gridColor },
          title: { display: true, text: t('admin.commerce.charts.orderCountAxis'), color: mutedText },
        },
        y1: {
          type: 'linear',
          position: 'right',
          min: 0,
          max: 100,
          ticks: { color: mutedText, callback: (v) => `${v}%` },
          grid: { drawOnChartArea: false },
          title: { display: true, text: t('admin.commerce.charts.completionRateAxis'), color: mutedText },
        },
      },
      plugins: {
        legend: { position: 'top', labels: { color: mutedText, usePointStyle: true, boxWidth: 8 } },
      },
    }
  }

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
        ticks: { color: mutedText },
        grid: { color: gridColor },
        title: { display: true, text: t('admin.commerce.charts.amountAxis'), color: mutedText },
      },
    },
    plugins: {
      legend: { position: 'top', labels: { color: mutedText, usePointStyle: true, boxWidth: 8 } },
    },
  }
})
</script>
