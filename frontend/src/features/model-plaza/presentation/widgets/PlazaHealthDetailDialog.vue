<template>
  <Teleport to="body">
    <div
      v-if="show && health"
      data-testid="plaza-health-detail-dialog"
      class="fixed inset-0 z-50 flex items-center justify-center bg-gray-950/50 p-4 backdrop-blur-[2px]"
      @click.self="$emit('close')"
    >
      <div
        class="w-full max-w-md overflow-hidden rounded-2xl border border-gray-200 bg-white shadow-2xl dark:border-dark-700 dark:bg-dark-900"
        role="dialog"
        aria-modal="true"
        :aria-label="t('modelPlaza.health.detailTitle')"
      >
        <!-- Header -->
        <div class="flex items-start justify-between gap-3 border-b border-gray-100 px-5 py-4 dark:border-dark-800">
          <div class="min-w-0 space-y-1">
            <div class="flex flex-wrap items-center gap-2">
              <h3 class="truncate font-mono text-sm font-bold text-gray-900 dark:text-white">
                {{ modelName }}
              </h3>
              <PlazaHealthBadge :status="health.status" size="sm" />
            </div>
            <p class="text-xs text-gray-500 dark:text-dark-400">
              {{ groupName }} · {{ t('modelPlaza.health.windowMeta', { window: health.window_used || '15m', count: health.sample_count }) }}
            </p>
          </div>
          <button
            type="button"
            data-testid="plaza-health-dialog-close"
            class="rounded-lg p-1 text-gray-400 transition hover:bg-gray-100 hover:text-gray-700 dark:hover:bg-dark-800 dark:hover:text-gray-200"
            @click="$emit('close')"
          >
            <Icon name="x" size="sm" />
          </button>
        </div>

        <!-- Body: KPI Grid + 6h Timeline -->
        <div class="space-y-4 px-5 py-4">
          <div class="grid grid-cols-2 gap-2.5">
            <div class="rounded-xl border border-gray-100 bg-gray-50/80 p-3 dark:border-dark-800 dark:bg-dark-800/60">
              <div class="text-[11px] text-gray-500 dark:text-dark-400">
                {{ t('modelPlaza.health.successRate') }}
              </div>
              <div class="mt-1 font-mono text-lg font-bold tabular-nums text-gray-900 dark:text-white">
                {{ formatSuccessRate(health.success_rate) }}
              </div>
            </div>

            <div class="rounded-xl border border-gray-100 bg-gray-50/80 p-3 dark:border-dark-800 dark:bg-dark-800/60">
              <div class="text-[11px] text-gray-500 dark:text-dark-400">
                {{ isMedia ? t('modelPlaza.health.avgDuration') : t('modelPlaza.health.p50Ttft') }}
              </div>
              <div class="mt-1 font-mono text-lg font-bold tabular-nums text-gray-900 dark:text-white">
                {{ isMedia ? formatDuration(health.avg_duration_ms) : formatTtft(health.p50_ttft_ms) }}
              </div>
            </div>

            <div v-if="!isMedia" class="rounded-xl border border-gray-100 bg-gray-50/80 p-3 dark:border-dark-800 dark:bg-dark-800/60">
              <div class="text-[11px] text-gray-500 dark:text-dark-400">
                {{ t('modelPlaza.health.p95Ttft') }}
              </div>
              <div class="mt-1 font-mono text-lg font-bold tabular-nums text-gray-900 dark:text-white">
                {{ formatTtft(health.p95_ttft_ms) }}
              </div>
            </div>

            <div v-if="!isMedia" class="rounded-xl border border-gray-100 bg-gray-50/80 p-3 dark:border-dark-800 dark:bg-dark-800/60">
              <div class="text-[11px] text-gray-500 dark:text-dark-400">
                {{ t('modelPlaza.health.avgTps') }}
              </div>
              <div class="mt-1 font-mono text-lg font-bold tabular-nums text-gray-900 dark:text-white">
                {{ formatTps(health.avg_tps) }}
              </div>
            </div>
          </div>

          <!-- 6-hour 12-bucket trend -->
          <div class="space-y-2 rounded-xl border border-gray-100 bg-gray-50/60 p-3.5 dark:border-dark-800 dark:bg-dark-800/40">
            <div class="flex items-center justify-between text-xs">
              <span class="font-medium text-gray-700 dark:text-dark-200">
                {{ t('modelPlaza.health.trend6h') }}
              </span>
              <span class="text-[11px] text-gray-400 dark:text-dark-400">
                {{ t('modelPlaza.health.bucketInterval') }}
              </span>
            </div>
            <div class="flex h-7 items-stretch gap-1" data-testid="plaza-health-dialog-buckets">
              <span
                v-for="(code, idx) in buckets"
                :key="idx"
                class="flex-1 rounded-sm transition-transform hover:scale-y-110"
                :class="bucketColorClass(code)"
                :title="bucketTooltip(code, idx)"
              />
            </div>
            <div class="flex items-center justify-between text-[10px] font-mono text-gray-400 dark:text-dark-500">
              <span>-6h</span>
              <span>-3h</span>
              <span>{{ trendTimeText || t('modelPlaza.health.now') }}</span>
            </div>
          </div>

          <!-- Footer note -->
          <div class="flex flex-wrap items-center justify-between gap-2 text-[11px] text-gray-400 dark:text-dark-400">
            <span>{{ t('modelPlaza.health.passiveNote') }}</span>
            <span v-if="updatedAtText" class="font-mono">{{ updatedAtText }}</span>
          </div>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import PlazaHealthBadge from './PlazaHealthBadge.vue'
import type { PlazaModelHealth } from '../../data/datasources/modelPlazaDatasource'
import {
  formatDuration,
  formatSuccessRate,
  formatTps,
  formatTtft,
  parseBuckets6h,
  type BucketCode
} from '../utils/plazaHealth'

const props = defineProps<{
  show: boolean
  modelName: string
  groupName: string
  health: PlazaModelHealth | null
  updatedAt?: string | null
  trendUpdatedAt?: string | null
}>()

const emit = defineEmits<{
  close: []
}>()

const { t } = useI18n()

const isMedia = computed(
  () =>
    props.health?.avg_duration_ms != null &&
    props.health.p50_ttft_ms == null &&
    props.health.avg_tps == null
)

const buckets = computed(() => parseBuckets6h(props.health?.buckets_6h))

const updatedAtText = computed(() => formatSnapshotTime(props.updatedAt))
const trendTimeText = computed(() => formatSnapshotTime(props.trendUpdatedAt))

function formatSnapshotTime(value: string | null | undefined): string {
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  return date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' })
}

function bucketColorClass(code: BucketCode): string {
  switch (code) {
    case 'g':
      return 'bg-emerald-500'
    case 'w':
      return 'bg-amber-400'
    case 'r':
      return 'bg-red-500'
    default:
      return 'bg-gray-200 dark:bg-dark-700'
  }
}

function bucketTooltip(code: BucketCode, idx: number): string {
  const hoursAgoStart = ((12 - idx) * 0.5).toFixed(1).replace(/\.0$/, '')
  const hoursAgoEnd = ((11 - idx) * 0.5).toFixed(1).replace(/\.0$/, '')
  const range = `-${hoursAgoStart}h ~ -${hoursAgoEnd}h`
  switch (code) {
    case 'g':
      return `${range}: ${t('modelPlaza.health.statusHealthy')}`
    case 'w':
      return `${range}: ${t('modelPlaza.health.statusDegraded')}`
    case 'r':
      return `${range}: ${t('modelPlaza.health.statusUnhealthy')}`
    default:
      return `${range}: ${t('modelPlaza.health.statusIdle')}`
  }
}

function onKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape' && props.show) {
    emit('close')
  }
}

onMounted(() => {
  document.addEventListener('keydown', onKeydown)
})

onUnmounted(() => {
  document.removeEventListener('keydown', onKeydown)
})
</script>
