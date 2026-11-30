<template>
  <AppLayout>
    <div class="space-y-6">
      <!-- Top Toolbar: Quick Links + Day Switcher + Refresh -->
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex flex-wrap items-center gap-2">
          <RouterLink to="/admin/affiliates/invites" class="btn btn-secondary btn-sm">
            <Icon name="userPlus" size="xs" class="mr-1" />
            {{ t('nav.affiliateInviteRecords') }}
          </RouterLink>
          <RouterLink to="/admin/affiliates/rebates" class="btn btn-secondary btn-sm">
            <Icon name="dollar" size="xs" class="mr-1" />
            {{ t('nav.affiliateRebateRecords') }}
          </RouterLink>
          <RouterLink to="/admin/affiliates/transfers" class="btn btn-secondary btn-sm">
            <Icon name="creditCard" size="xs" class="mr-1" />
            {{ t('nav.affiliateTransferRecords') }}
          </RouterLink>
          <RouterLink to="/admin/affiliates/settings" class="btn btn-primary btn-sm">
            <Icon name="cog" size="xs" class="mr-1" />
            {{ t('nav.affiliateSettings') }}
          </RouterLink>
        </div>

        <div class="flex items-center gap-2">
          <div class="flex rounded-lg border border-gray-200 dark:border-dark-600">
            <button
              v-for="d in DAYS_OPTIONS"
              :key="d"
              type="button"
              :data-testid="`affiliate-days-${d}`"
              class="px-3 py-1.5 text-xs font-medium transition-colors first:rounded-l-lg last:rounded-r-lg"
              :class="days === d
                ? 'bg-primary-600 text-white'
                : 'text-gray-600 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700'"
              @click="days = d"
            >
              {{ t('admin.affiliates.dashboard.daysOption', { days: d }) }}
            </button>
          </div>
          <button
            type="button"
            class="btn btn-secondary"
            :disabled="loading"
            :title="t('common.refresh')"
            @click="loadDashboard"
          >
            <Icon name="refresh" size="md" :class="loading ? 'animate-spin' : ''" />
          </button>
        </div>
      </div>

      <!-- Loading -->
      <div v-if="loading && !dashboard" class="flex items-center justify-center py-16">
        <LoadingSpinner />
      </div>

      <template v-else-if="dashboard">
        <!-- Row 1: 4 Executive KPI Cards -->
        <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
          <!-- KPI 1: Invites & Conversion -->
          <div class="card p-4" data-testid="affiliate-kpi-invites">
            <div class="flex items-start justify-between gap-2">
              <div class="min-w-0">
                <p class="text-xs font-medium text-gray-500 dark:text-gray-400">
                  {{ t('admin.affiliates.dashboard.kpi.invitesTitle') }}
                </p>
                <p class="mt-1 text-2xl font-bold text-gray-900 dark:text-white">
                  {{ dashboard.summary.total_invites }}
                </p>
                <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
                  {{ t('admin.affiliates.dashboard.kpi.periodInvites', { period: dashboard.summary.period_invites, today: dashboard.summary.today_invites }) }}
                </p>
              </div>
              <div class="rounded-lg bg-indigo-100 p-2 dark:bg-indigo-900/30">
                <Icon name="userPlus" size="md" class="text-indigo-600 dark:text-indigo-400" :stroke-width="2" />
              </div>
            </div>
            <div class="mt-3 space-y-1 border-t border-gray-100 pt-2.5 text-xs text-gray-500 dark:border-dark-700 dark:text-gray-400">
              <div class="flex items-center justify-between gap-2">
                <span>{{ t('admin.affiliates.dashboard.kpi.conversionRate') }}</span>
                <span class="font-medium text-indigo-600 dark:text-indigo-400">
                  {{ dashboard.summary.rebate_conversion_rate.toFixed(1) }}%
                </span>
              </div>
              <div class="flex items-center justify-between gap-2">
                <span>{{ t('admin.affiliates.dashboard.kpi.activeInviters') }}</span>
                <span class="font-medium text-gray-700 dark:text-gray-200">
                  {{ dashboard.summary.total_active_inviters }}
                </span>
              </div>
            </div>
          </div>

          <!-- KPI 2: Rebate Awarded -->
          <div class="card p-4" data-testid="affiliate-kpi-rebates">
            <div class="flex items-start justify-between gap-2">
              <div class="min-w-0">
                <p class="text-xs font-medium text-gray-500 dark:text-gray-400">
                  {{ t('admin.affiliates.dashboard.kpi.rebatesTitle') }}
                </p>
                <p class="mt-1 text-2xl font-bold text-emerald-600 dark:text-emerald-400">
                  ${{ formatUsd(dashboard.summary.period_rebate_amount) }}
                </p>
                <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
                  {{ t('admin.affiliates.dashboard.kpi.rebateOrdersAndToday', { count: dashboard.summary.period_rebate_count, today: formatUsd(dashboard.summary.today_rebate_amount) }) }}
                </p>
              </div>
              <div class="rounded-lg bg-emerald-100 p-2 dark:bg-emerald-900/30">
                <Icon name="dollar" size="md" class="text-emerald-600 dark:text-emerald-400" :stroke-width="2" />
              </div>
            </div>
            <div class="mt-3 space-y-1 border-t border-gray-100 pt-2.5 text-xs text-gray-500 dark:border-dark-700 dark:text-gray-400">
              <div class="flex items-center justify-between gap-2">
                <span>{{ t('admin.affiliates.dashboard.kpi.allTimeRebate') }}</span>
                <span class="font-medium text-gray-700 dark:text-gray-200">
                  ${{ formatUsd(dashboard.summary.total_history_quota) }}
                </span>
              </div>
              <div class="flex items-center justify-between gap-2">
                <span>{{ t('admin.affiliates.dashboard.kpi.drivenOrderAmount') }}</span>
                <span class="font-medium text-gray-700 dark:text-gray-200">
                  ${{ formatUsd(dashboard.summary.period_order_amount) }}
                </span>
              </div>
            </div>
          </div>

          <!-- KPI 3: Transferred to Balance -->
          <div class="card p-4" data-testid="affiliate-kpi-transfers">
            <div class="flex items-start justify-between gap-2">
              <div class="min-w-0">
                <p class="text-xs font-medium text-gray-500 dark:text-gray-400">
                  {{ t('admin.affiliates.dashboard.kpi.transfersTitle') }}
                </p>
                <p class="mt-1 text-2xl font-bold text-blue-600 dark:text-blue-400">
                  ${{ formatUsd(dashboard.summary.period_transfer_amount) }}
                </p>
                <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
                  {{ t('admin.affiliates.dashboard.kpi.periodTransferCount', { count: dashboard.summary.period_transfer_count }) }}
                </p>
              </div>
              <div class="rounded-lg bg-blue-100 p-2 dark:bg-blue-900/30">
                <Icon name="creditCard" size="md" class="text-blue-600 dark:text-blue-400" :stroke-width="2" />
              </div>
            </div>
            <div class="mt-3 space-y-1 border-t border-gray-100 pt-2.5 text-xs text-gray-500 dark:border-dark-700 dark:text-gray-400">
              <div class="flex items-center justify-between gap-2">
                <span>{{ t('admin.affiliates.dashboard.kpi.allTimeTransferred') }}</span>
                <span class="font-medium text-gray-700 dark:text-gray-200">
                  ${{ formatUsd(dashboard.summary.total_transferred_amount) }}
                </span>
              </div>
              <div class="flex items-center justify-between gap-2">
                <span>{{ t('admin.affiliates.dashboard.kpi.transferRate') }}</span>
                <span class="font-medium text-blue-600 dark:text-blue-400">
                  {{ dashboard.summary.transfer_rate.toFixed(1) }}%
                </span>
              </div>
            </div>
          </div>

          <!-- KPI 4: Pending Quota Pool & Debt -->
          <div class="card p-4" data-testid="affiliate-kpi-pool">
            <div class="flex items-start justify-between gap-2">
              <div class="min-w-0">
                <p class="text-xs font-medium text-gray-500 dark:text-gray-400">
                  {{ t('admin.affiliates.dashboard.kpi.poolTitle') }}
                </p>
                <p class="mt-1 text-2xl font-bold text-gray-900 dark:text-white">
                  ${{ formatUsd(dashboard.summary.total_available_quota) }}
                </p>
                <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
                  {{ t('admin.affiliates.dashboard.kpi.frozenQuota', { amount: formatUsd(dashboard.summary.total_frozen_quota) }) }}
                </p>
              </div>
              <div class="rounded-lg bg-amber-100 p-2 dark:bg-amber-900/30">
                <Icon name="wallet" size="md" class="text-amber-600 dark:text-amber-400" :stroke-width="2" />
              </div>
            </div>
            <div class="mt-3 space-y-1 border-t border-gray-100 pt-2.5 text-xs text-gray-500 dark:border-dark-700 dark:text-gray-400">
              <div class="flex items-center justify-between gap-2">
                <span>{{ t('admin.affiliates.dashboard.kpi.refundedAndDebt') }}</span>
                <span
                  class="font-medium"
                  :class="(dashboard.summary.total_debt > 0 || dashboard.summary.period_refunded_amount > 0)
                    ? 'text-rose-600 dark:text-rose-400'
                    : 'text-gray-700 dark:text-gray-200'"
                >
                  ${{ formatUsd(dashboard.summary.total_refunded_amount) }}
                  <template v-if="dashboard.summary.total_debt > 0">
                    / {{ t('admin.affiliates.dashboard.kpi.debtTag', { amount: formatUsd(dashboard.summary.total_debt) }) }}
                  </template>
                </span>
              </div>
              <div class="flex items-center justify-between gap-2">
                <span>{{ t('admin.affiliates.dashboard.kpi.customUsers') }}</span>
                <span class="font-medium text-gray-700 dark:text-gray-200">
                  {{ dashboard.summary.custom_users_count }}
                </span>
              </div>
            </div>
          </div>
        </div>

        <!-- Row 2: Dual Trend Charts -->
        <div class="grid grid-cols-1 gap-6 lg:grid-cols-2">
          <AffiliateRebateTrendChart :data="dashboard.daily_series || []" :loading="loading" />
          <AffiliateInviteTrendChart :data="dashboard.daily_series || []" :loading="loading" />
        </div>

        <!-- Row 3: Quota Distribution & Funnel + Top Inviters Leaderboard -->
        <div class="grid grid-cols-1 gap-6 lg:grid-cols-2">
          <AffiliateDistributionCard
            :summary="dashboard.summary"
            :global-rate="dashboard.global_rebate_rate"
          />
          <AffiliateTopInvitersCard
            :by-rebate="dashboard.top_inviters_by_rebate || []"
            :by-invites="dashboard.top_inviters_by_invites || []"
            @select-user="openUserOverview"
          />
        </div>
      </template>

      <!-- User Overview Modal -->
      <BaseDialog
        :show="overviewDialog"
        :title="t('admin.affiliates.overview.title')"
        width="normal"
        @close="overviewDialog = false"
      >
        <div v-if="overviewLoading" class="flex justify-center py-8">
          <LoadingSpinner size="md" />
        </div>
        <div v-else-if="selectedOverview" class="space-y-4">
          <div class="rounded-lg border border-gray-100 bg-gray-50 p-4 dark:border-dark-700 dark:bg-dark-800">
            <div class="font-mono text-sm text-gray-900 dark:text-white">#{{ selectedOverview.user_id }}</div>
            <div class="mt-1 text-sm font-medium text-gray-900 dark:text-white">{{ selectedOverview.email || '-' }}</div>
            <div class="mt-0.5 text-sm text-gray-500 dark:text-dark-400">{{ selectedOverview.username || '-' }}</div>
          </div>
          <div class="grid gap-3 sm:grid-cols-2">
            <div class="rounded-lg border border-gray-100 p-3 dark:border-dark-700">
              <div class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.affiliates.overview.affCode') }}</div>
              <div class="mt-1 font-mono text-sm font-semibold text-gray-900 dark:text-white">{{ selectedOverview.aff_code || '-' }}</div>
            </div>
            <div class="rounded-lg border border-gray-100 p-3 dark:border-dark-700">
              <div class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.affiliates.overview.rebateRate') }}</div>
              <div class="mt-1 text-sm font-semibold text-gray-900 dark:text-white">{{ selectedOverview.rebate_rate_percent }}%</div>
            </div>
            <div class="rounded-lg border border-gray-100 p-3 dark:border-dark-700">
              <div class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.affiliates.overview.invitedCount') }}</div>
              <div class="mt-1 text-sm font-semibold text-gray-900 dark:text-white">{{ selectedOverview.invited_count }}</div>
            </div>
            <div class="rounded-lg border border-gray-100 p-3 dark:border-dark-700">
              <div class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.affiliates.overview.rebatedInviteeCount') }}</div>
              <div class="mt-1 text-sm font-semibold text-gray-900 dark:text-white">{{ selectedOverview.rebated_invitee_count }}</div>
            </div>
            <div class="rounded-lg border border-gray-100 p-3 dark:border-dark-700">
              <div class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.affiliates.overview.availableQuota') }}</div>
              <div class="mt-1 text-sm font-semibold text-emerald-600 dark:text-emerald-400">${{ formatUsd(selectedOverview.available_quota) }}</div>
            </div>
            <div class="rounded-lg border border-gray-100 p-3 dark:border-dark-700">
              <div class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.affiliates.overview.historyQuota') }}</div>
              <div class="mt-1 text-sm font-semibold text-gray-900 dark:text-white">${{ formatUsd(selectedOverview.history_quota) }}</div>
            </div>
          </div>
        </div>
      </BaseDialog>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/common/widgets/layout/AppLayout.vue'
import LoadingSpinner from '@/common/widgets/feedback/LoadingSpinner.vue'
import BaseDialog from '@/common/widgets/feedback/BaseDialog.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import AffiliateRebateTrendChart from '@/features/affiliate/presentation/widgets/AffiliateRebateTrendChart.vue'
import AffiliateInviteTrendChart from '@/features/affiliate/presentation/widgets/AffiliateInviteTrendChart.vue'
import AffiliateDistributionCard from '@/features/affiliate/presentation/widgets/AffiliateDistributionCard.vue'
import AffiliateTopInvitersCard from '@/features/affiliate/presentation/widgets/AffiliateTopInvitersCard.vue'
import {
  affiliatesAPI,
  type AffiliateDashboard,
  type AffiliateUserOverview,
} from '@/features/affiliate/data/datasources/adminAffiliatesDatasource'
import { useAppStore } from '@/core/stores/appStore'
import { extractApiErrorMessage } from '@/core/utils/apiError'

const { t } = useI18n()
const appStore = useAppStore()

const DAYS_OPTIONS = [7, 30, 90] as const
const days = ref<number>(30)
const loading = ref(false)
const dashboard = ref<AffiliateDashboard | null>(null)
let requestSeq = 0

const overviewDialog = ref(false)
const overviewLoading = ref(false)
const selectedOverview = ref<AffiliateUserOverview | null>(null)

function formatUsd(v: number): string {
  return Number(v || 0).toFixed(2)
}

function userTimezone(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone
  } catch {
    return 'UTC'
  }
}

async function loadDashboard() {
  const seq = ++requestSeq
  loading.value = true
  try {
    const res = await affiliatesAPI.getDashboard({
      days: days.value,
      timezone: userTimezone(),
      top_limit: 10,
    })
    if (seq !== requestSeq) return
    dashboard.value = res
  } catch (err) {
    if (seq !== requestSeq) return
    appStore.showError(extractApiErrorMessage(err, t('admin.affiliates.errors.loadFailed')))
  } finally {
    if (seq === requestSeq) loading.value = false
  }
}

async function openUserOverview(userId: number) {
  overviewDialog.value = true
  overviewLoading.value = true
  selectedOverview.value = null
  try {
    selectedOverview.value = await affiliatesAPI.getUserOverview(userId)
  } catch (err) {
    overviewDialog.value = false
    appStore.showError(extractApiErrorMessage(err, t('admin.affiliates.errors.loadFailed')))
  } finally {
    overviewLoading.value = false
  }
}

watch(days, () => {
  void loadDashboard()
})

onMounted(() => {
  void loadDashboard()
})

onUnmounted(() => {
  requestSeq += 1
})
</script>
