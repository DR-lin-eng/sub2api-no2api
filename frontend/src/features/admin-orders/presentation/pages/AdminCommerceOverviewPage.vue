<template>
  <AppLayout>
    <div class="space-y-6">
      <!-- Top Toolbar: Alerts + Day Range Switcher + Quick Links -->
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex flex-wrap items-center gap-2">
          <RouterLink
            v-if="overview && overview.orders.current_pending_orders > 0"
            to="/admin/orders"
            class="inline-flex items-center gap-1.5 rounded-lg border border-amber-200 bg-amber-50 px-3 py-1.5 text-xs font-medium text-amber-800 transition-colors hover:bg-amber-100 dark:border-amber-700/40 dark:bg-amber-900/20 dark:text-amber-300 dark:hover:bg-amber-900/30"
          >
            <span class="h-2 w-2 rounded-full bg-amber-500"></span>
            {{ t('admin.commerce.alerts.pendingOrders', { count: overview.orders.current_pending_orders }) }}
          </RouterLink>
          <RouterLink
            v-if="overview && overview.orders.current_refund_requested > 0"
            to="/admin/orders"
            class="inline-flex items-center gap-1.5 rounded-lg border border-purple-200 bg-purple-50 px-3 py-1.5 text-xs font-medium text-purple-800 transition-colors hover:bg-purple-100 dark:border-purple-700/40 dark:bg-purple-900/20 dark:text-purple-300 dark:hover:bg-purple-900/30"
          >
            <span class="h-2 w-2 rounded-full bg-purple-500"></span>
            {{ t('admin.commerce.alerts.refundRequested', { count: overview.orders.current_refund_requested }) }}
          </RouterLink>
          <div class="flex flex-wrap items-center gap-1.5">
            <RouterLink
              v-if="paymentEnabled"
              to="/admin/orders"
              class="btn btn-secondary btn-sm"
            >
              <Icon name="receipt" size="xs" class="mr-1" />
              {{ t('admin.commerce.quickLinks.orders') }}
            </RouterLink>
            <RouterLink to="/admin/redeem" class="btn btn-secondary btn-sm">
              <Icon name="ticket" size="xs" class="mr-1" />
              {{ t('admin.commerce.quickLinks.redeemCodes') }}
            </RouterLink>
            <RouterLink to="/admin/users" class="btn btn-secondary btn-sm">
              <Icon name="users" size="xs" class="mr-1" />
              {{ t('admin.commerce.quickLinks.users') }}
            </RouterLink>
          </div>
        </div>

        <div class="flex items-center gap-2">
          <div class="flex rounded-lg border border-gray-200 dark:border-dark-600">
            <button
              v-for="d in DAYS_OPTIONS"
              :key="d"
              type="button"
              :data-testid="`commerce-days-${d}`"
              class="px-3 py-1.5 text-xs font-medium transition-colors first:rounded-l-lg last:rounded-r-lg"
              :class="days === d
                ? 'bg-primary-600 text-white'
                : 'text-gray-600 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700'"
              @click="days = d"
            >
              {{ t('admin.commerce.daysOption', { days: d }) }}
            </button>
          </div>
          <button
            type="button"
            class="btn btn-secondary"
            :disabled="loading"
            :title="t('common.refresh')"
            @click="loadOverview"
          >
            <Icon name="refresh" size="md" :class="loading ? 'animate-spin' : ''" />
          </button>
        </div>
      </div>

      <!-- Loading -->
      <div v-if="loading && !overview" class="flex items-center justify-center py-16">
        <LoadingSpinner />
      </div>

      <template v-else-if="overview">
        <!-- Row 1: 4 Executive KPI Cards -->
        <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
          <!-- KPI 1: Online Revenue & Credited Balance -->
          <div class="card p-4">
            <div class="flex items-start justify-between gap-2">
              <div class="min-w-0">
                <p class="text-xs font-medium text-gray-500 dark:text-gray-400">
                  {{ t('admin.commerce.kpi.onlineRevenue') }}
                </p>
                <div v-if="totalRevenueEntries.length > 0" class="mt-1 space-y-0.5">
                  <p
                    v-for="[currency, amount] in totalRevenueEntries"
                    :key="currency"
                    class="text-xl font-bold text-gray-900 dark:text-white"
                  >
                    {{ formatMoney(currency, amount) }}
                  </p>
                </div>
                <p v-else class="mt-1 text-xl font-bold text-gray-400 dark:text-dark-400">
                  {{ formatUsd(0) }}
                </p>
              </div>
              <div class="rounded-lg bg-emerald-100 p-2 dark:bg-emerald-900/30">
                <Icon name="dollar" size="md" class="text-emerald-600 dark:text-emerald-400" :stroke-width="2" />
              </div>
            </div>
            <div class="mt-3 space-y-1 border-t border-gray-100 pt-2.5 text-xs text-gray-500 dark:border-dark-700 dark:text-gray-400">
              <div class="flex items-center justify-between gap-2">
                <span>{{ t('admin.commerce.kpi.todayPaid') }}</span>
                <span class="font-medium text-gray-700 dark:text-gray-200">
                  {{ formatCurrencyMapInline(overview.orders.today_paid_amount_by_currency) }}
                </span>
              </div>
              <div class="flex items-center justify-between gap-2">
                <span>{{ t('admin.commerce.kpi.creditedBalance') }}</span>
                <span class="font-medium text-emerald-600 dark:text-emerald-400">
                  {{ formatUsd(overview.orders.total_credited_usd) }}
                  <span v-if="overview.orders.total_bonus_usd > 0" class="text-[11px] text-amber-600 dark:text-amber-400">
                    (+{{ formatUsd(overview.orders.total_bonus_usd) }})
                  </span>
                </span>
              </div>
            </div>
          </div>

          <!-- KPI 2: Order Completion Rate -->
          <div class="card p-4">
            <div class="flex items-start justify-between gap-2">
              <div class="min-w-0">
                <p class="text-xs font-medium text-gray-500 dark:text-gray-400">
                  {{ t('admin.commerce.kpi.completionRate') }}
                </p>
                <p class="mt-1 text-2xl font-bold" :class="completionRateColor(overview.orders.completion_rate, overview.orders.total_created)">
                  {{ overview.orders.completion_rate.toFixed(1) }}%
                </p>
                <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
                  {{ t('admin.commerce.kpi.completedOfTotal', { completed: overview.orders.completed_count, total: overview.orders.total_created }) }}
                </p>
              </div>
              <div class="rounded-lg bg-blue-100 p-2 dark:bg-blue-900/30">
                <Icon name="checkCircle" size="md" class="text-blue-600 dark:text-blue-400" :stroke-width="2" />
              </div>
            </div>
            <div class="mt-3 space-y-1 border-t border-gray-100 pt-2.5 text-xs text-gray-500 dark:border-dark-700 dark:text-gray-400">
              <div class="flex items-center justify-between gap-2">
                <span>{{ t('admin.commerce.kpi.paidRate') }}</span>
                <span class="font-medium text-gray-700 dark:text-gray-200">{{ overview.orders.paid_rate.toFixed(1) }}%</span>
              </div>
              <div class="flex items-center justify-between gap-2">
                <span>{{ t('admin.commerce.kpi.todayCompleted', { count: overview.orders.today_completed_count }) }}</span>
                <span class="font-medium text-gray-700 dark:text-gray-200">
                  {{ t('admin.commerce.kpi.avgOrder') }}: {{ formatCurrencyMapInline(overview.orders.avg_paid_amount_by_currency) }}
                </span>
              </div>
            </div>
          </div>

          <!-- KPI 3: Redeem Code Summary -->
          <div class="card p-4">
            <div class="flex items-start justify-between gap-2">
              <div class="min-w-0">
                <p class="text-xs font-medium text-gray-500 dark:text-gray-400">
                  {{ t('admin.commerce.kpi.redeemSummary') }}
                </p>
                <p class="mt-1 text-2xl font-bold text-gray-900 dark:text-white">
                  {{ formatUsd(overview.redeem_codes.period_balance_usd) }}
                </p>
                <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
                  {{ t('admin.commerce.kpi.periodRedemptions', { count: overview.redeem_codes.period_redemptions }) }}
                  · {{ t('admin.commerce.kpi.todayRedemptions', { count: overview.redeem_codes.today_redemptions }) }}
                </p>
              </div>
              <div class="rounded-lg bg-indigo-100 p-2 dark:bg-indigo-900/30">
                <Icon name="ticket" size="md" class="text-indigo-600 dark:text-indigo-400" :stroke-width="2" />
              </div>
            </div>
            <div class="mt-3 space-y-1 border-t border-gray-100 pt-2.5 text-xs text-gray-500 dark:border-dark-700 dark:text-gray-400">
              <div class="flex items-center justify-between gap-2">
                <span>{{ t('admin.commerce.kpi.poolRate', { rate: overview.redeem_codes.pool_redemption_rate.toFixed(1) }) }}</span>
                <span class="font-medium text-gray-700 dark:text-gray-200">
                  {{ overview.redeem_codes.used_codes }} / {{ overview.redeem_codes.total_codes }}
                </span>
              </div>
              <div class="flex items-center justify-between gap-2">
                <span>{{ t('admin.commerce.kpi.uniqueUsers', { count: overview.redeem_codes.period_unique_users }) }}</span>
                <span class="font-medium text-indigo-600 dark:text-indigo-400">
                  {{ t('admin.commerce.redeem.generatedInPeriod', { count: overview.redeem_codes.period_generated_codes }) }}
                </span>
              </div>
            </div>
          </div>

          <!-- KPI 4: Refunds, Promo & Admin Adjustments -->
          <div class="card p-4">
            <div class="flex items-start justify-between gap-2">
              <div class="min-w-0">
                <p class="text-xs font-medium text-gray-500 dark:text-gray-400">
                  {{ t('admin.commerce.kpi.refundAndOther') }}
                </p>
                <p class="mt-1 text-xl font-bold text-gray-900 dark:text-white">
                  {{ formatCurrencyMapInline(overview.orders.refunded_amount_by_currency) }}
                </p>
                <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
                  {{ t('admin.commerce.kpi.refundCount', { count: overview.orders.refunded_count, rate: overview.orders.refund_rate.toFixed(1) }) }}
                </p>
              </div>
              <div class="rounded-lg bg-amber-100 p-2 dark:bg-amber-900/30">
                <Icon name="sliders" size="md" class="text-amber-600 dark:text-amber-400" :stroke-width="2" />
              </div>
            </div>
            <div class="mt-3 space-y-1 border-t border-gray-100 pt-2.5 text-xs text-gray-500 dark:border-dark-700 dark:text-gray-400">
              <div class="flex items-center justify-between gap-2">
                <span>{{ t('admin.commerce.kpi.adminAdjust', { count: overview.admin_adjustments.period_count }) }}</span>
                <span class="font-medium" :class="overview.admin_adjustments.period_balance_usd >= 0 ? 'text-emerald-600 dark:text-emerald-400' : 'text-red-600 dark:text-red-400'">
                  {{ formatSignedUsd(overview.admin_adjustments.period_balance_usd) }}
                </span>
              </div>
              <div class="flex items-center justify-between gap-2">
                <span>{{ t('admin.commerce.kpi.promoPeriod', { count: overview.promo_codes.period_usages }) }}</span>
                <span class="font-medium text-gray-700 dark:text-gray-200">
                  {{ formatUsd(overview.promo_codes.period_bonus_usd) }}
                </span>
              </div>
            </div>
          </div>
        </div>

        <!-- Row 2: Dual Trend Charts -->
        <div class="grid grid-cols-1 gap-6 lg:grid-cols-2">
          <CommerceOrderTrendChart :data="overview.orders.daily_series || []" :loading="loading" />
          <CommerceRedeemTrendChart :data="overview.redeem_codes.daily_series || []" :loading="loading" />
        </div>

        <!-- Row 3: Order Status Funnel & Payment Method Conversion -->
        <div class="grid grid-cols-1 gap-6 lg:grid-cols-2">
          <!-- Left: Order Status Breakdown + Order Type Split -->
          <div class="card p-5">
            <div class="mb-4 flex items-center justify-between">
              <h3 class="text-sm font-semibold text-gray-900 dark:text-white">
                {{ t('admin.commerce.funnel.title') }}
              </h3>
              <span class="text-xs text-gray-500 dark:text-gray-400">
                {{ t('admin.commerce.funnel.totalOrders', { count: overview.orders.total_created }) }}
              </span>
            </div>

            <div class="space-y-3">
              <div
                v-for="bucket in overview.orders.status_breakdown"
                :key="bucket.status"
                class="space-y-1"
              >
                <div class="flex items-center justify-between text-xs">
                  <span class="font-medium text-gray-700 dark:text-gray-300">
                    {{ statusLabel(bucket.status) }}
                  </span>
                  <span class="tabular-nums text-gray-600 dark:text-gray-400">
                    <strong class="font-semibold text-gray-900 dark:text-white">{{ bucket.count }}</strong>
                    ({{ bucket.ratio.toFixed(1) }}%)
                  </span>
                </div>
                <div class="h-2 w-full overflow-hidden rounded-full bg-gray-100 dark:bg-dark-700">
                  <div
                    class="h-full rounded-full transition-all duration-300"
                    :class="statusBarClass(bucket.status)"
                    :style="{ width: `${Math.min(100, Math.max(bucket.count > 0 ? 2 : 0, bucket.ratio))}%` }"
                  />
                </div>
              </div>
            </div>

            <!-- Order Type Breakdown -->
            <div class="mt-5 border-t border-gray-100 pt-4 dark:border-dark-700">
              <p class="mb-3 text-xs font-semibold uppercase tracking-wide text-gray-500 dark:text-gray-400">
                {{ t('admin.commerce.funnel.orderTypesTitle') }}
              </p>
              <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div
                  v-for="ot in overview.orders.order_types"
                  :key="ot.order_type"
                  class="rounded-xl border border-gray-100 bg-gray-50/70 p-3 dark:border-dark-700 dark:bg-dark-800/60"
                >
                  <div class="flex items-center justify-between">
                    <span class="text-xs font-semibold text-gray-900 dark:text-white">
                      {{ orderTypeLabel(ot.order_type) }}
                    </span>
                    <span class="text-xs font-semibold" :class="completionRateColor(ot.completion_rate, ot.created_count)">
                      {{ ot.completion_rate.toFixed(1) }}%
                    </span>
                  </div>
                  <p class="mt-1.5 text-sm font-bold text-gray-900 dark:text-white">
                    {{ formatCurrencyMapInline(ot.paid_amount_by_currency) }}
                  </p>
                  <p class="mt-1 text-[11px] text-gray-500 dark:text-gray-400">
                    {{ t('admin.commerce.funnel.completedShort') }} {{ ot.completed_count }} / {{ t('admin.commerce.funnel.createdShort') }} {{ ot.created_count }}
                  </p>
                </div>
              </div>
            </div>
          </div>

          <!-- Right: Payment Channel Performance -->
          <div class="card p-5">
            <h3 class="mb-4 text-sm font-semibold text-gray-900 dark:text-white">
              {{ t('admin.commerce.channels.title') }}
            </h3>
            <div
              v-if="!overview.orders.payment_methods?.length"
              class="flex h-48 items-center justify-center text-sm text-gray-500 dark:text-gray-400"
            >
              {{ t('admin.commerce.channels.empty') }}
            </div>
            <div v-else class="overflow-x-auto">
              <table class="min-w-full divide-y divide-gray-100 text-sm dark:divide-dark-700">
                <thead>
                  <tr class="text-left text-xs font-medium text-gray-500 dark:text-gray-400">
                    <th class="pb-2.5 pr-3">{{ t('admin.commerce.channels.method') }}</th>
                    <th class="pb-2.5 px-2 text-right">{{ t('admin.commerce.channels.created') }}</th>
                    <th class="pb-2.5 px-2 text-right">{{ t('admin.commerce.channels.completed') }}</th>
                    <th class="pb-2.5 px-3">{{ t('admin.commerce.channels.completionRate') }}</th>
                    <th class="pb-2.5 pl-2 text-right">{{ t('admin.commerce.channels.revenue') }}</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-gray-100 dark:divide-dark-700/70">
                  <tr v-for="method in overview.orders.payment_methods" :key="method.type">
                    <td class="py-2.5 pr-3">
                      <div class="flex items-center gap-2">
                        <span :class="['h-2.5 w-2.5 shrink-0 rounded-full', methodColor(method.type)]" />
                        <span class="font-medium text-gray-800 dark:text-gray-200">
                          {{ methodLabel(method.type) }}
                        </span>
                      </div>
                    </td>
                    <td class="py-2.5 px-2 text-right tabular-nums text-gray-600 dark:text-gray-300">
                      {{ method.created_count }}
                    </td>
                    <td class="py-2.5 px-2 text-right tabular-nums font-medium text-gray-900 dark:text-white">
                      {{ method.completed_count }}
                    </td>
                    <td class="py-2.5 px-3">
                      <div class="flex items-center gap-2">
                        <div class="h-1.5 w-16 overflow-hidden rounded-full bg-gray-100 dark:bg-dark-700">
                          <div
                            class="h-full rounded-full"
                            :class="rateBarClass(method.completion_rate)"
                            :style="{ width: `${Math.min(100, method.completion_rate)}%` }"
                          />
                        </div>
                        <span class="tabular-nums text-xs font-semibold" :class="completionRateColor(method.completion_rate, method.created_count)">
                          {{ method.completion_rate.toFixed(1) }}%
                        </span>
                      </div>
                    </td>
                    <td class="py-2.5 pl-2 text-right tabular-nums font-medium text-gray-900 dark:text-white">
                      {{ formatCurrencyMapInline(method.paid_amount_by_currency) }}
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>
        </div>

        <!-- Row 4: Redeem Code Pool by Type + Recent Redemptions / Top Payers -->
        <div class="grid grid-cols-1 gap-6 lg:grid-cols-2">
          <!-- Left: Redeem Code Pool & Breakdown by Type -->
          <div class="card flex flex-col justify-between p-5">
            <div>
              <div class="mb-4 flex flex-wrap items-baseline justify-between gap-2">
                <h3 class="text-sm font-semibold text-gray-900 dark:text-white">
                  {{ t('admin.commerce.redeem.title') }}
                </h3>
                <span class="text-xs text-gray-500 dark:text-gray-400">
                  {{ t('admin.commerce.redeem.poolSummary', {
                    total: overview.redeem_codes.total_codes,
                    used: overview.redeem_codes.used_codes,
                    unused: overview.redeem_codes.unused_codes,
                    expired: overview.redeem_codes.expired_codes,
                  }) }}
                </span>
              </div>

              <div class="overflow-x-auto">
                <table class="min-w-full divide-y divide-gray-100 text-sm dark:divide-dark-700">
                  <thead>
                    <tr class="text-left text-xs font-medium text-gray-500 dark:text-gray-400">
                      <th class="pb-2.5 pr-3">{{ t('admin.commerce.redeem.colType') }}</th>
                      <th class="pb-2.5 px-2 text-right">{{ t('admin.commerce.redeem.colPool') }}</th>
                      <th class="pb-2.5 px-2 text-right">{{ t('admin.commerce.redeem.colAvailable') }}</th>
                      <th class="pb-2.5 px-3">{{ t('admin.commerce.redeem.colRate') }}</th>
                      <th class="pb-2.5 pl-2 text-right">{{ t('admin.commerce.redeem.colPeriod') }}</th>
                    </tr>
                  </thead>
                  <tbody class="divide-y divide-gray-100 dark:divide-dark-700/70">
                    <tr v-for="item in overview.redeem_codes.by_type" :key="item.type">
                      <td class="py-2.5 pr-3">
                        <span class="inline-flex items-center rounded-md px-2 py-0.5 text-xs font-medium" :class="redeemTypeBadgeClass(item.type)">
                          {{ redeemTypeLabel(item.type) }}
                        </span>
                      </td>
                      <td class="py-2.5 px-2 text-right tabular-nums text-gray-700 dark:text-gray-200">
                        <strong>{{ item.used_codes }}</strong> / {{ item.total_codes }}
                      </td>
                      <td class="py-2.5 px-2 text-right tabular-nums text-xs text-gray-500 dark:text-gray-400">
                        <span class="text-emerald-600 dark:text-emerald-400">{{ item.unused_codes }}</span>
                        /
                        <span class="text-gray-400">{{ item.expired_codes }}</span>
                      </td>
                      <td class="py-2.5 px-3">
                        <div class="flex items-center gap-2">
                          <div class="h-1.5 w-14 overflow-hidden rounded-full bg-gray-100 dark:bg-dark-700">
                            <div
                              class="h-full rounded-full bg-indigo-500"
                              :style="{ width: `${Math.min(100, item.redemption_rate)}%` }"
                            />
                          </div>
                          <span class="tabular-nums text-xs text-gray-600 dark:text-gray-300">
                            {{ item.redemption_rate.toFixed(0) }}%
                          </span>
                        </div>
                      </td>
                      <td class="py-2.5 pl-2 text-right tabular-nums text-xs">
                        <span class="font-semibold text-gray-900 dark:text-white">{{ item.period_redemptions }}{{ t('admin.commerce.redeem.timesSuffix') }}</span>
                        <span v-if="item.type === 'balance' && item.period_value > 0" class="ml-1 text-emerald-600 dark:text-emerald-400">
                          ({{ formatUsd(item.period_value) }})
                        </span>
                        <span v-else-if="item.type === 'subscription' && item.period_value > 0" class="ml-1 text-blue-600 dark:text-blue-400">
                          ({{ item.period_value }}{{ t('admin.commerce.redeem.daysSuffix') }})
                        </span>
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </div>

            <div class="mt-4 rounded-xl border border-gray-100 bg-gray-50/70 px-3.5 py-2.5 text-xs text-gray-600 dark:border-dark-700 dark:bg-dark-800/60 dark:text-gray-300">
              {{ t('admin.commerce.redeem.promoFooter', {
                total: overview.promo_codes.total_codes,
                active: overview.promo_codes.active_codes,
                totalUsages: overview.promo_codes.total_usages,
                bonus: formatUsd(overview.promo_codes.period_bonus_usd),
              }) }}
            </div>
          </div>

          <!-- Right: Tabbed Panel — Recent Redemptions & Top Payers -->
          <div class="card p-5">
            <div class="mb-4 flex flex-wrap items-center justify-between gap-2">
              <div class="inline-flex rounded-lg border border-gray-200 p-0.5 dark:border-dark-600">
                <button
                  type="button"
                  data-testid="commerce-activity-redeem"
                  class="rounded-md px-3 py-1 text-xs font-medium transition-colors"
                  :class="activityTab === 'redemptions'
                    ? 'bg-primary-600 text-white'
                    : 'text-gray-600 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700'"
                  @click="activityTab = 'redemptions'"
                >
                  {{ t('admin.commerce.activity.tabRecentRedemptions') }}
                </button>
                <button
                  type="button"
                  data-testid="commerce-activity-top-users"
                  class="rounded-md px-3 py-1 text-xs font-medium transition-colors"
                  :class="activityTab === 'topUsers'
                    ? 'bg-primary-600 text-white'
                    : 'text-gray-600 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700'"
                  @click="activityTab = 'topUsers'"
                >
                  {{ t('admin.commerce.activity.tabTopUsers') }}
                </button>
              </div>
            </div>

            <!-- Tab 1: Recent Redemptions -->
            <template v-if="activityTab === 'redemptions'">
              <div
                v-if="!overview.redeem_codes.recent_redemptions?.length"
                class="flex h-48 items-center justify-center text-sm text-gray-500 dark:text-gray-400"
              >
                {{ t('admin.commerce.activity.emptyRedemptions') }}
              </div>
              <div v-else class="max-h-72 overflow-y-auto">
                <table class="min-w-full divide-y divide-gray-100 text-xs dark:divide-dark-700">
                  <thead>
                    <tr class="text-left font-medium text-gray-500 dark:text-gray-400">
                      <th class="pb-2 pr-2">{{ t('admin.commerce.activity.colCode') }}</th>
                      <th class="pb-2 px-2">{{ t('admin.commerce.activity.colType') }}</th>
                      <th class="pb-2 px-2 text-right">{{ t('admin.commerce.activity.colValue') }}</th>
                      <th class="pb-2 px-2">{{ t('admin.commerce.activity.colUser') }}</th>
                      <th class="pb-2 pl-2 text-right">{{ t('admin.commerce.activity.colTime') }}</th>
                    </tr>
                  </thead>
                  <tbody class="divide-y divide-gray-100 dark:divide-dark-700/70">
                    <tr v-for="(item, idx) in overview.redeem_codes.recent_redemptions" :key="`${item.code_masked}-${item.used_at}-${idx}`">
                      <td class="py-2 pr-2 font-mono text-gray-800 dark:text-gray-200">{{ item.code_masked }}</td>
                      <td class="py-2 px-2">
                        <span class="inline-flex rounded px-1.5 py-0.5 text-[11px] font-medium" :class="redeemTypeBadgeClass(item.type)">
                          {{ redeemTypeLabel(item.type) }}
                        </span>
                      </td>
                      <td class="py-2 px-2 text-right font-medium tabular-nums text-gray-900 dark:text-white">
                        {{ formatRedemptionValue(item) }}
                      </td>
                      <td class="max-w-[140px] truncate py-2 px-2 text-gray-600 dark:text-gray-300" :title="item.user_email">
                        {{ item.user_email || `#${item.user_id}` }}
                      </td>
                      <td class="whitespace-nowrap py-2 pl-2 text-right tabular-nums text-gray-500 dark:text-gray-400">
                        {{ formatShortDateTime(item.used_at) }}
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </template>

            <!-- Tab 2: Top Payers -->
            <template v-else>
              <div
                v-if="sortedTopUsersEntries.length === 0"
                class="flex h-48 items-center justify-center text-sm text-gray-500 dark:text-gray-400"
              >
                {{ t('admin.commerce.activity.emptyTopUsers') }}
              </div>
              <div v-else class="max-h-72 space-y-3 overflow-y-auto">
                <div v-for="[currency, users] in sortedTopUsersEntries" :key="currency" class="space-y-1.5">
                  <p class="text-xs font-semibold text-gray-500 dark:text-gray-400">{{ currency }}</p>
                  <div
                    v-for="(user, idx) in users"
                    :key="`${currency}-${user.user_id}`"
                    class="flex items-center justify-between rounded-lg px-2.5 py-2 hover:bg-gray-50 dark:hover:bg-dark-700/60"
                  >
                    <div class="flex min-w-0 items-center gap-2.5">
                      <span :class="['flex h-6 w-6 shrink-0 items-center justify-center rounded-full text-xs font-bold', rankClass(idx)]">
                        {{ idx + 1 }}
                      </span>
                      <div class="min-w-0">
                        <p class="truncate text-sm text-gray-800 dark:text-gray-200">{{ user.email }}</p>
                        <p class="text-[11px] text-gray-400">{{ t('admin.commerce.activity.ordersCount', { count: user.order_count }) }}</p>
                      </div>
                    </div>
                    <span class="ml-2 shrink-0 text-sm font-semibold tabular-nums text-gray-900 dark:text-white">
                      {{ formatMoney(currency, user.amount) }}
                    </span>
                  </div>
                </div>
              </div>
            </template>
          </div>
        </div>
      </template>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/core/stores/appStore'
import { FeatureFlags, isFeatureFlagEnabled } from '@/core/services/featureFlags'
import { extractI18nErrorMessage } from '@/core/utils/apiError'
import { getCommerceOverview } from '@/features/admin-orders/data/datasources/adminPaymentQueries'
import type {
  CommerceOverview,
  CommerceRecentRedemption,
  CommerceTopUser,
} from '@/features/admin-orders/data/dtos/adminPaymentDtos'
import AppLayout from '@/common/widgets/layout/AppLayout.vue'
import LoadingSpinner from '@/common/widgets/feedback/LoadingSpinner.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import CommerceOrderTrendChart from '@/features/admin-orders/presentation/widgets/CommerceOrderTrendChart.vue'
import CommerceRedeemTrendChart from '@/features/admin-orders/presentation/widgets/CommerceRedeemTrendChart.vue'

const { t } = useI18n()
const appStore = useAppStore()

const DAYS_OPTIONS = [7, 14, 30, 90] as const
const days = ref<number>(30)
const loading = ref(false)
const overview = ref<CommerceOverview | null>(null)
const activityTab = ref<'redemptions' | 'topUsers'>('redemptions')
let requestSequence = 0

const paymentEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.payment))

const totalRevenueEntries = computed(() =>
  sortMoneyMap(overview.value?.orders.total_paid_amount_by_currency),
)

const sortedTopUsersEntries = computed<[string, CommerceTopUser[]][]>(() => {
  const raw = overview.value?.orders.top_users_by_currency || {}
  return Object.entries(raw)
    .filter(([, users]) => users.length > 0)
    .sort(([a], [b]) => a.localeCompare(b))
})

function sortMoneyMap(map: Record<string, number> | undefined | null): [string, number][] {
  if (!map) return []
  return Object.entries(map)
    .filter(([currency, amount]) => currency.trim() !== '' && Number.isFinite(amount))
    .sort(([a], [b]) => a.localeCompare(b))
}

function formatMoney(currency: string, amount: number): string {
  try {
    return new Intl.NumberFormat(undefined, { style: 'currency', currency }).format(amount)
  } catch {
    return `${currency} ${amount.toFixed(2)}`
  }
}

function formatUsd(amount: number): string {
  return `$${Number(amount || 0).toFixed(2)}`
}

function formatSignedUsd(amount: number): string {
  const num = Number(amount || 0)
  return `${num >= 0 ? '+' : '-'}$${Math.abs(num).toFixed(2)}`
}

function formatCurrencyMapInline(map: Record<string, number> | undefined | null): string {
  const entries = sortMoneyMap(map)
  if (entries.length === 0) return formatUsd(0)
  return entries.map(([currency, amount]) => formatMoney(currency, amount)).join(' / ')
}

function completionRateColor(rate: number, total: number): string {
  if (total === 0) return 'text-gray-400 dark:text-dark-400'
  if (rate >= 70) return 'text-emerald-600 dark:text-emerald-400'
  if (rate >= 40) return 'text-amber-600 dark:text-amber-400'
  return 'text-red-600 dark:text-red-400'
}

function rateBarClass(rate: number): string {
  if (rate >= 70) return 'bg-emerald-500'
  if (rate >= 40) return 'bg-amber-500'
  return 'bg-red-500'
}

function statusLabel(status: string): string {
  const map: Record<string, string> = {
    COMPLETED: t('admin.commerce.funnel.statusCompleted'),
    PROCESSING: t('admin.commerce.funnel.statusProcessing'),
    PENDING: t('admin.commerce.funnel.statusPending'),
    EXPIRED: t('admin.commerce.funnel.statusExpired'),
    CANCELLED: t('admin.commerce.funnel.statusCancelled'),
    FAILED: t('admin.commerce.funnel.statusFailed'),
    REFUNDED: t('admin.commerce.funnel.statusRefunded'),
  }
  return map[status] || status
}

function statusBarClass(status: string): string {
  const map: Record<string, string> = {
    COMPLETED: 'bg-emerald-500',
    PROCESSING: 'bg-blue-500',
    PENDING: 'bg-amber-500',
    EXPIRED: 'bg-slate-400 dark:bg-slate-500',
    CANCELLED: 'bg-gray-400 dark:bg-dark-500',
    FAILED: 'bg-red-500',
    REFUNDED: 'bg-purple-500',
  }
  return map[status] || 'bg-gray-400'
}

function orderTypeLabel(orderType: string): string {
  if (orderType === 'subscription') return t('admin.commerce.funnel.typeSubscription')
  return t('admin.commerce.funnel.typeBalance')
}

function methodLabel(type: string): string {
  const map: Record<string, string> = {
    alipay: t('payment.methods.alipay'),
    alipay_direct: t('payment.methods.alipay_direct'),
    wxpay: t('payment.methods.wxpay'),
    wxpay_direct: t('payment.methods.wxpay_direct'),
    stripe: t('payment.methods.stripe'),
    easypay: t('payment.methods.easypay'),
    airwallex: t('payment.methods.airwallex'),
  }
  return map[type] || type
}

function methodColor(type: string): string {
  const map: Record<string, string> = {
    alipay: 'bg-blue-500',
    alipay_direct: 'bg-blue-400',
    wxpay: 'bg-emerald-500',
    wxpay_direct: 'bg-emerald-400',
    stripe: 'bg-purple-500',
    easypay: 'bg-cyan-500',
    airwallex: 'bg-indigo-500',
  }
  return map[type] || 'bg-gray-400'
}

function redeemTypeLabel(type: string): string {
  const map: Record<string, string> = {
    balance: t('admin.commerce.redeem.typeBalance'),
    subscription: t('admin.commerce.redeem.typeSubscription'),
    concurrency: t('admin.commerce.redeem.typeConcurrency'),
    invitation: t('admin.commerce.redeem.typeInvitation'),
  }
  return map[type] || type
}

function redeemTypeBadgeClass(type: string): string {
  const map: Record<string, string> = {
    balance: 'bg-emerald-100 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300',
    subscription: 'bg-blue-100 text-blue-700 dark:bg-blue-900/30 dark:text-blue-300',
    concurrency: 'bg-amber-100 text-amber-700 dark:bg-amber-900/30 dark:text-amber-300',
    invitation: 'bg-purple-100 text-purple-700 dark:bg-purple-900/30 dark:text-purple-300',
  }
  return map[type] || 'bg-gray-100 text-gray-700 dark:bg-dark-700 dark:text-gray-300'
}

function formatRedemptionValue(item: CommerceRecentRedemption): string {
  if (item.type === 'balance') return formatUsd(item.value)
  if (item.type === 'subscription') return `${item.validity_days || 0}${t('admin.commerce.redeem.daysSuffix')}`
  if (item.type === 'concurrency') return `+${item.value}`
  return '1'
}

function formatShortDateTime(iso: string): string {
  if (!iso) return '-'
  const dt = new Date(iso)
  if (Number.isNaN(dt.getTime())) return iso
  const mm = String(dt.getMonth() + 1).padStart(2, '0')
  const dd = String(dt.getDate()).padStart(2, '0')
  const hh = String(dt.getHours()).padStart(2, '0')
  const min = String(dt.getMinutes()).padStart(2, '0')
  return `${mm}-${dd} ${hh}:${min}`
}

function rankClass(idx: number): string {
  if (idx === 0) return 'bg-yellow-100 text-yellow-700 dark:bg-yellow-900/30 dark:text-yellow-400'
  if (idx === 1) return 'bg-gray-200 text-gray-600 dark:bg-gray-700 dark:text-gray-300'
  if (idx === 2) return 'bg-amber-100 text-amber-700 dark:bg-amber-900/30 dark:text-amber-400'
  return 'bg-gray-100 text-gray-500 dark:bg-dark-700 dark:text-gray-400'
}

async function loadOverview() {
  const sequence = ++requestSequence
  const requestedDays = days.value
  loading.value = true
  try {
    const res = await getCommerceOverview(requestedDays)
    if (sequence !== requestSequence) return
    overview.value = res.data
  } catch (err: unknown) {
    if (sequence !== requestSequence) return
    appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error')))
  } finally {
    if (sequence === requestSequence) {
      loading.value = false
    }
  }
}

watch(days, () => {
  void loadOverview()
})

onMounted(() => {
  void loadOverview()
})

onUnmounted(() => {
  requestSequence += 1
})
</script>
