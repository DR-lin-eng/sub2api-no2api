<template>
  <section
    v-if="visible"
    data-testid="monitor-user-ranking"
    class="rounded-xl border border-gray-200 bg-white p-4 dark:border-dark-700 dark:bg-dark-900/50"
  >
    <div class="mb-3 flex flex-wrap items-center justify-between gap-3">
      <div class="flex items-center gap-2">
        <h3 class="text-sm font-semibold text-gray-900 dark:text-gray-100">
          {{ t('channelStatus.ranking.title') }}
        </h3>
        <span
          v-if="loading"
          data-testid="monitor-user-ranking-inline-loading"
          class="inline-flex items-center gap-1.5 text-xs text-gray-500 dark:text-gray-400"
        >
          <span
            class="h-3 w-3 animate-spin rounded-full border-2 border-primary-500 border-t-transparent"
            aria-hidden="true"
          />
          {{ t('common.loading') }}
        </span>
      </div>
      <div
        class="flex gap-1"
        role="group"
        :aria-label="t('channelStatus.ranking.windowGroupLabel')"
      >
        <button
          v-for="option in windowOptions"
          :key="option.value"
          type="button"
          :disabled="loading"
          class="rounded-md px-2.5 py-1 text-xs font-medium whitespace-nowrap transition-colors disabled:cursor-not-allowed disabled:opacity-60"
          :class="option.value === window
            ? 'bg-primary-600 text-white'
            : 'bg-gray-100 text-gray-600 hover:bg-gray-200 dark:bg-dark-700 dark:text-gray-300 dark:hover:bg-dark-600'"
          :aria-pressed="option.value === window"
          @click="window = option.value"
        >
          {{ option.label }}
        </button>
      </div>
    </div>

    <div
      v-if="loading && items.length === 0"
      class="py-6 text-center text-xs text-gray-500 dark:text-gray-400"
    >
      {{ t('common.loading') }}
    </div>
    <div
      v-else-if="items.length === 0"
      class="py-6 text-center text-xs text-gray-500 dark:text-gray-400"
    >
      {{ t('channelStatus.ranking.empty') }}
    </div>
    <div v-else class="overflow-x-auto">
      <table
        class="w-full min-w-[460px] text-left text-sm transition-opacity"
        :class="loading ? 'opacity-60' : ''"
      >
        <thead class="border-b border-gray-200 dark:border-dark-700">
          <tr class="text-xs uppercase tracking-wider text-gray-500 dark:text-gray-400">
            <th class="whitespace-nowrap py-2 pl-2 pr-3">{{ t('channelStatus.ranking.rank') }}</th>
            <th class="whitespace-nowrap py-2 pr-3">{{ t('channelStatus.ranking.user') }}</th>
            <th class="whitespace-nowrap py-2 pr-3">{{ t('channelStatus.ranking.requests') }}</th>
            <th class="whitespace-nowrap py-2 pr-3">{{ t('channelStatus.ranking.successRate') }}</th>
            <th class="whitespace-nowrap py-2 pr-3">{{ t('channelStatus.ranking.ttft', { unit: latencyUnit }) }}</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="item in items"
            :key="item.rank"
            class="border-b border-gray-100 last:border-b-0 dark:border-dark-800"
            :class="item.is_self ? 'bg-primary-50/70 dark:bg-primary-900/20' : ''"
          >
            <td class="whitespace-nowrap py-2 pl-2 pr-3 tabular-nums">
              <span
                v-if="item.rank <= 3"
                class="inline-flex h-5 w-5 items-center justify-center rounded-full text-xs font-bold"
                :class="rankBadgeClass(item.rank)"
              >
                {{ item.rank }}
              </span>
              <span v-else class="inline-block w-5 text-center text-gray-500 dark:text-gray-400">
                {{ item.rank }}
              </span>
            </td>
            <td class="py-2 pr-3 font-medium text-gray-900 dark:text-gray-100">
              <div class="flex items-center gap-1.5">
                <span class="truncate">{{ item.display_label }}</span>
                <span
                  v-if="item.is_self"
                  class="inline-flex shrink-0 items-center rounded-full bg-primary-100 px-1.5 py-0.5 text-[11px] font-medium text-primary-700 dark:bg-primary-900/40 dark:text-primary-300"
                >
                  {{ t('channelStatus.ranking.self') }}
                </span>
              </div>
              <div
                v-if="item.user_id != null"
                class="font-mono text-xs font-normal text-gray-500 dark:text-gray-400"
              >
                #{{ item.user_id }}
              </div>
            </td>
            <td
              class="whitespace-nowrap py-2 pr-3 tabular-nums text-gray-700 dark:text-gray-300"
              :title="t('channelStatus.ranking.requestBreakdown', { success: item.success_count, failed: item.failure_count })"
            >
              {{ item.request_count }}
            </td>
            <td
              class="whitespace-nowrap py-2 pr-3 font-medium tabular-nums"
              :class="successRateClass(item.success_rate)"
            >
              {{ item.success_rate == null ? '-' : formatPercent(item.success_rate) }}
            </td>
            <td class="whitespace-nowrap py-2 pr-3 tabular-nums text-gray-700 dark:text-gray-300">
              {{ formatLatency(item.avg_ttft_ms) }}
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/core/stores/appStore'
import { extractApiErrorMessage } from '@/core/utils/apiError'
import {
  userRanking as fetchUserRanking,
  type MonitorRankingWindow,
  type MonitorUserRanking,
  type MonitorUserRankingItem,
} from '@/features/channel-monitor-user/data/datasources/channelMonitorUserDatasource'
import { useChannelMonitorFormat } from '@/features/channel-monitor-user/presentation/composables/useChannelMonitorFormat'

const props = defineProps<{
  monitorId: number
  fetchRanking?: (id: number, window: MonitorRankingWindow, options?: { signal?: AbortSignal }) => Promise<MonitorUserRanking>
}>()

const { t } = useI18n()
const appStore = useAppStore()
const { latencyUnit, formatLatency, formatPercent } = useChannelMonitorFormat()

const window = ref<MonitorRankingWindow>('24h')
const enabled = ref(false)
const loading = ref(false)
const items = ref<MonitorUserRankingItem[]>([])
const visible = computed(() => enabled.value === true)
const windowOptions = computed(() => [
  { value: '1h' as MonitorRankingWindow, label: t('channelStatus.ranking.window1h') },
  { value: '24h' as MonitorRankingWindow, label: t('channelStatus.ranking.window24h') },
])

let controller: AbortController | null = null

function rankBadgeClass(rank: number): string {
  if (rank === 1) return 'bg-amber-100 text-amber-800 dark:bg-amber-500/20 dark:text-amber-300'
  if (rank === 2) return 'bg-gray-200 text-gray-700 dark:bg-gray-600/40 dark:text-gray-200'
  return 'bg-orange-100 text-orange-800 dark:bg-orange-500/20 dark:text-orange-300'
}

function successRateClass(rate: number | null): string {
  if (rate == null) return 'text-gray-400 dark:text-gray-500'
  if (rate >= 95) return 'text-emerald-600 dark:text-emerald-400'
  if (rate >= 80) return 'text-amber-600 dark:text-amber-400'
  return 'text-rose-600 dark:text-rose-400'
}

async function load() {
  controller?.abort()
  const current = new AbortController()
  controller = current
  loading.value = true
  try {
    const result = await (props.fetchRanking ?? fetchUserRanking)(props.monitorId, window.value, { signal: current.signal })
    if (controller !== current) return
    enabled.value = result.enabled === true
    items.value = result.items ?? []
  } catch (err: unknown) {
    if (controller !== current || current.signal.aborted) return
    enabled.value = false
    items.value = []
    appStore.showError(extractApiErrorMessage(err, t('channelStatus.ranking.loadError')))
  } finally {
    if (controller === current) loading.value = false
  }
}

watch(
  () => [props.monitorId, window.value] as const,
  ([nextMonitorId], prev) => {
    if (prev && prev[0] !== nextMonitorId) {
      enabled.value = false
      items.value = []
    }
    void load()
  },
  { immediate: true },
)
onBeforeUnmount(() => controller?.abort())
</script>
