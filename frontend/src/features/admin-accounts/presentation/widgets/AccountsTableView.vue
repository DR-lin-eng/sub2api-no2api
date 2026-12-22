<template>
  <TablePageLayout :density="table.rowDensity.value">
    <template #actions>
      <AccountStatusSummaryBar
        :summary="filters.statusSummary.value"
        :active-status="filters.params.status"
        :loading="filters.statusSummaryLoading.value"
        @select="filters.selectStatusFromSummary"
      />
    </template>

    <template #filters>
      <div class="flex flex-wrap-reverse items-start justify-between gap-3">
        <AccountTableFilters
          v-model:searchQuery="filters.params.search"
          :filters="filters.params"
          :groups="filters.groups.value"
          @update:filters="(newFilters) => Object.assign(filters.params, newFilters)"
          @change="filters.debouncedReload"
          @update:searchQuery="filters.debouncedReload"
          @reset-all="filters.resetAllFilters"
        />
        <AccountTableActions
          :loading="toolbar.loading.value"
          @refresh="toolbar.handleManualRefresh"
          @create="toolbar.openCreate"
        >
          <template #after>
            <AccountAutoRefreshMenu
              :ref="bindAutoRefreshRef"
              :show="toolbar.showAutoRefreshDropdown.value"
              :enabled="toolbar.autoRefreshEnabled.value"
              :countdown="toolbar.autoRefreshCountdown.value"
              :intervals="toolbar.autoRefreshIntervals"
              :interval-seconds="toolbar.autoRefreshIntervalSeconds.value"
              :interval-label="toolbar.autoRefreshIntervalLabel"
              @toggle="toggleAutoRefreshDropdown"
              @update:enabled="toolbar.setAutoRefreshEnabled"
              @update:interval="toolbar.setAutoRefreshInterval"
            />
            <AccountViewSettingsPopover
              :ref="bindViewSettingsRef"
              :show="toolbar.showViewSettingsPopover.value"
              :active-preset="toolbar.activeViewPreset.value"
              :density="toolbar.rowDensity.value"
              :toggleable-columns="toolbar.toggleableColumns.value"
              :is-column-visible="toolbar.isColumnVisible"
              @toggle="toolbar.toggleViewSettingsPopover"
              @apply-preset="toolbar.applyViewPreset"
              @update:density="toolbar.setRowDensity"
              @toggle-column="toolbar.toggleColumn"
              @reset="toolbar.resetColumnPreferences"
            />
            <AccountToolsMenu
              :ref="bindToolsMenuRef"
              :show="toolbar.showAccountToolsDropdown.value"
              :selected-count="selection.selIds.value.length"
              :dropdown-style="toolbar.accountToolsDropdownStyle.value"
              :max-height="toolbar.accountToolsDropdownPosition.maxHeight"
              @toggle="toolbar.toggleAccountToolsDropdown"
              @edit-filtered="toolbar.openBulkEditFilteredFromMenu"
              @sync-crs="toolbar.openSyncFromCrs"
              @import-data="toolbar.openImportData"
              @export-data="toolbar.openExportDataDialogFromMenu"
              @error-passthrough="toolbar.openErrorPassthrough"
              @tls-profiles="toolbar.openTLSFingerprintProfiles"
            />
          </template>
        </AccountTableActions>
      </div>
      <div
        v-if="toolbar.hasPendingListSync.value"
        class="mt-2 flex items-center justify-between rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-sm text-amber-800 dark:border-amber-700/40 dark:bg-amber-900/20 dark:text-amber-200"
      >
        <span>{{ t('admin.accounts.listPendingSyncHint') }}</span>
        <button
          type="button"
          class="btn btn-secondary px-2 py-1 text-xs"
          @click="toolbar.syncPendingListChanges"
        >
          {{ t('admin.accounts.listPendingSyncAction') }}
        </button>
      </div>
    </template>

    <template #table>
      <div class="relative flex min-h-0 flex-1 flex-col overflow-hidden">
        <!-- Non-blocking refresh top progress bar -->
        <div
          v-if="toolbar.loading.value && table.accounts.value.length > 0"
          data-test="accounts-refresh-progress"
          class="accounts-refresh-bar pointer-events-none absolute inset-x-0 top-0 z-30 h-0.5 overflow-hidden bg-primary-100/80 dark:bg-primary-950/60"
        >
          <div class="accounts-refresh-bar-indicator h-full w-1/3 bg-primary-500" />
        </div>

        <div
          :ref="bindAccountTableRef"
          class="flex min-h-0 flex-1 flex-col overflow-hidden transition-opacity duration-150"
          :class="{ 'opacity-75': toolbar.loading.value && table.accounts.value.length > 0 }"
          :aria-busy="toolbar.loading.value"
        >
          <DataTable
            :ref="bindDataTableRef"
            :columns="table.cols.value"
            :data="table.accounts.value"
            :loading="toolbar.loading.value && table.accounts.value.length === 0"
            row-key="id"
            :clickable-rows="true"
            :active-row-key="table.inspectedAccountId.value"
            :server-side-sort="true"
            @sort="table.handleSort"
            @row-click="handleRowClick"
            default-sort-key="name"
            default-sort-order="asc"
            :sort-storage-key="table.accountSortStorageKey"
            :estimate-row-height="table.estimateRowHeight.value"
            :overscan="5"
            :virtualize-threshold="50"
          >
            <template #header-select>
              <input
                type="checkbox"
                class="h-4 w-4 cursor-pointer rounded border-gray-300 text-primary-600 focus:ring-primary-500"
                :checked="selection.allVisibleSelected.value"
                @click.stop
                @change="selection.toggleSelectAllVisible($event)"
              />
            </template>
            <template #cell-select="{ row }">
              <input
                type="checkbox"
                :checked="selection.isSelected(row.id)"
                class="rounded border-gray-300 text-primary-600 focus:ring-primary-500"
                @click.stop
                @change="selection.toggleSel(row.id)"
              />
            </template>
            <template #cell-id="{ value }">
              <span class="font-mono text-xs text-gray-500 dark:text-gray-400">#{{ value }}</span>
            </template>
            <template #cell-name="{ row, value }">
              <div class="flex flex-col">
                <HelpTooltip
                  v-if="presentation.accountHomepageUrl(row)"
                  :content="presentation.accountHomepageUrl(row)"
                  width-class="w-max max-w-sm break-all"
                  class="-ml-1 self-start"
                >
                  <template #trigger>
                    <a
                      :href="presentation.accountHomepageUrl(row)"
                      target="_blank"
                      rel="noopener noreferrer"
                      class="border-b border-dotted border-gray-300 font-medium text-gray-900 dark:border-dark-600 dark:text-white"
                      @click.stop
                    >
                      {{ value }}
                    </a>
                  </template>
                </HelpTooltip>
                <span v-else class="font-medium text-gray-900 dark:text-white">{{ value }}</span>
                <span
                  v-if="presentation.accountDisplayEmail(row)"
                  class="max-w-[200px] truncate text-xs text-gray-500 dark:text-gray-400"
                  :title="presentation.accountDisplayEmail(row) + (row.parent_chatgpt_account_id ? ' · ' + row.parent_chatgpt_account_id : '')"
                >
                  {{ presentation.accountDisplayEmail(row) }}
                </span>
              </div>
            </template>
            <template #cell-notes="{ value }">
              <span v-if="value" :title="value" class="block max-w-xs truncate text-sm text-gray-600 dark:text-gray-300">{{ value }}</span>
              <span v-else class="text-sm text-gray-400 dark:text-dark-500">-</span>
            </template>
            <template #cell-platform_type="{ row }">
              <div class="flex min-w-0 flex-col gap-1">
                <div class="flex flex-wrap items-center gap-1">
                  <PlatformTypeBadge
                    :platform="row.platform"
                    :type="row.type"
                    :auth-mode="presentation.getOpenAIAuthMode(row)"
                    :plan-type="presentation.getAccountPlanType(row)"
                    :privacy-mode="row.extra?.privacy_mode || row.parent_privacy_mode"
                    :subscription-expires-at="row.credentials?.subscription_expires_at || row.parent_subscription_expires_at"
                  />
                  <span v-if="row.platform === 'multimodal' && mediaProtocolFromCredentials(row.credentials) === 'ark'"
                    class="rounded bg-fuchsia-50 px-1.5 py-0.5 text-[10px] font-medium text-fuchsia-700 dark:bg-fuchsia-900/30 dark:text-fuchsia-300">
                    Ark
                  </span>
                  <span
                    v-if="row.platform === 'multimodal' && row.credentials?.media_protocol === 'third_party_video'"
                    class="text-xs text-gray-500 dark:text-gray-400"
                  >{{ t('admin.accounts.multimodal.thirdPartyVideo') }}</span>
                  <span
                    v-if="presentation.getAntigravityTierLabel(row)"
                    :class="['inline-block rounded px-1.5 py-0.5 text-[10px] font-medium', presentation.getAntigravityTierClass(row)]"
                  >
                    {{ presentation.getAntigravityTierLabel(row) }}
                  </span>
                </div>
                <div
                  v-if="presentation.getOpenAICompactMeta(row)"
                  :class="[
                    'inline-flex items-center gap-1.5 pl-0.5 text-[11px] font-medium leading-4',
                    presentation.getOpenAICompactMeta(row)?.className
                  ]"
                  :title="presentation.getOpenAICompactTitle(row)"
                >
                  <span :class="['h-1.5 w-1.5 rounded-full', presentation.getOpenAICompactMeta(row)?.dotClass]" />
                  <span>{{ presentation.getOpenAICompactMeta(row)?.label }}</span>
                </div>
              </div>
            </template>
            <template #cell-capacity="{ row }">
              <AccountCapacityCell :account="row" />
            </template>
            <template #cell-status="{ row }">
              <div class="flex flex-wrap items-center gap-1.5" @click.stop>
                <AccountStatusIndicator :account="row" @show-temp-unsched="rowActions.handleShowTempUnsched" />
                <div
                  v-if="row.stream_degraded"
                  class="flex flex-col items-start gap-0.5"
                  :title="t('admin.accounts.streamDegradedTip', { level: row.stream_degradation_level ?? 1, nextProbe: row.stream_next_probe_at ? formatDateTime(row.stream_next_probe_at) : '-' })"
                >
                  <span class="inline-flex items-center rounded bg-amber-100 px-1.5 py-0.5 text-[10px] font-medium text-amber-800 dark:bg-amber-900/40 dark:text-amber-200">
                    {{ t('admin.accounts.streamDegraded', { level: row.stream_degradation_level ?? 1 }) }}
                  </span>
                  <span class="text-[10px] leading-4 text-amber-700 dark:text-amber-300">
                    {{ t('admin.accounts.streamNextProbe', { nextProbe: row.stream_next_probe_at ? formatDateTime(row.stream_next_probe_at) : '-' }) }}
                  </span>
                </div>
              </div>
            </template>
            <template #cell-schedulable="{ row }">
              <button
                type="button"
                :disabled="rowActions.togglingSchedulable.value === row.id"
                class="relative inline-flex h-5 w-9 flex-shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors duration-200 ease-in-out focus:outline-none focus:ring-2 focus:ring-primary-500 focus:ring-offset-2 disabled:cursor-not-allowed disabled:opacity-50 dark:focus:ring-offset-dark-800"
                :class="[row.schedulable ? 'bg-primary-500 hover:bg-primary-600' : 'bg-gray-200 hover:bg-gray-300 dark:bg-dark-600 dark:hover:bg-dark-500']"
                :title="row.schedulable ? t('admin.accounts.schedulableEnabled') : t('admin.accounts.schedulableDisabled')"
                @click.stop="rowActions.handleToggleSchedulable(row)"
              >
                <span
                  class="pointer-events-none inline-block h-4 w-4 transform rounded-full bg-white shadow ring-0 transition duration-200 ease-in-out"
                  :class="[row.schedulable ? 'translate-x-4' : 'translate-x-0']"
                />
              </button>
            </template>
            <template #cell-today_stats="{ row }">
              <AccountTodayStatsCell
                :stats="upstream.todayStatsByAccountId.value[String(row.id)] ?? null"
                :loading="upstream.todayStatsLoading.value"
                :error="upstream.todayStatsError.value"
              />
            </template>
            <template #header-hourly_usage="{ column }">
              <div class="flex items-center">
                <span>{{ column.label }}</span>
                <HelpTooltip :content="t('admin.accounts.hourlyUsageHint')" width-class="w-80" />
              </div>
            </template>
            <template #cell-hourly_usage="{ row }">
              <AccountHourlyUsageCell :stats="row.hourly_usage" />
            </template>
            <template #cell-groups="{ row }">
              <AccountGroupsCell :groups="row.groups" :max-display="4" />
            </template>
            <template #header-usage="{ column }">
              <div class="flex items-center">
                <span>{{ column.label }}</span>
                <HelpTooltip :content="t('admin.accounts.usageWindowsHint')" width-class="w-72" />
              </div>
            </template>
            <template #cell-usage="{ row }">
              <div @click.stop>
                <AccountUsageCell
                  :account="row"
                  :today-stats="upstream.todayStatsByAccountId.value[String(row.id)] ?? null"
                  :today-stats-loading="upstream.todayStatsLoading.value"
                  :manual-refresh-token="upstream.usageManualRefreshToken.value"
                  :bulk-openai-quota-result="upstream.bulkOpenAIQuotaResults.get(row.id)"
                  :live-quota-result="upstream.liveOpenAIQuotaResults.get(row.id)"
                  :live-transport="upstream.liveOpenAIQuotaTransports.get(row.id)"
                  live-managed
                  :upstream-quota-result="upstream.upstreamQuotaResults.get(row.id)"
                  :now="upstream.upstreamBillingNow.value"
                  @account-updated="rowActions.handleAccountUpdated"
                  @account-error="rowActions.handleAccountError"
                />
              </div>
            </template>
            <template #cell-proxy="{ row }">
              <div class="flex flex-col gap-1">
                <div v-if="row.proxy" class="flex items-center gap-2">
                  <span class="text-sm text-gray-700 dark:text-gray-300">{{ row.proxy.name }}</span>
                  <span v-if="row.proxy.country_code" class="text-xs text-gray-500 dark:text-gray-400">
                    ({{ row.proxy.country_code }})
                  </span>
                </div>
                <span v-else class="text-sm text-gray-400 dark:text-dark-500">-</span>
                <div v-if="row.proxy && row.proxy.expires_at" class="flex items-center gap-2 text-xs">
                  <span class="text-gray-600 dark:text-gray-300">{{ formatDateTime(row.proxy.expires_at) }}</span>
                  <span :class="presentation.proxyExpiryBadge(row.proxy)">{{ presentation.proxyExpiryText(row.proxy) }}</span>
                </div>
                <div v-if="row.proxy_fallback_origin_id" class="flex items-center gap-1" @click.stop>
                  <span
                    class="inline-flex items-center rounded bg-yellow-100 px-1.5 py-0.5 text-xs font-medium text-yellow-800 dark:bg-yellow-900 dark:text-yellow-200"
                    :title="t('admin.accounts.fallbackActiveTip', { origin: row.proxy_fallback_origin_name })"
                  >
                    {{ t('admin.accounts.fallbackActive') }}
                  </span>
                  <button
                    type="button"
                    class="rounded border border-gray-300 px-1.5 py-0.5 text-xs text-gray-600 hover:bg-gray-100 dark:border-dark-600 dark:text-gray-300 dark:hover:bg-dark-700"
                    @click="rowActions.onRevertFallback(row)"
                  >
                    {{ t('admin.accounts.revertProxy') }}
                  </button>
                </div>
              </div>
            </template>
            <template #cell-rate_multiplier="{ row }">
              <span class="inline-flex items-center gap-1 font-mono text-sm text-gray-700 dark:text-gray-300">
                <span>{{ formatMultiplier(row.rate_multiplier ?? 1) }}x</span>
                <span
                  v-if="row.extra?.upstream_billing_rate_sync_enabled === true"
                  class="inline-flex cursor-help text-emerald-600 dark:text-emerald-400"
                  :aria-label="t('admin.accounts.upstreamBilling.syncedRateTooltip')"
                  :title="t('admin.accounts.upstreamBilling.syncedRateTooltip')"
                  data-testid="account-rate-sync-indicator"
                >
                  <Icon name="sync" size="xs" />
                </span>
              </span>
            </template>
            <template #header-upstream_billing_rate="{ column }">
              <div class="flex items-center gap-1">
                <span>{{ column.label }}</span>
                <span @click.stop>
                  <HelpTooltip :content="t('admin.accounts.upstreamBilling.trustWarning')" width-class="w-80" />
                </span>
              </div>
            </template>
            <template #cell-upstream_billing_rate="{ row }">
              <div @click.stop>
                <UpstreamBillingRateCell
                  :account="row"
                  :global-probe-enabled="upstream.upstreamBillingProbeGloballyEnabled.value"
                  :now="upstream.upstreamBillingNow.value"
                  :probing="upstream.probingUpstreamBilling.has(row.id)"
                  :quota-result="upstream.upstreamQuotaResults.get(row.id)"
                  :quota-error="upstream.upstreamQuotaErrors.get(row.id)"
                  :quota-loading="upstream.queryingUpstreamQuota.has(row.id)"
                  :rate-feedback="upstream.upstreamBillingFeedback.get(row.id)"
                  :quota-feedback="upstream.upstreamQuotaFeedback.get(row.id)"
                  @probe="upstream.handleProbeUpstreamBilling(row)"
                  @query-quota="upstream.handleQueryUpstreamQuota(row)"
                />
              </div>
            </template>
            <template #cell-priority="{ row }">
              <div @click.stop>
                <AccountPriorityCell :account="row" @updated="rowActions.handleAccountUpdated" />
              </div>
            </template>
            <template #header-scheduler_score="{ column }">
              <div class="flex items-center">
                <span>{{ column.label }}</span>
                <HelpTooltip :content="t('admin.accounts.schedulerScore.hint')" width-class="w-80" />
              </div>
            </template>
            <template #cell-scheduler_score="{ row }">
              <div v-if="presentation.getSchedulerScoreRows(row).length" class="flex min-w-[7rem] flex-col gap-0.5 font-mono text-[11px] leading-4">
                <div
                  v-for="score in presentation.getSchedulerScoreRows(row)"
                  :key="String(score.group_id)"
                  class="flex items-center gap-1 whitespace-nowrap text-gray-700 dark:text-gray-300"
                  :title="`${presentation.formatSchedulerScoreGroup(score)} / ${presentation.formatSchedulerScore(score.base_score)} / ${presentation.formatStickySchedulerScore(score)}`"
                >
                  <span class="max-w-[4.75rem] truncate text-gray-500 dark:text-dark-400">{{ presentation.formatSchedulerScoreGroup(score) }}</span>
                  <span class="text-gray-300 dark:text-gray-600">/</span>
                  <span>{{ presentation.formatSchedulerScore(score.base_score) }}</span>
                  <span class="text-gray-300 dark:text-gray-600">/</span>
                  <span class="text-primary-700 dark:text-primary-300">{{ presentation.formatStickySchedulerScore(score) }}</span>
                </div>
              </div>
              <span v-else class="text-sm text-gray-400 dark:text-dark-500">-</span>
            </template>
            <template #cell-last_used_at="{ value }">
              <span class="text-sm text-gray-500 dark:text-dark-400">{{ formatRelativeTime(value) }}</span>
            </template>
            <template #cell-created_at="{ value }">
              <span class="text-sm text-gray-500 dark:text-dark-400">{{ formatDateTime(value) }}</span>
            </template>
            <template #cell-expires_at="{ row, value }">
              <div class="flex flex-col items-start gap-1">
                <span class="text-sm text-gray-500 dark:text-dark-400">{{ presentation.formatExpiresAt(value) }}</span>
                <div v-if="presentation.isExpired(value) || (row.auto_pause_on_expired && value)" class="flex items-center gap-1">
                  <span
                    v-if="presentation.isExpired(value)"
                    class="inline-flex items-center rounded-md bg-amber-100 px-2 py-0.5 text-xs font-medium text-amber-700 dark:bg-amber-900/30 dark:text-amber-300"
                  >
                    {{ t('admin.accounts.expired') }}
                  </span>
                  <span
                    v-if="row.auto_pause_on_expired && value"
                    class="inline-flex items-center rounded-md bg-emerald-100 px-2 py-0.5 text-xs font-medium text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300"
                  >
                    {{ t('admin.accounts.autoPauseOnExpired') }}
                  </span>
                </div>
              </div>
            </template>
            <template #cell-actions="{ row }">
              <div class="flex items-center gap-1" @click.stop>
                <button
                  type="button"
                  class="flex flex-col items-center gap-0.5 rounded-lg p-1.5 text-gray-500 transition-colors hover:bg-gray-100 hover:text-primary-600 dark:hover:bg-dark-700 dark:hover:text-primary-400"
                  @click="rowActions.handleEdit(row)"
                >
                  <svg class="h-4 w-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="1.5"><path stroke-linecap="round" stroke-linejoin="round" d="M16.862 4.487l1.687-1.688a1.875 1.875 0 112.652 2.652L10.582 16.07a4.5 4.5 0 01-1.897 1.13L6 18l.8-2.685a4.5 4.5 0 011.13-1.897l8.932-8.931zm0 0L19.5 7.125M18 14v4.75A2.25 2.25 0 0115.75 21H5.25A2.25 2.25 0 013 18.75V8.25A2.25 2.25 0 015.25 6H10" /></svg>
                  <span class="text-xs">{{ t('common.edit') }}</span>
                </button>
                <button
                  type="button"
                  class="flex flex-col items-center gap-0.5 rounded-lg p-1.5 text-gray-500 transition-colors hover:bg-red-50 hover:text-red-600 dark:hover:bg-red-900/20 dark:hover:text-red-400"
                  @click="rowActions.handleDelete(row)"
                >
                  <svg class="h-4 w-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="1.5"><path stroke-linecap="round" stroke-linejoin="round" d="M14.74 9l-.346 9m-4.788 0L9.26 9m9.968-3.21c.342.052.682.107 1.022.166m-1.022-.165L18.16 19.673a2.25 2.25 0 01-2.244 2.077H8.084a2.25 2.25 0 01-2.244-2.077L4.772 5.79m14.456 0a48.108 48.108 0 00-3.478-.397m-12 .562c.34-.059.68-.114 1.022-.165m0 0a48.11 48.11 0 013.478-.397m7.5 0v-.916c0-1.18-.91-2.164-2.09-2.201a51.964 51.964 0 00-3.32 0c-1.18.037-2.09 1.022-2.09 2.201v.916m7.5 0a48.667 48.667 0 00-7.5 0" /></svg>
                  <span class="text-xs">{{ t('common.delete') }}</span>
                </button>
                <button
                  type="button"
                  class="flex flex-col items-center gap-0.5 rounded-lg p-1.5 text-gray-500 transition-colors hover:bg-gray-100 hover:text-gray-900 dark:hover:bg-dark-700 dark:hover:text-white"
                  @click="rowActions.openMenu(row, $event)"
                >
                  <svg class="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="1.5"><path stroke-linecap="round" stroke-linejoin="round" d="M6.75 12a.75.75 0 11-1.5 0 .75.75 0 011.5 0zM12.75 12a.75.75 0 11-1.5 0 .75.75 0 011.5 0zM18.75 12a.75.75 0 11-1.5 0 .75.75 0 011.5 0z" /></svg>
                  <span class="text-xs">{{ t('common.more') }}</span>
                </button>
              </div>
            </template>
          </DataTable>
        </div>
      </div>

      <AccountBulkActionsBar
        :selected-ids="selection.selIds.value"
        :total-results="table.pagination.total"
        :selecting-all="selection.selectingAllResults.value"
        :all-results-selected="selection.allResultsSelected.value"
        :querying-upstream-quota="bulk.bulkQueryingUpstreamQuota.value"
        :querying-openai-quota="bulk.bulkQueryingOpenAIQuota.value"
        :resetting-openai-quota="bulk.bulkResettingOpenAIQuota.value"
        :syncing-upstream-models="bulk.syncingUpstreamModels.value"
        @delete="bulk.handleBulkDelete"
        @reset-status="bulk.handleBulkResetStatus"
        @refresh-token="bulk.handleBulkRefreshToken"
        @sync-upstream-models="bulk.handleBulkSyncUpstreamModels"
        @query-upstream-quota="bulk.handleBulkQueryUpstreamQuota"
        @query-openai-quota="bulk.handleBulkQueryOpenAIQuota"
        @reset-openai-quota="bulk.handleBulkResetOpenAIQuota"
        @probe-upstream-billing="bulk.handleBulkProbeUpstreamBilling"
        @edit-selected="bulk.openBulkEditSelected"
        @edit-filtered="bulk.openBulkEditFiltered"
        @clear="selection.clearSelection"
        @select-page="selection.selectPage"
        @select-all-results="selection.handleSelectAllResults"
        @toggle-schedulable="bulk.handleBulkToggleSchedulable"
      />
    </template>

    <template #pagination>
      <div :class="{ 'pb-16': selection.selIds.value.length > 0 }">
        <Pagination
          v-if="table.pagination.total > 0"
          :page="table.pagination.page"
          :total="table.pagination.total"
          :page-size="table.pagination.page_size"
          @update:page="table.handlePageChange"
          @update:pageSize="table.handlePageSizeChange"
        />
      </div>
    </template>
  </TablePageLayout>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import TablePageLayout from '@/common/widgets/layout/TablePageLayout.vue'
import DataTable from '@/common/widgets/data/DataTable.vue'
import HelpTooltip from '@/common/widgets/feedback/HelpTooltip.vue'
import Pagination from '@/common/widgets/data/Pagination.vue'
import AccountStatusSummaryBar from '@/features/admin-accounts/presentation/widgets/AccountStatusSummaryBar.vue'
import AccountTableActions from '@/features/admin-accounts/presentation/widgets/AccountTableActions.vue'
import AccountTableFilters from '@/features/admin-accounts/presentation/widgets/AccountTableFilters.vue'
import AccountAutoRefreshMenu from '@/features/admin-accounts/presentation/widgets/AccountAutoRefreshMenu.vue'
import AccountViewSettingsPopover from '@/features/admin-accounts/presentation/widgets/AccountViewSettingsPopover.vue'
import AccountToolsMenu from '@/features/admin-accounts/presentation/widgets/AccountToolsMenu.vue'
import AccountBulkActionsBar from '@/features/admin-accounts/presentation/widgets/AccountBulkActionsBar.vue'
import AccountStatusIndicator from '@/features/admin-accounts/presentation/widgets/AccountStatusIndicator.vue'
import AccountUsageCell from '@/features/admin-accounts/presentation/widgets/AccountUsageCell.vue'
import AccountTodayStatsCell from '@/features/admin-accounts/presentation/widgets/AccountTodayStatsCell.vue'
import AccountHourlyUsageCell from '@/features/admin-accounts/presentation/widgets/AccountHourlyUsageCell.vue'
import AccountGroupsCell from '@/features/admin-accounts/presentation/widgets/AccountGroupsCell.vue'
import AccountPriorityCell from '@/features/admin-accounts/presentation/widgets/AccountPriorityCell.vue'
import AccountCapacityCell from '@/features/admin-accounts/presentation/widgets/AccountCapacityCell.vue'
import UpstreamBillingRateCell from '@/features/admin-accounts/presentation/widgets/UpstreamBillingRateCell.vue'
import PlatformTypeBadge from '@/common/widgets/icons/PlatformTypeBadge.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import { formatDateTime, formatRelativeTime } from '@/core/utils/format'
import { formatMultiplier } from '@/core/utils/formatters'
import { useAccountTableViewContext } from '@/features/admin-accounts/presentation/accountTableViewContext'
import { mediaProtocolFromCredentials } from '../seedance'
import type { Account } from '@/types'

const { t } = useI18n()
const {
  filters,
  toolbar,
  selection,
  bulk,
  table,
  presentation,
  upstream,
  rowActions
} = useAccountTableViewContext()

const toggleAutoRefreshDropdown = () => {
  toolbar.showAutoRefreshDropdown.value = !toolbar.showAutoRefreshDropdown.value
  toolbar.showAccountToolsDropdown.value = false
  toolbar.showViewSettingsPopover.value = false
}

const bindAutoRefreshRef = (instance: any) => {
  toolbar.autoRefreshDropdownRef.value = instance?.containerRef ?? null
}

const bindViewSettingsRef = (instance: any) => {
  toolbar.viewSettingsDropdownRef.value = instance?.containerRef ?? null
}

const bindToolsMenuRef = (instance: any) => {
  toolbar.accountToolsDropdownRef.value = instance?.containerRef ?? null
  toolbar.accountToolsTriggerRef.value = instance?.triggerRef ?? null
}

const bindAccountTableRef = (el: any) => {
  table.accountTableRef.value = el instanceof HTMLElement ? el : null
}

const bindDataTableRef = (instance: any) => {
  table.dataTableRef.value = instance ?? null
}

const handleRowClick = (row: Account) => {
  if (typeof window !== 'undefined' && window.getSelection()?.toString()) return
  table.openInspector(row)
}
</script>

<style scoped>
@keyframes accounts-progress-slide {
  0% {
    transform: translateX(-100%);
  }
  100% {
    transform: translateX(400%);
  }
}

.accounts-refresh-bar-indicator {
  animation: accounts-progress-slide 1.1s ease-in-out infinite;
}
</style>
