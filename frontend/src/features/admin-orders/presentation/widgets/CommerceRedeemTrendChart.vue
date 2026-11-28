<template>
  <div class="card p-4">
    <div class="mb-4 flex items-center justify-between gap-2">
      <h3 class="text-sm font-semibold text-gray-900 dark:text-white">
        {{ t('admin.commerce.charts.redeemTrendTitle') }}
      </h3>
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
import { computed } from 'vue'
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
import type { CommerceDailyRedeemStat } from '@/features/admin-orders/data/dtos/adminPaymentDtos'

ChartJS.register(CategoryScale, LinearScale, PointElement, LineElement, Tooltip, Legend, Filler)

const { t } = useI18n()

const props = defineProps<{
  data: CommerceDailyRedeemStat[]
  loading?: boolean
}>()

const hasActivity = computed(() =>
  Boolean(props.data?.some((d) => d.redemptions > 0 || d.balance_usd > 0)),
)

const chartData = computed(() => {
  if (!props.data?.length) return null
  return {
    labels: props.data.map((d) => d.date.slice(5)),
    datasets: [
      {
        label: t('admin.commerce.charts.redemptionCount'),
        data: props.data.map((d) => d.redemptions),
        borderColor: 'rgb(99, 102, 241)',
        backgroundColor: 'rgba(99, 102, 241, 0.16)',
        fill: true,
        tension: 0.3,
        pointRadius: 2.5,
        pointHoverRadius: 5,
        yAxisID: 'y',
      },
      {
        label: t('admin.commerce.charts.redeemedBalanceUsd'),
        data: props.data.map((d) => d.balance_usd),
        borderColor: 'rgb(20, 184, 166)',
        backgroundColor: 'rgba(20, 184, 166, 0.10)',
        fill: false,
        tension: 0.3,
        pointRadius: 2.5,
        pointHoverRadius: 5,
        yAxisID: 'y1',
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
        ticks: { color: mutedText, precision: 0 },
        grid: { color: gridColor },
        title: { display: true, text: t('admin.commerce.charts.redemptionCount'), color: mutedText },
      },
      y1: {
        type: 'linear',
        position: 'right',
        beginAtZero: true,
        ticks: { color: mutedText },
        grid: { drawOnChartArea: false },
        title: { display: true, text: t('admin.commerce.charts.redeemedBalanceUsd'), color: mutedText },
      },
    },
    plugins: {
      legend: { position: 'top', labels: { color: mutedText, usePointStyle: true, boxWidth: 8 } },
    },
  }
})
</script>
