<template>
  <component
    :is="clickable ? 'button' : 'span'"
    :type="clickable ? 'button' : undefined"
    data-testid="plaza-health-badge"
    :data-status="status"
    class="inline-flex items-center gap-1.5 whitespace-nowrap transition"
    :class="[
      size === 'dot' ? '' : pillContainerClass,
      clickable ? 'cursor-pointer hover:opacity-85' : ''
    ]"
    :title="tooltipText"
    @click="clickable ? $emit('click', $event) : undefined"
  >
    <!-- Status dot (with subtle pulse ring for healthy when md) -->
    <span class="relative inline-flex shrink-0" :class="dotWrapperClass">
      <span
        v-if="status === 'healthy' && size !== 'dot'"
        class="absolute inline-flex h-full w-full animate-ping rounded-full bg-emerald-400 opacity-50"
      />
      <span class="relative inline-flex rounded-full" :class="[dotWrapperClass, dotColorClass]" />
    </span>

    <!-- Compact or full label / metrics -->
    <template v-if="size !== 'dot'">
      <span v-if="showLabel" class="font-medium" :class="labelColorClass">
        {{ statusLabel }}
      </span>
      <span
        v-if="successRate != null"
        class="font-mono font-semibold tabular-nums"
        :class="labelColorClass"
      >
        {{ formatSuccessRate(successRate) }}
      </span>
      <span
        v-if="p50TtftMs != null && p50TtftMs > 0"
        class="font-mono tabular-nums text-gray-500 dark:text-dark-300"
      >
        {{ formatTtft(p50TtftMs) }}
      </span>
      <span
        v-else-if="avgDurationMs != null && avgDurationMs > 0"
        class="font-mono tabular-nums text-gray-500 dark:text-dark-300"
      >
        {{ formatDuration(avgDurationMs) }}
      </span>
    </template>
  </component>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { PlazaHealthStatus } from '../../data/datasources/modelPlazaDatasource'
import { formatDuration, formatSuccessRate, formatTtft } from '../utils/plazaHealth'

const props = withDefaults(
  defineProps<{
    status: PlazaHealthStatus
    size?: 'dot' | 'sm' | 'md'
    successRate?: number | null
    p50TtftMs?: number | null
    avgDurationMs?: number | null
    showLabel?: boolean
    clickable?: boolean
    title?: string
  }>(),
  {
    size: 'sm',
    successRate: null,
    p50TtftMs: null,
    avgDurationMs: null,
    showLabel: true,
    clickable: false,
    title: ''
  }
)

defineEmits<{
  click: [event: MouseEvent]
}>()

const { t } = useI18n()

const statusLabel = computed(() => {
  switch (props.status) {
    case 'healthy':
      return t('modelPlaza.health.statusHealthy')
    case 'degraded':
      return t('modelPlaza.health.statusDegraded')
    case 'unhealthy':
      return t('modelPlaza.health.statusUnhealthy')
    default:
      return t('modelPlaza.health.statusIdle')
  }
})

const tooltipText = computed(() => {
  if (props.title) return props.title
  const parts = [statusLabel.value]
  if (props.successRate != null) parts.push(formatSuccessRate(props.successRate))
  if (props.p50TtftMs != null && props.p50TtftMs > 0) parts.push(`TTFT ${formatTtft(props.p50TtftMs)}`)
  return parts.join(' · ')
})

const dotWrapperClass = computed(() => {
  if (props.size === 'md') return 'h-2 w-2'
  return 'h-1.5 w-1.5'
})

const dotColorClass = computed(() => {
  switch (props.status) {
    case 'healthy':
      return 'bg-emerald-500'
    case 'degraded':
      return 'bg-amber-500'
    case 'unhealthy':
      return 'bg-red-500'
    default:
      return 'bg-gray-400 dark:bg-dark-500'
  }
})

const labelColorClass = computed(() => {
  switch (props.status) {
    case 'healthy':
      return 'text-emerald-700 dark:text-emerald-300'
    case 'degraded':
      return 'text-amber-700 dark:text-amber-300'
    case 'unhealthy':
      return 'text-red-700 dark:text-red-300'
    default:
      return 'text-gray-500 dark:text-dark-400'
  }
})

const pillContainerClass = computed(() => {
  const padding = props.size === 'md' ? 'rounded-lg px-2.5 py-1 text-xs' : 'rounded-md px-1.5 py-0.5 text-[11px]'
  switch (props.status) {
    case 'healthy':
      return `${padding} bg-emerald-50 ring-1 ring-inset ring-emerald-500/20 dark:bg-emerald-900/25`
    case 'degraded':
      return `${padding} bg-amber-50 ring-1 ring-inset ring-amber-500/25 dark:bg-amber-900/25`
    case 'unhealthy':
      return `${padding} bg-red-50 ring-1 ring-inset ring-red-500/25 dark:bg-red-900/25`
    default:
      return `${padding} bg-gray-100 ring-1 ring-inset ring-gray-500/15 dark:bg-dark-700/70`
  }
})
</script>
