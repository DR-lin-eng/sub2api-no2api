<template>
  <section v-if="visible" data-testid="monitor-user-ranking">
    <div class="mb-2 flex items-center justify-between gap-3">
      <h3 class="text-sm font-semibold text-gray-900 dark:text-gray-100">
        {{ t('channelStatus.ranking.title') }}
      </h3>
      <div class="flex gap-1" role="group">
        <button
          v-for="option in windowOptions"
          :key="option.value"
          type="button"
          class="rounded px-2 py-0.5 text-xs"
          :class="option.value === window
            ? 'bg-primary-600 text-white'
            : 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300'"
          :aria-pressed="option.value === window"
          @click="window = option.value"
        >
          {{ option.label }}
        </button>
      </div>
    </div>
    <div v-if="loading" class="py-4 text-center text-xs text-gray-500">
      {{ t('common.loading') }}
    </div>
    <div v-else-if="items.length === 0" class="py-4 text-center text-xs text-gray-500">
      {{ t('channelStatus.ranking.empty') }}
    </div>
    <table v-else class="w-full text-left text-sm">
      <thead class="border-b border-gray-200 dark:border-dark-700">
        <tr class="text-xs uppercase tracking-wider text-gray-500 dark:text-gray-400">
          <th class="py-2 pr-3">{{ t('channelStatus.ranking.rank') }}</th>
          <th class="py-2 pr-3">{{ t('channelStatus.ranking.user') }}</th>
          <th class="py-2 pr-3">{{ t('channelStatus.ranking.requests') }}</th>
          <th class="py-2 pr-3">{{ t('channelStatus.ranking.successRate') }}</th>
          <th class="py-2 pr-3">{{ t('channelStatus.ranking.ttft', { unit: latencyUnit }) }}</th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="item in items"
          :key="item.rank"
          class="border-b border-gray-100 dark:border-dark-800"
          :class="item.is_self ? 'bg-primary-50 dark:bg-primary-900/20' : ''"
        >
          <td class="py-2 pr-3 tabular-nums text-gray-500">{{ item.rank }}</td>
          <td class="py-2 pr-3 font-medium text-gray-900 dark:text-gray-100">
            {{ item.display_label }}
            <span v-if="item.is_self" class="ml-1 text-xs text-primary-600 dark:text-primary-400">
              ({{ t('channelStatus.ranking.self') }})
            </span>
          </td>
          <td class="py-2 pr-3 tabular-nums text-gray-700 dark:text-gray-300">{{ item.request_count }}</td>
          <td class="py-2 pr-3 tabular-nums text-gray-700 dark:text-gray-300">
            {{ item.success_rate == null ? '-' : formatPercent(item.success_rate) }}
          </td>
          <td class="py-2 pr-3 tabular-nums text-gray-700 dark:text-gray-300">{{ formatLatency(item.avg_ttft_ms) }}</td>
        </tr>
      </tbody>
    </table>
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
const visible = computed(() => enabled.value || loading.value)
const windowOptions = computed(() => [
  { value: '1h' as MonitorRankingWindow, label: t('channelStatus.ranking.window1h') },
  { value: '24h' as MonitorRankingWindow, label: t('channelStatus.ranking.window24h') },
])

let controller: AbortController | null = null

async function load() {
  controller?.abort()
  const current = new AbortController()
  controller = current
  loading.value = true
  try {
    const result = await (props.fetchRanking ?? fetchUserRanking)(props.monitorId, window.value, { signal: current.signal })
    if (controller !== current) return
    enabled.value = result.enabled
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

watch(() => [props.monitorId, window.value] as const, () => void load(), { immediate: true })
onBeforeUnmount(() => controller?.abort())
</script>
