<template>
  <!-- Unlimited Badge -->
  <div v-if="unlimited">
    <div
      v-if="variant === 'card'"
      class="flex items-center justify-center rounded-xl bg-gradient-to-r from-emerald-50 to-teal-50 py-6 dark:from-emerald-900/20 dark:to-teal-900/20"
    >
      <div class="flex items-center gap-3">
        <span class="text-4xl text-emerald-600 dark:text-emerald-400">∞</span>
        <div>
          <p class="text-sm font-medium text-emerald-700 dark:text-emerald-300">
            {{ t('userSubscriptions.unlimited') }}
          </p>
          <p class="text-xs text-emerald-600/70 dark:text-emerald-400/70">
            {{ t('userSubscriptions.unlimitedDesc') }}
          </p>
        </div>
      </div>
    </div>
    <div
      v-else-if="variant === 'table'"
      class="flex items-center gap-2 rounded-lg bg-gradient-to-r from-emerald-50 to-teal-50 px-3 py-2 dark:from-emerald-900/20 dark:to-teal-900/20"
    >
      <span class="text-lg text-emerald-600 dark:text-emerald-400">∞</span>
      <span class="text-xs font-medium text-emerald-700 dark:text-emerald-300">
        {{ t('admin.subscriptions.unlimited') }}
      </span>
    </div>
    <div
      v-else
      class="flex items-center gap-2 rounded-lg bg-gradient-to-r from-emerald-50 to-teal-50 px-2.5 py-1.5 dark:from-emerald-900/20 dark:to-teal-900/20"
    >
      <span class="text-lg text-emerald-600 dark:text-emerald-400">∞</span>
      <span class="text-xs font-medium text-emerald-700 dark:text-emerald-300">
        {{ t('subscriptionProgress.unlimited') }}
      </span>
    </div>
  </div>

  <!-- Card variant (User SubscriptionsPage) -->
  <div v-else-if="variant === 'card'" class="space-y-4">
    <div v-for="row in rows" :key="row.period" class="space-y-2">
      <div class="flex items-center justify-between gap-2">
        <span class="text-sm font-medium text-gray-700 dark:text-gray-300">
          {{ row.label }}
        </span>
        <div class="flex items-center gap-2 text-sm tabular-nums">
          <span class="text-gray-500 dark:text-dark-400">
            ${{ row.used.toFixed(2) }} / ${{ row.limit.toFixed(2) }}
          </span>
          <span
            v-if="showPercentage"
            class="rounded bg-gray-100 px-1.5 py-0.5 text-xs font-medium text-gray-600 dark:bg-dark-700 dark:text-gray-300"
          >
            {{ row.percentLabel }}
          </span>
        </div>
      </div>
      <div class="relative h-2 overflow-hidden rounded-full bg-gray-200 dark:bg-dark-600">
        <div
          class="absolute inset-y-0 left-0 rounded-full transition-all duration-300"
          :class="row.barClass"
          :style="{ width: row.width }"
        ></div>
      </div>
      <p
        v-if="showResetTime && row.resetText"
        class="text-xs tabular-nums text-gray-500 dark:text-dark-400"
      >
        {{ row.resetText }}
      </p>
    </div>
  </div>

  <!-- Table variant (Admin SubscriptionsPage) -->
  <div v-else-if="variant === 'table'" class="w-full min-w-0 space-y-2 sm:min-w-[280px]">
    <div v-for="row in rows" :key="row.period" class="space-y-1">
      <div class="flex flex-wrap items-center justify-between gap-x-2 gap-y-1 sm:flex-nowrap">
        <span class="w-10 flex-shrink-0 text-left text-xs font-medium text-gray-500 dark:text-gray-400">
          {{ row.label }}
        </span>
        <div class="order-3 h-1.5 w-full rounded-full bg-gray-200 dark:bg-dark-600 sm:order-none sm:w-auto sm:flex-1">
          <div
            class="h-1.5 rounded-full transition-all"
            :class="row.barClass"
            :style="{ width: row.width }"
          ></div>
        </div>
        <span class="whitespace-nowrap text-xs tabular-nums text-gray-600 dark:text-gray-300">
          ${{ row.used.toFixed(2) }}
          <span class="text-gray-400">/</span>
          ${{ row.limit.toFixed(2) }}
          <span v-if="showPercentage" class="ml-1 text-[11px] text-gray-400 dark:text-gray-500">
            ({{ row.percentLabel }})
          </span>
        </span>
      </div>
      <div
        v-if="showResetTime && row.resetText"
        class="flex items-center gap-1 text-[10px] tabular-nums text-blue-600 dark:text-blue-400 sm:pl-12"
      >
        <svg
          class="h-3 w-3 shrink-0"
          fill="none"
          viewBox="0 0 24 24"
          stroke="currentColor"
          stroke-width="2"
        >
          <path
            stroke-linecap="round"
            stroke-linejoin="round"
            d="M12 8v4l3 3m6-3a9 9 0 11-18 0 9 9 0 0118 0z"
          />
        </svg>
        <span>{{ row.resetText }}</span>
      </div>
    </div>
  </div>

  <!-- Mini variant (SubscriptionProgressMini dropdown) -->
  <div v-else class="space-y-1.5">
    <div v-for="row in rows" :key="row.period" class="flex items-center gap-2">
      <span class="w-8 flex-shrink-0 text-[10px] text-gray-500">{{ row.label }}</span>
      <div class="h-1.5 min-w-0 flex-1 rounded-full bg-gray-200 dark:bg-dark-600">
        <div
          class="h-1.5 rounded-full transition-all"
          :class="row.barClass"
          :style="{ width: row.width }"
        ></div>
      </div>
      <span class="w-24 flex-shrink-0 text-right text-[10px] tabular-nums text-gray-500">
        ${{ row.used.toFixed(2) }}/${{ row.limit.toFixed(2) }}
      </span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { UserSubscription } from '@/types'
import {
  getQuotaPercentage,
  getQuotaProgressBarClass,
  getQuotaProgressWidth,
  getRemainingDurationParts,
  isOneTimeDailyQuota,
  isUnlimitedSubscription,
  type RemainingDurationParts
} from '@/core/utils/subscriptionQuota'

export interface QuotaResetTimestamps {
  daily?: string | null
  weekly?: string | null
  monthly?: string | null
}

type QuotaPeriod = 'daily' | 'weekly' | 'monthly'

interface Props {
  subscription: UserSubscription
  variant?: 'card' | 'table' | 'mini'
  now?: Date
  resetAt?: QuotaResetTimestamps | null
  showPercentage?: boolean
  showResetTime?: boolean
}

const props = withDefaults(defineProps<Props>(), {
  variant: 'card',
  now: undefined,
  resetAt: null,
  showPercentage: true,
  showResetTime: true
})

const { t } = useI18n()

const unlimited = computed(() => isUnlimitedSubscription(props.subscription))

function formatResetDuration(parts: RemainingDurationParts): string {
  if (parts.days > 0) {
    return t('userSubscriptions.resetInDaysHours', { days: parts.days, hours: parts.hours })
  }
  if (parts.hours > 0) {
    return t('userSubscriptions.resetInHoursMinutes', {
      hours: parts.hours,
      minutes: parts.minutes
    })
  }
  return t('userSubscriptions.resetInMinutes', { minutes: parts.minutes })
}

function formatQuotaEndDuration(parts: RemainingDurationParts): string {
  if (parts.days > 0) {
    return t('userSubscriptions.quotaEndsInDaysHours', { days: parts.days, hours: parts.hours })
  }
  if (parts.hours > 0) {
    return t('userSubscriptions.quotaEndsInHoursMinutes', {
      hours: parts.hours,
      minutes: parts.minutes
    })
  }
  return t('userSubscriptions.quotaEndsInMinutes', { minutes: parts.minutes })
}

function getWindowNotActiveLabel(): string {
  return props.variant === 'card'
    ? t('userSubscriptions.windowNotActive')
    : t('admin.subscriptions.windowNotActive')
}

function resolveResetText(
  period: QuotaPeriod,
  windowStart: string | null,
  explicitResetAt: string | null | undefined,
  nowDate: Date
): string | null {
  if (!props.showResetTime || props.variant === 'mini') return null
  if (!windowStart && !explicitResetAt) return null

  if (period === 'daily' && isOneTimeDailyQuota(props.subscription) && props.subscription.expires_at) {
    const parts = getRemainingDurationParts(props.subscription.expires_at, nowDate)
    return parts ? formatQuotaEndDuration(parts) : getWindowNotActiveLabel()
  }

  let targetEnd: Date | null = null
  if (explicitResetAt) {
    const parsed = new Date(explicitResetAt)
    if (Number.isFinite(parsed.getTime())) {
      targetEnd = parsed
    }
  }

  if (!targetEnd && windowStart) {
    const start = new Date(windowStart)
    if (Number.isFinite(start.getTime())) {
      const hours = period === 'daily' ? 24 : period === 'weekly' ? 168 : 720
      targetEnd = new Date(start.getTime() + hours * 60 * 60 * 1000)
    }
  }

  if (!targetEnd) return getWindowNotActiveLabel()
  const parts = getRemainingDurationParts(targetEnd, nowDate)
  return parts ? formatResetDuration(parts) : getWindowNotActiveLabel()
}

function getPeriodLabel(period: QuotaPeriod): string {
  if (props.variant === 'mini') {
    if (period === 'daily') return t('subscriptionProgress.daily')
    if (period === 'weekly') return t('subscriptionProgress.weekly')
    return t('subscriptionProgress.monthly')
  }
  if (props.variant === 'table') {
    if (period === 'daily') return t('admin.subscriptions.daily')
    if (period === 'weekly') return t('admin.subscriptions.weekly')
    return t('admin.subscriptions.monthly')
  }
  if (period === 'daily') return t('userSubscriptions.daily')
  if (period === 'weekly') return t('userSubscriptions.weekly')
  return t('userSubscriptions.monthly')
}

const rows = computed(() => {
  const sub = props.subscription
  const nowDate = props.now ?? new Date()
  const configs: Array<{
    period: QuotaPeriod
    used: number
    limit: number | null | undefined
    windowStart: string | null
    explicitResetAt: string | null | undefined
  }> = [
    {
      period: 'daily',
      used: sub.daily_usage_usd || 0,
      limit: sub.group?.daily_limit_usd,
      windowStart: sub.daily_window_start,
      explicitResetAt: props.resetAt?.daily
    },
    {
      period: 'weekly',
      used: sub.weekly_usage_usd || 0,
      limit: sub.group?.weekly_limit_usd,
      windowStart: sub.weekly_window_start,
      explicitResetAt: props.resetAt?.weekly
    },
    {
      period: 'monthly',
      used: sub.monthly_usage_usd || 0,
      limit: sub.group?.monthly_limit_usd,
      windowStart: sub.monthly_window_start,
      explicitResetAt: props.resetAt?.monthly
    }
  ]

  return configs
    .filter((item): item is typeof item & { limit: number } => Boolean(item.limit && item.limit > 0))
    .map((item) => {
      const pct = Math.min(Math.round(getQuotaPercentage(item.used, item.limit)), 100)
      return {
        period: item.period,
        label: getPeriodLabel(item.period),
        used: item.used,
        limit: item.limit,
        percentLabel: `${pct}%`,
        width: getQuotaProgressWidth(item.used, item.limit),
        barClass: getQuotaProgressBarClass(item.used, item.limit),
        resetText: resolveResetText(item.period, item.windowStart, item.explicitResetAt, nowDate)
      }
    })
})
</script>
