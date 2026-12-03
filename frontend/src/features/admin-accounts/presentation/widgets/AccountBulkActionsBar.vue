<template>
  <Transition name="bulk-dock">
    <div
      v-if="selectedIds.length > 0"
      ref="dockRef"
      data-test="account-bulk-actions-dock"
      class="fixed bottom-4 left-1/2 z-40 w-[calc(100vw-1.5rem)] max-w-4xl -translate-x-1/2 rounded-2xl border border-slate-700/80 bg-slate-900/95 px-3.5 py-2.5 text-white shadow-2xl backdrop-blur-md dark:border-dark-600 dark:bg-dark-950/95"
      role="region"
      :aria-label="t('admin.accounts.bulkActions.selected', { count: selectedIds.length })"
    >
      <div class="flex flex-wrap items-center justify-between gap-2.5">
        <!-- Selection Summary & Quick Scope -->
        <div class="flex flex-wrap items-center gap-2 text-xs">
          <span
            data-test="bulk-selected-count"
            class="inline-flex items-center gap-1.5 rounded-full bg-primary-500/20 px-2.5 py-1 font-semibold text-primary-300 ring-1 ring-primary-400/30"
          >
            {{
              allResultsSelected
                ? t('admin.accounts.bulkActions.selectedAll', { count: selectedIds.length })
                : t('admin.accounts.bulkActions.selected', { count: selectedIds.length })
            }}
          </span>

          <button
            type="button"
            data-test="bulk-select-page"
            class="font-medium text-slate-300 transition-colors hover:text-white"
            @click="$emit('select-page')"
          >
            {{ t('admin.accounts.bulkActions.selectCurrentPage') }}
          </button>

          <template v-if="!allResultsSelected && totalResults > selectedIds.length">
            <span class="text-slate-600">•</span>
            <button
              type="button"
              data-test="bulk-select-all-results"
              :disabled="selectingAll"
              class="font-medium text-primary-300 transition-colors hover:text-primary-200 disabled:cursor-not-allowed disabled:opacity-60"
              @click="$emit('select-all-results')"
            >
              {{
                selectingAll
                  ? t('admin.accounts.bulkActions.selectingAll')
                  : t('admin.accounts.bulkActions.selectAllResults', { count: totalResults })
              }}
            </button>
          </template>

          <span class="text-slate-600">•</span>
          <button
            type="button"
            data-test="bulk-clear-selection"
            class="font-medium text-slate-400 transition-colors hover:text-white"
            @click="$emit('clear')"
          >
            {{ t('admin.accounts.bulkActions.clear') }}
          </button>
        </div>

        <!-- 5 Grouped Bulk Actions -->
        <div class="flex flex-wrap items-center gap-1.5">
          <!-- 1. Bulk Edit -->
          <button
            type="button"
            data-test="bulk-action-edit"
            class="inline-flex items-center gap-1.5 rounded-lg bg-primary-600 px-3 py-1.5 text-xs font-medium text-white shadow-sm transition-colors hover:bg-primary-500"
            @click="runAndClose(() => $emit('edit-selected'))"
          >
            <Icon name="edit" size="xs" />
            <span>{{ t('admin.accounts.bulkActions.edit') }}</span>
          </button>

          <!-- 2. Schedule Group -->
          <div class="relative">
            <button
              type="button"
              data-test="bulk-group-schedule"
              :aria-expanded="openGroup === 'schedule'"
              class="dock-group-btn"
              @click.stop="toggleGroup('schedule')"
            >
              <span>{{ t('admin.accounts.bulkActions.groupSchedule') }}</span>
              <Icon name="chevronDown" size="xs" :class="['transition-transform', openGroup === 'schedule' ? 'rotate-180' : '']" />
            </button>
            <div
              v-if="openGroup === 'schedule'"
              data-test="bulk-menu-schedule"
              class="dock-dropup-menu right-0 w-48"
              @click.stop
            >
              <button
                type="button"
                data-test="bulk-action-enable-scheduling"
                class="dock-menu-item text-emerald-300 hover:bg-emerald-500/15"
                @click="runAndClose(() => $emit('toggle-schedulable', true))"
              >
                <span class="h-2 w-2 rounded-full bg-emerald-400" />
                <span>{{ t('admin.accounts.bulkActions.enableScheduling') }}</span>
              </button>
              <button
                type="button"
                data-test="bulk-action-disable-scheduling"
                class="dock-menu-item text-amber-300 hover:bg-amber-500/15"
                @click="runAndClose(() => $emit('toggle-schedulable', false))"
              >
                <span class="h-2 w-2 rounded-full bg-amber-400" />
                <span>{{ t('admin.accounts.bulkActions.disableScheduling') }}</span>
              </button>
              <div class="my-1 border-t border-slate-700/80" />
              <button
                type="button"
                data-test="bulk-action-reset-status"
                class="dock-menu-item text-slate-200 hover:bg-slate-700/70"
                @click="runAndClose(() => $emit('reset-status'))"
              >
                <Icon name="refresh" size="xs" class="text-slate-400" />
                <span>{{ t('admin.accounts.bulkActions.resetStatus') }}</span>
              </button>
            </div>
          </div>

          <!-- 3. Quota & Probe Group -->
          <div class="relative">
            <button
              type="button"
              data-test="bulk-group-quota"
              :aria-expanded="openGroup === 'quota'"
              class="dock-group-btn"
              @click.stop="toggleGroup('quota')"
            >
              <Icon
                v-if="queryingUpstreamQuota || queryingOpenaiQuota || resettingOpenaiQuota"
                name="refresh"
                size="xs"
                class="animate-spin text-primary-300"
              />
              <span>{{ t('admin.accounts.bulkActions.groupQuotaProbe') }}</span>
              <Icon name="chevronDown" size="xs" :class="['transition-transform', openGroup === 'quota' ? 'rotate-180' : '']" />
            </button>
            <div
              v-if="openGroup === 'quota'"
              data-test="bulk-menu-quota"
              class="dock-dropup-menu right-0 w-56"
              @click.stop
            >
              <button
                type="button"
                data-test="bulk-action-query-upstream-quota"
                :disabled="queryingUpstreamQuota"
                class="dock-menu-item text-slate-200 hover:bg-slate-700/70 disabled:cursor-not-allowed disabled:opacity-50"
                @click="runAndClose(() => $emit('query-upstream-quota'))"
              >
                <span>{{ t('admin.accounts.bulkActions.queryUpstreamQuota') }}</span>
              </button>
              <button
                type="button"
                data-test="bulk-action-query-openai-quota"
                :disabled="queryingOpenaiQuota"
                class="dock-menu-item text-slate-200 hover:bg-slate-700/70 disabled:cursor-not-allowed disabled:opacity-50"
                @click="runAndClose(() => $emit('query-openai-quota'))"
              >
                <span>{{ t('admin.accounts.bulkActions.queryOpenAIQuota') }}</span>
              </button>
              <button
                type="button"
                data-test="bulk-action-probe-upstream-billing"
                class="dock-menu-item text-slate-200 hover:bg-slate-700/70"
                @click="runAndClose(() => $emit('probe-upstream-billing'))"
              >
                <span>{{ t('admin.accounts.bulkActions.probeUpstreamBilling') }}</span>
              </button>
              <div class="my-1 border-t border-slate-700/80" />
              <button
                type="button"
                data-test="bulk-action-reset-openai-quota"
                :disabled="resettingOpenaiQuota"
                class="dock-menu-item text-amber-300 hover:bg-amber-500/15 disabled:cursor-not-allowed disabled:opacity-50"
                @click="runAndClose(() => $emit('reset-openai-quota'))"
              >
                <span>
                  {{ t(resettingOpenaiQuota ? 'admin.accounts.bulkActions.resetOpenAIQuotaRunning' : 'admin.accounts.bulkActions.resetOpenAIQuota') }}
                </span>
              </button>
            </div>
          </div>

          <!-- 4. Sync & Refresh Group -->
          <div class="relative">
            <button
              type="button"
              data-test="bulk-group-sync"
              :aria-expanded="openGroup === 'sync'"
              class="dock-group-btn"
              @click.stop="toggleGroup('sync')"
            >
              <Icon
                v-if="syncingUpstreamModels"
                name="refresh"
                size="xs"
                class="animate-spin text-primary-300"
              />
              <span>{{ t('admin.accounts.bulkActions.groupSyncRefresh') }}</span>
              <Icon name="chevronDown" size="xs" :class="['transition-transform', openGroup === 'sync' ? 'rotate-180' : '']" />
            </button>
            <div
              v-if="openGroup === 'sync'"
              data-test="bulk-menu-sync"
              class="dock-dropup-menu right-0 w-48"
              @click.stop
            >
              <button
                type="button"
                data-test="bulk-action-refresh-token"
                class="dock-menu-item text-slate-200 hover:bg-slate-700/70"
                @click="runAndClose(() => $emit('refresh-token'))"
              >
                <span>{{ t('admin.accounts.bulkActions.refreshToken') }}</span>
              </button>
              <button
                type="button"
                data-test="bulk-action-sync-upstream-models"
                :disabled="syncingUpstreamModels"
                class="dock-menu-item text-slate-200 hover:bg-slate-700/70 disabled:cursor-not-allowed disabled:opacity-50"
                @click="runAndClose(() => $emit('sync-upstream-models'))"
              >
                <span>
                  {{ t(syncingUpstreamModels ? 'admin.accounts.bulkActions.modelSyncRunning' : 'admin.accounts.bulkActions.syncUpstreamModels') }}
                </span>
              </button>
            </div>
          </div>

          <!-- 5. Delete -->
          <button
            type="button"
            data-test="bulk-action-delete"
            class="inline-flex items-center gap-1 rounded-lg bg-rose-600/90 px-3 py-1.5 text-xs font-medium text-white transition-colors hover:bg-rose-500"
            @click="runAndClose(() => $emit('delete'))"
          >
            <Icon name="trash" size="xs" />
            <span>{{ t('admin.accounts.bulkActions.delete') }}</span>
          </button>
        </div>
      </div>
    </div>
  </Transition>
</template>

<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'

type BulkActionGroup = 'schedule' | 'quota' | 'sync'

const props = withDefaults(defineProps<{
  selectedIds: number[]
  totalResults?: number
  selectingAll?: boolean
  allResultsSelected?: boolean
  queryingUpstreamQuota?: boolean
  queryingOpenaiQuota?: boolean
  resettingOpenaiQuota?: boolean
  syncingUpstreamModels?: boolean
}>(), {
  totalResults: 0,
  selectingAll: false,
  allResultsSelected: false,
  queryingUpstreamQuota: false,
  queryingOpenaiQuota: false,
  resettingOpenaiQuota: false,
  syncingUpstreamModels: false
})

defineEmits([
  'delete',
  'edit-selected',
  'edit-filtered',
  'clear',
  'select-page',
  'select-all-results',
  'toggle-schedulable',
  'reset-status',
  'refresh-token',
  'sync-upstream-models',
  'query-upstream-quota',
  'query-openai-quota',
  'reset-openai-quota',
  'probe-upstream-billing'
])

const { t } = useI18n()
const dockRef = ref<HTMLElement | null>(null)
const openGroup = ref<BulkActionGroup | null>(null)

const toggleGroup = (group: BulkActionGroup) => {
  openGroup.value = openGroup.value === group ? null : group
}

const runAndClose = (action: () => void) => {
  openGroup.value = null
  action()
}

const handleDocumentClick = (event: MouseEvent) => {
  if (!openGroup.value) return
  const target = event.target as Node | null
  if (dockRef.value && target && dockRef.value.contains(target)) return
  openGroup.value = null
}

const handleKeydown = (event: KeyboardEvent) => {
  if (event.key === 'Escape' && openGroup.value) {
    openGroup.value = null
  }
}

watch(
  () => props.selectedIds.length,
  (count) => {
    if (count === 0) openGroup.value = null
  }
)

onMounted(() => {
  document.addEventListener('click', handleDocumentClick)
  document.addEventListener('keydown', handleKeydown)
})

onUnmounted(() => {
  document.removeEventListener('click', handleDocumentClick)
  document.removeEventListener('keydown', handleKeydown)
})
</script>

<style scoped>
.dock-group-btn {
  @apply inline-flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-800/90 px-2.5 py-1.5 text-xs font-medium text-slate-100 transition-colors hover:border-slate-600 hover:bg-slate-700;
}

.dock-dropup-menu {
  @apply absolute bottom-full z-50 mb-2 overflow-hidden rounded-xl border border-slate-700 bg-slate-900 p-1.5 shadow-2xl;
}

.dock-menu-item {
  @apply flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-left text-xs font-medium transition-colors;
}

.bulk-dock-enter-active,
.bulk-dock-leave-active {
  transition: opacity 150ms ease, transform 150ms ease;
}

.bulk-dock-enter-from,
.bulk-dock-leave-to {
  opacity: 0;
  transform: translate(-50%, 16px);
}
</style>
