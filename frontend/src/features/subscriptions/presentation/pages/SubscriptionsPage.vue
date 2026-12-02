<template>
  <AppLayout>
    <div class="space-y-6">
      <!-- Loading State (initial load) -->
      <div v-if="loading && subscriptions.length === 0" class="flex justify-center py-12">
        <div
          class="h-8 w-8 animate-spin rounded-full border-2 border-primary-500 border-t-transparent"
        ></div>
      </div>

      <!-- Error State -->
      <div
        v-else-if="loadError && subscriptions.length === 0"
        data-test="subscriptions-error-state"
        class="card p-12 text-center"
      >
        <div
          class="mx-auto mb-4 flex h-16 w-16 items-center justify-center rounded-full bg-red-50 dark:bg-red-900/20"
        >
          <Icon name="exclamationTriangle" size="xl" class="text-red-500 dark:text-red-400" />
        </div>
        <h3 class="mb-2 text-lg font-semibold text-gray-900 dark:text-white">
          {{ t('userSubscriptions.failedToLoad') }}
        </h3>
        <p class="mb-6 text-sm text-gray-500 dark:text-dark-400">
          {{ t('userSubscriptions.failedToLoadDesc') }}
        </p>
        <button
          type="button"
          data-test="subscriptions-retry-btn"
          class="btn btn-primary inline-flex items-center gap-2"
          @click="loadSubscriptions"
        >
          <Icon name="refresh" size="sm" />
          {{ t('userSubscriptions.retry') }}
        </button>
      </div>

      <!-- Empty State -->
      <div
        v-else-if="subscriptions.length === 0"
        data-test="subscriptions-empty-state"
        class="card p-12 text-center"
      >
        <div
          class="mx-auto mb-4 flex h-16 w-16 items-center justify-center rounded-full bg-gray-100 dark:bg-dark-700"
        >
          <Icon name="creditCard" size="xl" class="text-gray-400" />
        </div>
        <h3 class="mb-2 text-lg font-semibold text-gray-900 dark:text-white">
          {{ t('userSubscriptions.noActiveSubscriptions') }}
        </h3>
        <p class="mb-6 text-gray-500 dark:text-dark-400">
          {{ t('userSubscriptions.noActiveSubscriptionsDesc') }}
        </p>
        <button
          v-if="paymentEnabled"
          type="button"
          data-test="subscriptions-browse-plans-btn"
          class="btn btn-primary inline-flex items-center gap-2"
          @click="goToPurchase()"
        >
          <Icon name="creditCard" size="sm" />
          {{ t('userSubscriptions.browsePlans') }}
        </button>
      </div>

      <!-- Content -->
      <template v-else>
        <!-- Summary & Controls Bar -->
        <div
          class="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-gray-200 bg-white px-4 py-3 dark:border-dark-700 dark:bg-dark-800"
        >
          <div class="flex flex-wrap items-center gap-4 text-sm">
            <div class="flex items-center gap-2">
              <span class="h-2 w-2 rounded-full bg-emerald-500"></span>
              <span class="text-gray-600 dark:text-gray-300">
                {{ t('userSubscriptions.activeCountLabel', { count: activeCount }) }}
              </span>
            </div>
            <div
              v-if="expiringSoonCount > 0"
              data-test="expiring-soon-summary"
              class="flex items-center gap-1.5 rounded-full bg-amber-50 px-2.5 py-0.5 text-xs font-medium text-amber-700 dark:bg-amber-900/30 dark:text-amber-300"
            >
              <span>{{ t('userSubscriptions.expiringSoonCountLabel', { count: expiringSoonCount }) }}</span>
            </div>
          </div>

          <div class="flex flex-wrap items-center gap-2">
            <label
              class="inline-flex cursor-pointer select-none items-center gap-2 rounded-lg border border-gray-200 px-3 py-1.5 text-xs font-medium text-gray-700 transition-colors hover:bg-gray-50 dark:border-dark-600 dark:text-gray-300 dark:hover:bg-dark-700"
            >
              <input
                v-model="activeOnly"
                data-test="active-only-toggle"
                type="checkbox"
                class="h-3.5 w-3.5 rounded border-gray-300 text-primary-600 focus:ring-primary-500 dark:border-dark-500 dark:bg-dark-700"
              />
              <span>{{ t('userSubscriptions.activeOnly') }}</span>
            </label>
            <button
              type="button"
              data-test="subscriptions-refresh-btn"
              :disabled="loading"
              class="btn btn-secondary inline-flex items-center gap-1.5 px-3 py-1.5 text-xs"
              :title="t('common.refresh')"
              @click="loadSubscriptions"
            >
              <Icon name="refresh" size="sm" :class="loading ? 'animate-spin' : ''" />
              <span class="hidden sm:inline">{{ t('common.refresh') }}</span>
            </button>
          </div>
        </div>

        <!-- Filtered Empty State (when activeOnly hides all non-active subscriptions) -->
        <div
          v-if="displayedSubscriptions.length === 0"
          data-test="subscriptions-filtered-empty"
          class="card p-10 text-center"
        >
          <p class="mb-4 text-sm text-gray-500 dark:text-dark-400">
            {{ t('userSubscriptions.noMatchingActiveSubscriptions') }}
          </p>
          <div class="flex flex-wrap items-center justify-center gap-3">
            <button
              type="button"
              class="btn btn-secondary text-sm"
              @click="activeOnly = false"
            >
              {{ t('userSubscriptions.showAllSubscriptions') }}
            </button>
            <button
              v-if="paymentEnabled"
              type="button"
              class="btn btn-primary text-sm"
              @click="goToPurchase()"
            >
              {{ t('userSubscriptions.browsePlans') }}
            </button>
          </div>
        </div>

        <!-- Subscriptions Grid -->
        <div v-else class="grid gap-6 lg:grid-cols-2">
          <div
            v-for="subscription in displayedSubscriptions"
            :key="subscription.id"
            data-test="subscription-card"
            class="overflow-hidden rounded-2xl border bg-white dark:bg-dark-800"
            :class="platformBorderClass(subscription.group?.platform || '')"
          >
            <!-- Header -->
            <div
              class="flex flex-wrap items-center justify-between gap-3 border-b border-gray-100 p-4 dark:border-dark-700"
            >
              <div class="flex min-w-0 items-center gap-3">
                <div
                  :class="[
                    'h-2 w-2 shrink-0 rounded-full',
                    platformAccentDotClass(subscription.group?.platform || '')
                  ]"
                />
                <div class="min-w-0">
                  <div class="flex flex-wrap items-center gap-2">
                    <h3 class="truncate font-semibold text-gray-900 dark:text-white">
                      {{ subscription.group?.name || `Group #${subscription.group_id}` }}
                    </h3>
                    <span
                      :class="[
                        'shrink-0 rounded-md border px-2 py-0.5 text-[11px] font-medium',
                        platformBadgeClass(subscription.group?.platform || '')
                      ]"
                    >
                      {{ platformLabel(subscription.group?.platform || '') }}
                    </span>
                  </div>
                  <p
                    v-if="subscription.group?.description"
                    class="mt-0.5 text-xs text-gray-500 dark:text-dark-400"
                  >
                    {{ subscription.group.description }}
                  </p>
                  <div
                    class="mt-1 flex flex-wrap gap-x-3 gap-y-1 text-[11px] text-gray-400 dark:text-gray-500"
                  >
                    <span>
                      {{ t('payment.planCard.rate') }}: ×{{ subscription.group?.rate_multiplier ?? 1 }}
                    </span>
                    <span
                      v-if="subscriptionHasPeakRate(subscription)"
                      class="text-amber-700 dark:text-amber-300"
                    >
                      {{ t('payment.planCard.peakRate') }}: {{ subscriptionPeakRateLabel(subscription) }}
                    </span>
                  </div>
                </div>
              </div>
              <div class="flex shrink-0 items-center gap-2">
                <span
                  :class="[
                    'rounded-full px-2 py-0.5 text-xs font-medium',
                    subscriptionStatusClass(subscription.status)
                  ]"
                >
                  {{ userSubscriptionStatusLabel(t, subscription.status) }}
                </span>
                <button
                  v-if="canRenew(subscription)"
                  type="button"
                  data-test="renew-subscription-btn"
                  :class="[
                    'rounded-lg px-3 py-1.5 text-xs font-semibold text-white transition-colors',
                    platformButtonClass(subscription.group?.platform || '')
                  ]"
                  @click="goToPurchase(subscription.group_id)"
                >
                  {{ t('payment.renewNow') }}
                </button>
              </div>
            </div>

            <!-- Usage Progress -->
            <div class="space-y-4 p-4">
              <!-- Expiration Info -->
              <div class="flex flex-wrap items-center justify-between gap-2 text-sm">
                <span class="text-gray-500 dark:text-dark-400">
                  {{ t('userSubscriptions.expires') }}
                </span>
                <span
                  v-if="subscription.expires_at"
                  class="tabular-nums"
                  :class="getExpirationClass(subscription.expires_at)"
                >
                  {{ formatExpirationDate(subscription.expires_at) }}
                </span>
                <span v-else class="text-gray-700 dark:text-gray-300">
                  {{ t('userSubscriptions.noExpiration') }}
                </span>
              </div>

              <!-- Shared Quota Progress Bars -->
              <SubscriptionQuotaBars
                :subscription="subscription"
                :reset-at="progressResetMap.get(subscription.id) ?? null"
                :now="now"
                variant="card"
              />
            </div>
          </div>
        </div>
      </template>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { useAppStore } from '@/core/stores/appStore'
import subscriptionsAPI from '@/features/subscriptions/data/datasources/subscriptionsDatasource'
import type { UserSubscription } from '@/types'
import AppLayout from '@/common/widgets/layout/AppLayout.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import SubscriptionQuotaBars, {
  type QuotaResetTimestamps
} from '@/common/widgets/data/SubscriptionQuotaBars.vue'
import { formatDateTimeToMinute } from '@/core/utils/format'
import { hasPeakRate, formatPeakRateWindow, serverTimezoneLabel } from '@/core/utils/peak-rate'
import {
  platformAccentDotClass,
  platformBadgeClass,
  platformBorderClass,
  platformButtonClass,
  platformLabel
} from '@/core/utils/platformColors'
import {
  getDaysRemaining,
  getExpirationDateRelation,
  getMaxQuotaPercentage,
  isSubscriptionExpiringSoon
} from '@/core/utils/subscriptionQuota'
import {
  normalizeSubscriptionStatus,
  userSubscriptionStatusLabel
} from '@/features/subscriptions/subscriptionStatus'

const { t } = useI18n()
const router = useRouter()
const appStore = useAppStore()

const subscriptions = ref<UserSubscription[]>([])
const progressResetMap = ref<Map<number, QuotaResetTimestamps>>(new Map())
const loading = ref(true)
const loadError = ref(false)
const activeOnly = ref(false)
const now = ref(new Date())

let clockTimer: ReturnType<typeof setInterval> | null = null

const STATUS_SORT_ORDER: Record<string, number> = {
  active: 0,
  suspended: 1,
  expired: 2,
  revoked: 3
}

const activeCount = computed(
  () => subscriptions.value.filter((s) => normalizeSubscriptionStatus(s.status) === 'active').length
)

const expiringSoonCount = computed(
  () =>
    subscriptions.value.filter(
      (s) =>
        normalizeSubscriptionStatus(s.status) === 'active' &&
        isSubscriptionExpiringSoon(s.expires_at, 7, now.value)
    ).length
)

const displayedSubscriptions = computed(() => {
  const list = activeOnly.value
    ? subscriptions.value.filter((s) => normalizeSubscriptionStatus(s.status) === 'active')
    : [...subscriptions.value]

  return list.sort((a, b) => {
    const statusA = normalizeSubscriptionStatus(a.status) ?? ''
    const statusB = normalizeSubscriptionStatus(b.status) ?? ''
    const rankA = STATUS_SORT_ORDER[statusA] ?? 99
    const rankB = STATUS_SORT_ORDER[statusB] ?? 99
    if (rankA !== rankB) return rankA - rankB

    if (statusA === 'active') {
      const expA = a.expires_at ? new Date(a.expires_at).getTime() : Number.POSITIVE_INFINITY
      const expB = b.expires_at ? new Date(b.expires_at).getTime() : Number.POSITIVE_INFINITY
      if (expA !== expB) return expA - expB

      const pctDiff = getMaxQuotaPercentage(b) - getMaxQuotaPercentage(a)
      if (Math.abs(pctDiff) > 0.01) return pctDiff
    } else {
      const expA = a.expires_at ? new Date(a.expires_at).getTime() : 0
      const expB = b.expires_at ? new Date(b.expires_at).getTime() : 0
      if (expA !== expB) return expB - expA
    }

    return b.id - a.id
  })
})

const paymentEnabled = computed(
  () => !(appStore.publicSettingsLoaded && appStore.cachedPublicSettings?.payment_enabled === false)
)

function canRenew(subscription: UserSubscription): boolean {
  if (!paymentEnabled.value) return false
  const status = normalizeSubscriptionStatus(subscription.status)
  return status === 'active' || status === 'expired'
}

function goToPurchase(groupId?: number) {
  const query: Record<string, string> = { tab: 'subscription' }
  if (groupId) {
    query.group = String(groupId)
  }
  router.push({ path: '/purchase', query })
}

function subscriptionStatusClass(status: unknown): string {
  switch (normalizeSubscriptionStatus(status)) {
    case 'active':
      return 'bg-emerald-100 text-emerald-700 dark:bg-emerald-900/40 dark:text-emerald-300'
    case 'suspended':
      return 'bg-amber-100 text-amber-700 dark:bg-amber-900/40 dark:text-amber-300'
    case 'expired':
      return 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-400'
    case 'revoked':
      return 'bg-red-100 text-red-700 dark:bg-red-900/40 dark:text-red-300'
    default:
      return 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-400'
  }
}

function subscriptionHasPeakRate(subscription: UserSubscription): boolean {
  return hasPeakRate(subscription.group)
}

function subscriptionPeakRateLabel(subscription: UserSubscription): string {
  return formatPeakRateWindow(
    subscription.group,
    serverTimezoneLabel(appStore.cachedPublicSettings?.server_utc_offset)
  )
}

async function loadSubscriptions() {
  loading.value = true
  loadError.value = false
  try {
    const [subsResult, progressResult] = await Promise.allSettled([
      subscriptionsAPI.getMySubscriptions(),
      subscriptionsAPI.getSubscriptionsProgressInfo()
    ])

    if (subsResult.status === 'rejected') {
      throw subsResult.reason
    }

    subscriptions.value = subsResult.value || []
    now.value = new Date()

    const nextResetMap = new Map<number, QuotaResetTimestamps>()
    if (progressResult.status === 'fulfilled' && Array.isArray(progressResult.value)) {
      for (const item of progressResult.value) {
        const subId = item?.subscription?.id ?? item?.progress?.id
        if (!subId || !item.progress) continue
        nextResetMap.set(subId, {
          daily: item.progress.daily?.resets_at ?? null,
          weekly: item.progress.weekly?.resets_at ?? null,
          monthly: item.progress.monthly?.resets_at ?? null
        })
      }
    }
    progressResetMap.value = nextResetMap
  } catch (error) {
    console.error('Failed to load subscriptions:', error)
    loadError.value = true
    appStore.showError(t('userSubscriptions.failedToLoad'))
  } finally {
    loading.value = false
  }
}

function formatExpirationDate(expiresAt: string): string {
  const expires = new Date(expiresAt)
  const relation = getExpirationDateRelation(expires, now.value)

  if (relation === null) return ''
  if (relation === 'expired') {
    return t('userSubscriptions.status.expired')
  }

  const dateStr = formatDateTimeToMinute(expires)
  if (relation === 'today') {
    return `${dateStr} (${t('common.today')})`
  }
  if (relation === 'tomorrow') {
    return `${dateStr} (${t('common.tomorrow')})`
  }

  const days = getDaysRemaining(expiresAt, now.value) ?? 1
  return `${t('userSubscriptions.daysRemaining', { days })} (${dateStr})`
}

function getExpirationClass(expiresAt: string): string {
  const relation = getExpirationDateRelation(expiresAt, now.value)
  if (relation === 'expired') {
    return 'text-red-600 dark:text-red-400 font-medium'
  }
  const days = getDaysRemaining(expiresAt, now.value)
  if (days !== null && days <= 3) return 'text-red-600 dark:text-red-400'
  if (days !== null && days <= 7) return 'text-orange-600 dark:text-orange-400'
  return 'text-gray-700 dark:text-gray-300'
}

onMounted(() => {
  loadSubscriptions()
  clockTimer = setInterval(() => {
    now.value = new Date()
  }, 60_000)
})

onUnmounted(() => {
  if (clockTimer) {
    clearInterval(clockTimer)
    clockTimer = null
  }
})
</script>
