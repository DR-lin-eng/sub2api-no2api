<template>
  <div class="space-y-4">
    <!-- Error Details -->
    <section
      v-if="account.error_message"
      class="rounded-xl border border-rose-200 bg-rose-50/70 p-3.5 dark:border-rose-900/60 dark:bg-rose-950/30"
    >
      <div class="mb-1.5 flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wide text-rose-700 dark:text-rose-300">
        <Icon name="exclamationTriangle" size="xs" />
        <span>{{ t('admin.accounts.inspector.errorDetails') }}</span>
      </div>
      <p class="break-words font-mono text-xs leading-5 text-rose-800 dark:text-rose-200">
        {{ account.error_message }}
      </p>
    </section>

    <!-- Usage & Capacity -->
    <section class="inspector-card">
      <h4 class="inspector-section-title">{{ t('admin.accounts.inspector.usageAndCapacity') }}</h4>
      <div class="space-y-3">
        <div>
          <div class="mb-1 text-xs font-medium text-gray-500 dark:text-dark-400">
            {{ t('admin.accounts.columns.usageWindows') }}
          </div>
          <AccountUsageCell
            :account="account"
            :today-stats="upstream.todayStatsByAccountId.value[String(account.id)] ?? null"
            :today-stats-loading="upstream.todayStatsLoading.value"
            :manual-refresh-token="upstream.usageManualRefreshToken.value"
            :bulk-openai-quota-result="upstream.bulkOpenAIQuotaResults.get(account.id)"
            :live-quota-result="upstream.liveOpenAIQuotaResults.get(account.id)"
            :live-transport="upstream.liveOpenAIQuotaTransports.get(account.id)"
            live-managed
            :upstream-quota-result="upstream.upstreamQuotaResults.get(account.id)"
            :now="upstream.upstreamBillingNow.value"
            @account-updated="rowActions.handleAccountUpdated"
          />
        </div>
        <div class="grid grid-cols-1 gap-3 border-t border-gray-100 pt-3 sm:grid-cols-2 dark:border-dark-700">
          <div>
            <div class="mb-1 text-xs font-medium text-gray-500 dark:text-dark-400">
              {{ t('admin.accounts.columns.capacity') }}
            </div>
            <AccountCapacityCell :account="account" />
          </div>
          <div>
            <div class="mb-1 text-xs font-medium text-gray-500 dark:text-dark-400">
              {{ t('admin.accounts.columns.todayStats') }}
            </div>
            <AccountTodayStatsCell
              :stats="upstream.todayStatsByAccountId.value[String(account.id)] ?? null"
              :loading="upstream.todayStatsLoading.value"
              :error="upstream.todayStatsError.value"
            />
          </div>
        </div>
        <div v-if="account.hourly_usage" class="border-t border-gray-100 pt-3 dark:border-dark-700">
          <div class="mb-1 text-xs font-medium text-gray-500 dark:text-dark-400">
            {{ t('admin.accounts.columns.hourlyUsage') }}
          </div>
          <AccountHourlyUsageCell :stats="account.hourly_usage" />
        </div>
      </div>
    </section>

    <!-- Scheduling & Health -->
    <section class="inspector-card">
      <h4 class="inspector-section-title">{{ t('admin.accounts.inspector.schedulingAndHealth') }}</h4>
      <div class="space-y-3 text-sm">
        <div class="flex items-start justify-between gap-3">
          <span class="text-xs text-gray-500 dark:text-dark-400">{{ t('admin.accounts.columns.priority') }}</span>
          <AccountPriorityCell :account="account" @updated="rowActions.handleAccountUpdated" />
        </div>

        <div class="flex items-start justify-between gap-3 border-t border-gray-100 pt-2.5 dark:border-dark-700">
          <span class="text-xs text-gray-500 dark:text-dark-400">{{ t('admin.accounts.columns.groups') }}</span>
          <AccountGroupsCell :groups="account.groups" :max-display="12" />
        </div>

        <div
          v-if="account.stream_degraded"
          class="rounded-lg border border-amber-200 bg-amber-50/70 p-2.5 text-xs dark:border-amber-800/60 dark:bg-amber-950/30"
        >
          <div class="font-semibold text-amber-800 dark:text-amber-200">
            {{ t('admin.accounts.inspector.streamDegradation') }} · {{ t('admin.accounts.streamDegraded', { level: account.stream_degradation_level ?? 1 }) }}
          </div>
          <div class="mt-1 text-amber-700 dark:text-amber-300">
            {{ t('admin.accounts.streamNextProbe', { nextProbe: account.stream_next_probe_at ? formatDateTime(account.stream_next_probe_at) : '-' }) }}
          </div>
        </div>

        <div class="border-t border-gray-100 pt-2.5 dark:border-dark-700">
          <div class="mb-1.5 text-xs font-medium text-gray-500 dark:text-dark-400">
            {{ t('admin.accounts.inspector.schedulerScores') }}
          </div>
          <div v-if="schedulerScoreRows.length" class="space-y-1 rounded-lg bg-gray-50 p-2 font-mono text-xs dark:bg-dark-900/70">
            <div
              v-for="score in schedulerScoreRows"
              :key="String(score.group_id)"
              class="flex items-center justify-between gap-2 text-gray-700 dark:text-gray-300"
            >
              <span class="truncate text-gray-500 dark:text-dark-400">{{ presentation.formatSchedulerScoreGroup(score) }}</span>
              <span class="whitespace-nowrap">
                {{ presentation.formatSchedulerScore(score.base_score) }}
                <span class="mx-1 text-gray-300 dark:text-gray-600">/</span>
                <span class="text-primary-700 dark:text-primary-300">{{ presentation.formatStickySchedulerScore(score) }}</span>
              </span>
            </div>
          </div>
          <p v-else class="text-xs text-gray-400 dark:text-dark-500">
            {{ t('admin.accounts.inspector.noSchedulerScores') }}
          </p>
        </div>
      </div>
    </section>

    <!-- Proxy & Egress -->
    <section class="inspector-card">
      <h4 class="inspector-section-title">{{ t('admin.accounts.inspector.proxyAndEgress') }}</h4>
      <div class="space-y-2.5 text-sm">
        <div class="flex items-start justify-between gap-3">
          <span class="text-xs text-gray-500 dark:text-dark-400">{{ t('admin.accounts.columns.proxy') }}</span>
          <div class="text-right">
            <div v-if="account.proxy" class="flex flex-wrap items-center justify-end gap-1.5">
              <span class="font-medium text-gray-800 dark:text-gray-200">{{ account.proxy.name }}</span>
              <span v-if="account.proxy.country_code" class="text-xs text-gray-500 dark:text-gray-400">
                ({{ account.proxy.country_code }})
              </span>
            </div>
            <span v-else class="text-gray-400 dark:text-dark-500">-</span>
            <div v-if="account.proxy && account.proxy.expires_at" class="mt-1 flex items-center justify-end gap-1.5 text-xs">
              <span class="text-gray-500 dark:text-gray-400">{{ formatDateTime(account.proxy.expires_at) }}</span>
              <span :class="presentation.proxyExpiryBadge(account.proxy)">{{ presentation.proxyExpiryText(account.proxy) }}</span>
            </div>
            <div v-if="account.proxy_fallback_origin_id" class="mt-1.5 flex items-center justify-end gap-1.5">
              <span
                class="inline-flex items-center rounded bg-yellow-100 px-1.5 py-0.5 text-xs font-medium text-yellow-800 dark:bg-yellow-900 dark:text-yellow-200"
                :title="t('admin.accounts.fallbackActiveTip', { origin: account.proxy_fallback_origin_name })"
              >
                {{ t('admin.accounts.fallbackActive') }}
              </span>
              <button
                type="button"
                class="rounded border border-gray-300 px-2 py-0.5 text-xs text-gray-600 hover:bg-gray-100 dark:border-dark-600 dark:text-gray-300 dark:hover:bg-dark-700"
                @click="rowActions.onRevertFallback(account)"
              >
                {{ t('admin.accounts.revertProxy') }}
              </button>
            </div>
          </div>
        </div>
        <div
          v-if="account.egress_mode || account.egress_binding"
          class="flex items-center justify-between gap-3 border-t border-gray-100 pt-2.5 text-xs dark:border-dark-700"
        >
          <span class="text-gray-500 dark:text-dark-400">{{ t('admin.accounts.inspector.egressMode') }}</span>
          <span class="font-mono text-gray-700 dark:text-gray-300">
            {{ account.egress_binding?.source_ipv6 || account.egress_mode || '-' }}
          </span>
        </div>
      </div>
    </section>

    <!-- Billing & Metadata -->
    <section class="inspector-card">
      <h4 class="inspector-section-title">{{ t('admin.accounts.inspector.billingAndMeta') }}</h4>
      <div class="space-y-2.5 text-xs">
        <div class="flex items-center justify-between gap-3">
          <span class="text-gray-500 dark:text-dark-400">{{ t('admin.accounts.columns.billingRateMultiplier') }}</span>
          <span class="inline-flex items-center gap-1 font-mono text-sm text-gray-800 dark:text-gray-200">
            {{ formatMultiplier(account.rate_multiplier ?? 1) }}x
            <Icon
              v-if="account.extra?.upstream_billing_rate_sync_enabled === true"
              name="sync"
              size="xs"
              class="text-emerald-600 dark:text-emerald-400"
              :title="t('admin.accounts.upstreamBilling.syncedRateTooltip')"
            />
          </span>
        </div>

        <div class="border-t border-gray-100 pt-2.5 dark:border-dark-700">
          <div class="mb-1.5 text-gray-500 dark:text-dark-400">{{ t('admin.accounts.columns.upstreamBillingRate') }}</div>
          <UpstreamBillingRateCell
            :account="account"
            :global-probe-enabled="upstream.upstreamBillingProbeGloballyEnabled.value"
            :now="upstream.upstreamBillingNow.value"
            :probing="upstream.probingUpstreamBilling.has(account.id)"
            :quota-result="upstream.upstreamQuotaResults.get(account.id)"
            :quota-error="upstream.upstreamQuotaErrors.get(account.id)"
            :quota-loading="upstream.queryingUpstreamQuota.has(account.id)"
            :rate-feedback="upstream.upstreamBillingFeedback.get(account.id)"
            :quota-feedback="upstream.upstreamQuotaFeedback.get(account.id)"
            @probe="upstream.handleProbeUpstreamBilling(account)"
            @query-quota="upstream.handleQueryUpstreamQuota(account)"
          />
        </div>

        <div class="grid grid-cols-2 gap-2 border-t border-gray-100 pt-2.5 dark:border-dark-700">
          <div>
            <div class="text-gray-500 dark:text-dark-400">{{ t('admin.accounts.columns.lastUsed') }}</div>
            <div class="mt-0.5 text-gray-800 dark:text-gray-200">{{ formatRelativeTime(account.last_used_at) }}</div>
          </div>
          <div>
            <div class="text-gray-500 dark:text-dark-400">{{ t('admin.accounts.columns.createdAt') }}</div>
            <div class="mt-0.5 text-gray-800 dark:text-gray-200">{{ formatDateTime(account.created_at) }}</div>
          </div>
          <div class="col-span-2">
            <div class="text-gray-500 dark:text-dark-400">{{ t('admin.accounts.columns.expiresAt') }}</div>
            <div class="mt-0.5 flex flex-wrap items-center gap-1.5 text-gray-800 dark:text-gray-200">
              <span>{{ presentation.formatExpiresAt(account.expires_at) }}</span>
              <span
                v-if="presentation.isExpired(account.expires_at)"
                class="rounded bg-amber-100 px-1.5 py-0.5 text-[11px] font-medium text-amber-700 dark:bg-amber-900/30 dark:text-amber-300"
              >
                {{ t('admin.accounts.expired') }}
              </span>
              <span
                v-if="account.auto_pause_on_expired && account.expires_at"
                class="rounded bg-emerald-100 px-1.5 py-0.5 text-[11px] font-medium text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300"
              >
                {{ t('admin.accounts.autoPauseOnExpired') }}
              </span>
            </div>
          </div>
        </div>

        <div class="border-t border-gray-100 pt-2.5 dark:border-dark-700">
          <div class="mb-1 text-gray-500 dark:text-dark-400">{{ t('admin.accounts.columns.notes') }}</div>
          <p v-if="account.notes" class="whitespace-pre-wrap break-words text-sm text-gray-700 dark:text-gray-300">
            {{ account.notes }}
          </p>
          <span v-else class="text-gray-400 dark:text-dark-500">{{ t('admin.accounts.inspector.noNotes') }}</span>
        </div>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import AccountUsageCell from './AccountUsageCell.vue'
import AccountCapacityCell from './AccountCapacityCell.vue'
import AccountTodayStatsCell from './AccountTodayStatsCell.vue'
import AccountHourlyUsageCell from './AccountHourlyUsageCell.vue'
import AccountPriorityCell from './AccountPriorityCell.vue'
import AccountGroupsCell from './AccountGroupsCell.vue'
import UpstreamBillingRateCell from './UpstreamBillingRateCell.vue'
import { formatDateTime, formatRelativeTime } from '@/core/utils/format'
import { formatMultiplier } from '@/core/utils/formatters'
import type { Account } from '@/types'
import type { AccountTableViewContext } from '@/features/admin-accounts/presentation/accountTableViewContext'

const props = defineProps<{
  account: Account
  presentation: AccountTableViewContext['presentation']
  upstream: AccountTableViewContext['upstream']
  rowActions: AccountTableViewContext['rowActions']
}>()

const { t } = useI18n()

const schedulerScoreRows = computed(() => props.presentation.getSchedulerScoreRows(props.account))
</script>

<style scoped>
.inspector-card {
  @apply rounded-xl border border-gray-200/90 bg-white p-3.5 dark:border-dark-700 dark:bg-dark-800/70;
}

.inspector-section-title {
  @apply mb-2.5 text-xs font-semibold uppercase tracking-wide text-gray-400 dark:text-dark-400;
}
</style>
