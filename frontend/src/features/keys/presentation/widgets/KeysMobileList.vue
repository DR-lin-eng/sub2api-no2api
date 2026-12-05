<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import EmptyState from '@/common/widgets/feedback/EmptyState.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import { formatDateTime } from '@/core/utils/format'
import { maskApiKey } from '@/core/utils/maskApiKey'
import type { ApiKey } from '@/types'
import type { KeysTableContext } from '../keysPageContext'
import { apiKeyStatusLabel } from '../keyLocale'
import KeyGroupBindingsSummary from './KeyGroupBindingsSummary.vue'

interface RateLimitWindowItem {
  label: string
  usage: number
  limit: number
  resetAt: string | null
}

const props = defineProps<{
  context: KeysTableContext
}>()

const { t } = useI18n()
const {
  apiKeys,
  confirmDelete,
  confirmResetRateLimitFromTable,
  copiedKeyId,
  copyToClipboard,
  editKey,
  formatResetTime,
  groupOptions,
  hasUsageStatsError,
  importToCcswitch,
  isUsageStatsLoading,
  loading,
  manageKeyGroups,
  openUseKeyModal,
  pendingUsage,
  pendingUsageAvailable,
  publicSettings,
  quotaUsedWithPending,
  selectedKeyIds,
  showCreateModal,
  toggleKeyStatus,
  updateSelectedKeyIds,
  usageCost,
} = props.context

const openMenuKeyId = ref<number | null>(null)

function isManagedWebKey(row: ApiKey): boolean {
  return Boolean(row.is_managed || !row.key || row.name?.trim().toLowerCase() === 'media studio')
}

function managedGroupNames(row: ApiKey): string[] {
  if (row.aggregated_groups && row.aggregated_groups.length > 0) {
    return [...new Set(row.aggregated_groups.map((group) => group.name).filter(Boolean))]
  }
  const single = row.group?.name || groupOptions.value.find((item) => item.value === row.group_id)?.label
  return single ? [single] : [t('keys.noGroup')]
}

const visibleKeyIds = computed(() => apiKeys.value.map((row) => row.id))
const selectedKeySet = computed(() => new Set(selectedKeyIds.value))

const allVisibleSelected = computed(
  () => visibleKeyIds.value.length > 0 && visibleKeyIds.value.every((id) => selectedKeySet.value.has(id)),
)

const someVisibleSelected = computed(
  () => !allVisibleSelected.value && visibleKeyIds.value.some((id) => selectedKeySet.value.has(id)),
)

function isRowSelected(id: number): boolean {
  return selectedKeySet.value.has(id)
}

function toggleRowSelection(id: number, checked: boolean) {
  const next = new Set<number>(selectedKeyIds.value)
  if (checked) next.add(id)
  else next.delete(id)
  updateSelectedKeyIds(Array.from(next))
}

function toggleAllVisible(checked: boolean) {
  const next = new Set<number>(selectedKeyIds.value)
  for (const id of visibleKeyIds.value) {
    if (checked) next.add(id)
    else next.delete(id)
  }
  updateSelectedKeyIds(Array.from(next))
}

function toggleMenu(keyId: number) {
  openMenuKeyId.value = openMenuKeyId.value === keyId ? null : keyId
}

function closeMenu() {
  openMenuKeyId.value = null
}

function runMenuAction(action: () => void | Promise<void>) {
  closeMenu()
  void action()
}

function handleDocumentClick() {
  if (openMenuKeyId.value !== null) {
    closeMenu()
  }
}

function handleDocumentKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape' && openMenuKeyId.value !== null) {
    closeMenu()
  }
}

onMounted(() => {
  document.addEventListener('click', handleDocumentClick)
  document.addEventListener('keydown', handleDocumentKeydown)
})

onUnmounted(() => {
  document.removeEventListener('click', handleDocumentClick)
  document.removeEventListener('keydown', handleDocumentKeydown)
})

function statusBadgeClass(status: string): string {
  if (status === 'active') return 'badge-success'
  if (status === 'quota_exhausted') return 'badge-warning'
  if (status === 'expired') return 'badge-danger'
  return 'badge-gray'
}

function progressToneClass(used: number, limit: number, normalClass: string): string {
  if (used >= limit) return 'bg-red-500'
  if (used >= limit * 0.8) return 'bg-yellow-500'
  return normalClass
}

function progressTextToneClass(used: number, limit: number): string {
  if (used >= limit) return 'text-red-500'
  if (used >= limit * 0.8) return 'text-yellow-500'
  return 'text-gray-700 dark:text-gray-300'
}

function progressWidthPercent(used: number, limit: number): string {
  if (limit <= 0) return '0%'
  return `${Math.min((used / limit) * 100, 100)}%`
}

function rateLimitWindows(row: ApiKey): RateLimitWindowItem[] {
  const candidates: RateLimitWindowItem[] = [
    { label: '5h', usage: Number(row.usage_5h ?? 0), limit: Number(row.rate_limit_5h ?? 0), resetAt: row.reset_5h_at },
    { label: '1d', usage: Number(row.usage_1d ?? 0), limit: Number(row.rate_limit_1d ?? 0), resetAt: row.reset_1d_at },
    { label: '7d', usage: Number(row.usage_7d ?? 0), limit: Number(row.rate_limit_7d ?? 0), resetAt: row.reset_7d_at },
  ]
  return candidates.filter((item) => item.limit > 0)
}

function hasAnyRateLimitUsage(row: ApiKey): boolean {
  return Number(row.usage_5h ?? 0) > 0 || Number(row.usage_1d ?? 0) > 0 || Number(row.usage_7d ?? 0) > 0
}

function isExpiredDate(value: string | null): boolean {
  return Boolean(value) && new Date(value!).getTime() < Date.now()
}
</script>

<template>
  <div data-testid="mobile-keys-list" class="w-full min-w-0 space-y-3 overflow-x-hidden">
    <div v-if="loading" data-testid="mobile-keys-loading" class="space-y-3">
      <div
        v-for="idx in 3"
        :key="idx"
        class="w-full min-w-0 animate-pulse rounded-xl border border-gray-200 bg-white p-3.5 shadow-sm dark:border-dark-700 dark:bg-dark-800"
      >
        <div class="flex items-center justify-between gap-2">
          <div class="h-4 w-32 rounded bg-gray-200 dark:bg-dark-700" />
          <div class="h-5 w-16 rounded-full bg-gray-200 dark:bg-dark-700" />
        </div>
        <div class="mt-3 h-10 w-full rounded-lg bg-gray-200 dark:bg-dark-700" />
        <div class="mt-3 flex gap-2">
          <div class="h-10 flex-1 rounded-lg bg-gray-200 dark:bg-dark-700" />
          <div class="h-10 w-24 rounded-lg bg-gray-200 dark:bg-dark-700" />
        </div>
      </div>
    </div>

    <div
      v-else-if="apiKeys.length === 0"
      data-testid="mobile-keys-empty"
      class="w-full min-w-0 rounded-xl border border-gray-200 bg-white p-6 shadow-sm dark:border-dark-700 dark:bg-dark-800"
    >
      <EmptyState
        :title="t('keys.noKeysYet')"
        :description="t('keys.createFirstKey')"
        :action-text="t('keys.createKey')"
        @action="showCreateModal = true"
      />
    </div>

    <template v-else>
      <div class="flex items-center justify-between px-1">
        <label class="inline-flex min-h-[32px] cursor-pointer items-center gap-2 text-xs font-medium text-gray-600 dark:text-gray-300">
          <input
            type="checkbox"
            class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500 dark:border-dark-600 dark:bg-dark-800"
            :checked="allVisibleSelected"
            :indeterminate="someVisibleSelected"
            data-testid="mobile-keys-select-all"
            @change="toggleAllVisible(($event.target as HTMLInputElement).checked)"
          />
          <span>{{ t('common.selectAll') }}</span>
        </label>
        <span class="text-xs text-gray-400 dark:text-gray-500">
          {{ apiKeys.length }}
        </span>
      </div>

      <article
        v-for="row in apiKeys"
        :key="row.id"
        data-testid="mobile-key-card"
        :class="[
          'w-full min-w-0 rounded-xl border bg-white p-3.5 shadow-sm transition-colors dark:bg-dark-800',
          isRowSelected(row.id)
            ? 'border-primary-300 bg-primary-50/40 dark:border-primary-700 dark:bg-primary-900/10'
            : 'border-gray-200 dark:border-dark-700'
        ]"
      >
        <!-- Top Bar -->
        <header class="flex min-w-0 items-center justify-between gap-2">
          <div class="flex min-w-0 flex-1 items-center gap-2">
            <label class="inline-flex min-h-[32px] min-w-[32px] shrink-0 cursor-pointer items-center justify-center -ml-1">
              <input
                type="checkbox"
                class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500 dark:border-dark-600 dark:bg-dark-800"
                :checked="isRowSelected(row.id)"
                :aria-label="t('keys.bulkEdit.selectKey', { name: row.name })"
                data-testid="mobile-key-checkbox"
                @change="toggleRowSelection(row.id, ($event.target as HTMLInputElement).checked)"
              />
            </label>
            <h3 class="min-w-0 truncate text-sm font-semibold text-gray-900 dark:text-white">
              {{ row.name }}
            </h3>
            <span
              v-if="isManagedWebKey(row)"
              class="shrink-0 rounded-full bg-primary-500/10 px-2 py-0.5 text-[10px] font-medium text-primary-700 dark:bg-primary-500/15 dark:text-primary-300"
            >
              {{ t('keys.webQuotaTag') }}
            </span>
          </div>

          <div class="flex shrink-0 items-center gap-1.5">
            <span :class="['badge', statusBadgeClass(row.status)]">
              {{ apiKeyStatusLabel(t, row.status) }}
            </span>

            <div v-if="!isManagedWebKey(row)" class="relative shrink-0" @click.stop>
              <button
                type="button"
                class="inline-flex h-8 w-8 items-center justify-center rounded-lg text-gray-500 transition-colors hover:bg-gray-100 hover:text-gray-700 dark:text-gray-400 dark:hover:bg-dark-700 dark:hover:text-gray-200"
                :aria-label="t('common.more')"
                :aria-expanded="openMenuKeyId === row.id"
                data-testid="mobile-key-more"
                @click="toggleMenu(row.id)"
              >
                <Icon name="more" size="sm" class="rotate-90" />
              </button>

              <div
                v-if="openMenuKeyId === row.id"
                role="menu"
                data-testid="mobile-key-menu"
                class="absolute right-0 top-full z-30 mt-1 w-48 rounded-xl border border-gray-200 bg-white py-1 shadow-lg dark:border-dark-600 dark:bg-dark-800"
              >
                <button
                  v-if="!publicSettings?.hide_ccs_import_button"
                  type="button"
                  role="menuitem"
                  data-testid="mobile-key-action-ccs"
                  class="flex min-h-[40px] w-full items-center gap-2.5 px-3.5 py-2 text-left text-sm text-gray-700 transition-colors hover:bg-gray-50 dark:text-gray-200 dark:hover:bg-dark-700"
                  @click="runMenuAction(() => importToCcswitch(row))"
                >
                  <Icon name="upload" size="sm" class="text-blue-500" />
                  <span class="truncate">{{ t('keys.importToCcSwitch') }}</span>
                </button>
                <button
                  type="button"
                  role="menuitem"
                  data-testid="mobile-key-action-edit"
                  class="flex min-h-[40px] w-full items-center gap-2.5 px-3.5 py-2 text-left text-sm text-gray-700 transition-colors hover:bg-gray-50 dark:text-gray-200 dark:hover:bg-dark-700"
                  @click="runMenuAction(() => editKey(row))"
                >
                  <Icon name="edit" size="sm" class="text-gray-500 dark:text-gray-400" />
                  <span class="truncate">{{ t('common.edit') }}</span>
                </button>
                <button
                  type="button"
                  role="menuitem"
                  data-testid="mobile-key-action-toggle"
                  class="flex min-h-[40px] w-full items-center gap-2.5 px-3.5 py-2 text-left text-sm text-gray-700 transition-colors hover:bg-gray-50 dark:text-gray-200 dark:hover:bg-dark-700"
                  @click="runMenuAction(() => toggleKeyStatus(row))"
                >
                  <Icon
                    :name="row.status === 'active' ? 'ban' : 'checkCircle'"
                    size="sm"
                    :class="row.status === 'active' ? 'text-yellow-500' : 'text-emerald-500'"
                  />
                  <span class="truncate">{{ row.status === 'active' ? t('keys.disable') : t('keys.enable') }}</span>
                </button>
                <button
                  type="button"
                  role="menuitem"
                  data-testid="mobile-key-action-delete"
                  class="flex min-h-[40px] w-full items-center gap-2.5 px-3.5 py-2 text-left text-sm text-red-600 transition-colors hover:bg-red-50 dark:text-red-400 dark:hover:bg-red-900/20"
                  @click="runMenuAction(() => confirmDelete(row))"
                >
                  <Icon name="trash" size="sm" />
                  <span class="truncate">{{ t('common.delete') }}</span>
                </button>
              </div>
            </div>
          </div>
        </header>

        <!-- Group Routing & IP Restriction Row -->
        <div class="mt-2.5 min-w-0 space-y-2">
          <div
            v-if="isManagedWebKey(row)"
            data-testid="mobile-managed-web-groups"
            class="flex flex-wrap items-center gap-1.5"
          >
            <span
              v-for="groupName in managedGroupNames(row)"
              :key="groupName"
              class="inline-flex max-w-full items-center truncate rounded-md border border-gray-200 bg-gray-50 px-2 py-0.5 text-xs font-medium text-gray-700 dark:border-dark-600 dark:bg-dark-900 dark:text-gray-300"
            >
              {{ groupName }}
            </span>
            <span class="inline-flex items-center gap-1 text-[11px] text-gray-500 dark:text-gray-400">
              <Icon name="shield" size="xs" class="text-primary-500" />
              {{ t('keys.webManagedReadonly') }}
            </span>
          </div>

          <KeyGroupBindingsSummary
            v-else
            compact
            :api-key="row"
            :group-options="groupOptions"
            @manage="manageKeyGroups(row)"
          />

          <div
            v-if="(row.ip_whitelist?.length ?? 0) > 0 || (row.ip_blacklist?.length ?? 0) > 0"
            class="inline-flex items-center gap-1 rounded-md bg-blue-50 px-2 py-0.5 text-[11px] font-medium text-blue-700 dark:bg-blue-900/25 dark:text-blue-300"
          >
            <Icon name="shield" size="xs" />
            <span>{{ t('keys.ipRestrictionEnabled') }}</span>
          </div>
        </div>

        <!-- Core Thumb Action Bar -->
        <div class="mt-3">
          <div
            v-if="isManagedWebKey(row)"
            data-testid="mobile-managed-web-key-badge"
            class="inline-flex items-center gap-1.5 rounded-full border border-primary-200 bg-primary-50/70 px-3 py-1.5 text-xs font-medium text-primary-700 dark:border-primary-500/30 dark:bg-primary-500/10 dark:text-primary-300"
          >
            <Icon name="lock" size="xs" />
            <span>{{ t('keys.managedWebSession') }}</span>
          </div>

          <div v-else class="flex min-w-0 items-center gap-2">
            <button
              type="button"
              data-testid="mobile-key-copy"
              :title="copiedKeyId === row.id ? t('keys.copied') : t('keys.copyToClipboard')"
              :class="[
                'flex min-h-[40px] min-w-0 flex-1 items-center justify-between gap-2 rounded-lg border px-3 py-2 text-left transition-colors',
                copiedKeyId === row.id
                  ? 'border-emerald-400 bg-emerald-50 text-emerald-700 dark:border-emerald-500/60 dark:bg-emerald-900/25 dark:text-emerald-300'
                  : 'border-gray-200 bg-gray-50 text-gray-700 hover:bg-gray-100 dark:border-dark-600 dark:bg-dark-900/60 dark:text-gray-200 dark:hover:bg-dark-700'
              ]"
              @click="copyToClipboard(row.key, row.id)"
            >
              <template v-if="copiedKeyId === row.id">
                <span class="inline-flex items-center gap-1.5 text-xs font-medium">
                  <Icon name="check" size="sm" :stroke-width="2" />
                  {{ t('keys.copied') }}
                </span>
              </template>
              <template v-else>
                <code class="min-w-0 truncate font-mono text-xs">{{ maskApiKey(row.key) }}</code>
                <Icon name="clipboard" size="sm" class="shrink-0 text-gray-400 dark:text-gray-500" />
              </template>
            </button>

            <button
              type="button"
              data-testid="mobile-key-use"
              class="btn btn-primary min-h-[40px] shrink-0 px-3.5 text-xs"
              @click="openUseKeyModal(row)"
            >
              <Icon name="terminal" size="sm" />
              <span>{{ t('keys.useKey') }}</span>
            </button>
          </div>
        </div>

        <!-- Usage & Rate Limits Area -->
        <div class="mt-3 space-y-2 border-t border-gray-100 pt-2.5 text-xs dark:border-dark-700">
          <div class="flex min-w-0 flex-wrap items-center justify-between gap-x-3 gap-y-1">
            <div data-testid="mobile-key-usage" class="min-w-0">
              <span v-if="isUsageStatsLoading(row.id)" class="text-gray-400 dark:text-dark-400">
                {{ t('common.loading') }}
              </span>
              <span v-else-if="hasUsageStatsError(row.id)" class="font-medium text-red-500">
                {{ t('keys.usageLoadFailed') }}
              </span>
              <div v-else class="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-gray-600 dark:text-gray-300">
                <span>
                  <span class="text-gray-500 dark:text-gray-400">{{ t('keys.today') }}</span>
                  <span class="ml-1 font-medium tabular-nums text-gray-900 dark:text-white">
                    ${{ usageCost(row.id, 'today_actual_cost').toFixed(4) }}
                  </span>
                </span>
                <span class="text-gray-300 dark:text-dark-600">·</span>
                <span>
                  <span class="text-gray-500 dark:text-gray-400">{{ t('keys.total') }}</span>
                  <span class="ml-1 font-medium tabular-nums text-gray-900 dark:text-white">
                    ${{ usageCost(row.id, 'total_actual_cost').toFixed(4) }}
                  </span>
                </span>
                <span
                  v-if="pendingUsage(row.id) > 0"
                  class="text-[11px] font-medium text-orange-600 dark:text-orange-300"
                >
                  ({{ t('keys.pendingSettlement') }} ${{ pendingUsage(row.id).toFixed(4) }})
                </span>
                <span
                  v-else-if="!pendingUsageAvailable"
                  class="text-[11px] text-amber-600 dark:text-amber-300"
                >
                  {{ t('keys.pendingUsageUnavailable') }}
                </span>
              </div>
            </div>

            <span
              :class="[
                'shrink-0 text-[11px] tabular-nums',
                isExpiredDate(row.expires_at)
                  ? 'font-medium text-red-500 dark:text-red-400'
                  : 'text-gray-500 dark:text-gray-400'
              ]"
            >
              {{ row.expires_at ? formatDateTime(row.expires_at) : t('keys.noExpiration') }}
            </span>
          </div>

          <!-- Conditional Total Quota Progress Bar -->
          <div v-if="row.quota > 0" data-testid="mobile-key-quota" class="space-y-1">
            <div class="flex items-center justify-between gap-2">
              <span class="text-gray-500 dark:text-gray-400">{{ t('keys.quota') }}</span>
              <span :class="['font-medium tabular-nums', progressTextToneClass(quotaUsedWithPending(row), row.quota)]">
                ${{ quotaUsedWithPending(row).toFixed(2) }} / ${{ row.quota.toFixed(2) }}
              </span>
            </div>
            <div class="h-1.5 w-full overflow-hidden rounded-full bg-gray-200 dark:bg-dark-600">
              <div
                :class="['h-full rounded-full transition-all', progressToneClass(quotaUsedWithPending(row), row.quota, 'bg-primary-500')]"
                :style="{ width: progressWidthPercent(quotaUsedWithPending(row), row.quota) }"
              />
            </div>
          </div>

          <!-- Conditional Rate Limit Progress Bars -->
          <div v-if="rateLimitWindows(row).length > 0" data-testid="mobile-key-rate-limits" class="space-y-1.5">
            <div v-for="win in rateLimitWindows(row)" :key="win.label" class="space-y-1">
              <div class="flex items-center justify-between gap-2">
                <span class="text-gray-500 dark:text-gray-400">{{ win.label }}</span>
                <span :class="['font-medium tabular-nums', progressTextToneClass(win.usage, win.limit)]">
                  ${{ win.usage.toFixed(2) }}/${{ win.limit.toFixed(2) }}
                </span>
              </div>
              <div class="h-1 w-full overflow-hidden rounded-full bg-gray-200 dark:bg-dark-600">
                <div
                  :class="['h-full rounded-full transition-all', progressToneClass(win.usage, win.limit, 'bg-emerald-500')]"
                  :style="{ width: progressWidthPercent(win.usage, win.limit) }"
                />
              </div>
              <div
                v-if="win.resetAt && formatResetTime(win.resetAt)"
                class="text-[10px] tabular-nums text-gray-400 dark:text-gray-500"
              >
                ⟳ {{ formatResetTime(win.resetAt) }}
              </div>
            </div>

            <div v-if="hasAnyRateLimitUsage(row)" class="pt-0.5">
              <button
                type="button"
                data-testid="mobile-key-reset-rate-limit"
                class="inline-flex min-h-[32px] items-center gap-1 rounded-md px-2 py-1 text-xs font-medium text-gray-600 transition-colors hover:bg-gray-100 hover:text-primary-600 dark:text-gray-300 dark:hover:bg-dark-700 dark:hover:text-primary-400"
                :title="t('keys.resetRateLimitUsage')"
                @click.stop="confirmResetRateLimitFromTable(row)"
              >
                <Icon name="refresh" size="xs" />
                <span>{{ t('keys.resetUsage') }}</span>
              </button>
            </div>
          </div>
        </div>
      </article>
    </template>
  </div>
</template>
