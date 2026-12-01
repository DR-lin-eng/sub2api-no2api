<template>
  <!-- 5h Window -->
  <UsageProgressBar
    v-if="usage.five_hour"
    label="5h"
    :utilization="usage.five_hour.utilization"
    :resets-at="usage.five_hour.resets_at"
    :window-stats="usage.five_hour.window_stats"
    :estimated-total-cost="estimateUsageWindowTotalCost(usage.five_hour)"
    color="indigo"
  />

  <!-- 7d Window (OAuth or Setup Token with passive samples) -->
  <UsageProgressBar
    v-if="usage.seven_day"
    label="7d"
    :utilization="usage.seven_day.utilization"
    :resets-at="usage.seven_day.resets_at"
    :window-stats="usage.seven_day.window_stats"
    :estimated-total-cost="estimateUsageWindowTotalCost(usage.seven_day)"
    color="emerald"
  />

  <!-- 7d Sonnet Window (OAuth only) -->
  <UsageProgressBar
    v-if="usage.seven_day_sonnet"
    label="7d S"
    :utilization="usage.seven_day_sonnet.utilization"
    :resets-at="usage.seven_day_sonnet.resets_at"
    color="purple"
  />

  <!-- 7d Fable Window (7d_oi) -->
  <UsageProgressBar
    v-if="usage.seven_day_fable"
    label="7d F"
    :utilization="usage.seven_day_fable.utilization"
    :resets-at="usage.seven_day_fable.resets_at"
    color="amber"
  />
</template>

<script setup lang="ts">
import type { AccountUsageInfo } from '@/types'
import { estimateUsageWindowTotalCost } from '../usageWindowCostEstimate'
import UsageProgressBar from './UsageProgressBar.vue'

defineProps<{ usage: AccountUsageInfo }>()
</script>
