<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Column } from '@/common/types/uiTypes'
import type { ProxySelectOption } from '../proxyPageContext'
import Select from '@/common/widgets/forms/Select.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import { getFloatingPanelPosition } from '@/core/utils/floatingPanel'

interface Props {
  searchQuery: string
  protocol: string
  status: string
  protocolOptions: ProxySelectOption[]
  statusOptions: ProxySelectOption[]
  loading: boolean
  batchTesting: boolean
  batchQualityChecking: boolean
  autoAssignmentLoading: boolean
  autoAssignmentEnabled: boolean
  selectedCount: number
  toggleableColumns: Column[]
  isColumnVisible: (key: string) => boolean
}

defineProps<Props>()

const emit = defineEmits<{
  (e: 'update:searchQuery', value: string): void
  (e: 'update:protocol', value: string): void
  (e: 'update:status', value: string): void
  (e: 'search'): void
  (e: 'filterChange'): void
  (e: 'refresh'): void
  (e: 'openAutoAssignment'): void
  (e: 'batchTest'): void
  (e: 'batchQualityCheck'): void
  (e: 'batchDelete'): void
  (e: 'openImport'): void
  (e: 'openExport'): void
  (e: 'openCreate'): void
  (e: 'clearSelection'): void
  (e: 'toggleColumn', key: string): void
}>()

const { t } = useI18n()

const showMoreMenu = ref(false)
const moreTriggerRef = ref<HTMLElement | null>(null)
const moreMenuRef = ref<HTMLElement | null>(null)
const moreMenuPos = reactive({
  top: null as number | null,
  bottom: null as number | null,
  left: 0,
  width: 248,
  maxHeight: 440,
})

const moreMenuStyle = computed(() => ({
  top: moreMenuPos.top !== null ? `${moreMenuPos.top}px` : undefined,
  bottom: moreMenuPos.bottom !== null ? `${moreMenuPos.bottom}px` : undefined,
  left: `${moreMenuPos.left}px`,
  width: `${moreMenuPos.width}px`,
}))

const updateMoreMenuPosition = () => {
  const rect = moreTriggerRef.value?.getBoundingClientRect()
  if (!rect) return
  const pos = getFloatingPanelPosition(rect, window.innerWidth, window.innerHeight, {
    maxWidth: 256,
    maxHeightRatio: 0.72,
    minComfortableHeight: 280,
  })
  moreMenuPos.top = pos.top
  moreMenuPos.bottom = pos.bottom
  moreMenuPos.left = pos.left
  moreMenuPos.width = pos.width
  moreMenuPos.maxHeight = pos.maxHeight
}

const toggleMoreMenu = () => {
  if (showMoreMenu.value) {
    showMoreMenu.value = false
    return
  }
  updateMoreMenuPosition()
  showMoreMenu.value = true
}

const closeMoreMenu = () => {
  showMoreMenu.value = false
}

const runMenuAction = (fn: () => void) => {
  closeMoreMenu()
  fn()
}

const onDocumentClick = (event: MouseEvent) => {
  if (!showMoreMenu.value) return
  const target = event.target as Node | null
  if (!target) return
  if (moreTriggerRef.value?.contains(target) || moreMenuRef.value?.contains(target)) return
  closeMoreMenu()
}

const onKeydown = (event: KeyboardEvent) => {
  if (event.key === 'Escape' && showMoreMenu.value) {
    closeMoreMenu()
  }
}

const onSearchInput = (event: Event) => {
  const value = (event.target as HTMLInputElement).value
  emit('update:searchQuery', value)
  emit('search')
}

const onProtocolChange = (value: string | number | boolean | null) => {
  emit('update:protocol', String(value ?? ''))
  emit('filterChange')
}

const onStatusChange = (value: string | number | boolean | null) => {
  emit('update:status', String(value ?? ''))
  emit('filterChange')
}

onMounted(() => {
  document.addEventListener('click', onDocumentClick)
  document.addEventListener('keydown', onKeydown)
})

onUnmounted(() => {
  document.removeEventListener('click', onDocumentClick)
  document.removeEventListener('keydown', onKeydown)
})
</script>

<template>
  <div class="space-y-3">
    <!-- Row 1: Filters (left) + Compact Actions (right), never squeezing each other -->
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div class="flex flex-wrap items-center gap-2.5">
        <div class="relative w-full sm:w-56">
          <Icon
            name="search"
            size="md"
            class="absolute left-3 top-1/2 -translate-y-1/2 text-gray-400 dark:text-gray-500"
          />
          <input
            :value="searchQuery"
            type="text"
            :placeholder="t('admin.proxies.searchProxies')"
            class="input pl-10"
            @input="onSearchInput"
          />
        </div>
        <Select
          :model-value="protocol"
          :options="protocolOptions"
          :placeholder="t('admin.proxies.allProtocols')"
          class="w-32"
          @update:model-value="onProtocolChange"
        />
        <Select
          :model-value="status"
          :options="statusOptions"
          :placeholder="t('admin.proxies.allStatus')"
          class="w-32"
          @update:model-value="onStatusChange"
        />
      </div>

      <div class="ml-auto flex flex-shrink-0 flex-wrap items-center justify-end gap-2">
        <button
          type="button"
          :disabled="loading"
          class="btn btn-secondary px-2.5"
          :title="t('common.refresh')"
          @click="emit('refresh')"
        >
          <Icon name="refresh" size="md" :class="loading ? 'animate-spin' : ''" />
        </button>

        <button
          ref="moreTriggerRef"
          type="button"
          class="btn btn-secondary relative inline-flex items-center gap-1.5"
          :title="t('admin.proxies.moreActions')"
          :aria-expanded="showMoreMenu"
          @click.stop="toggleMoreMenu"
        >
          <Icon name="more" size="sm" />
          <span>{{ t('admin.proxies.moreActions') }}</span>
          <span
            v-if="autoAssignmentEnabled"
            class="h-2 w-2 rounded-full bg-emerald-500"
            :title="t('admin.proxies.autoAssignment.active')"
          />
          <Icon name="chevronDown" size="xs" />
        </button>

        <button type="button" class="btn btn-primary" @click="emit('openCreate')">
          <Icon name="plus" size="md" class="mr-1.5" />
          {{ t('admin.proxies.createProxy') }}
        </button>
      </div>
    </div>

    <!-- Row 2: Contextual Bulk Selection Bar (only visible when rows are selected) -->
    <div
      v-if="selectedCount > 0"
      class="flex flex-wrap items-center justify-between gap-2.5 rounded-xl border border-primary-200 bg-primary-50/75 px-3.5 py-2 dark:border-primary-800/60 dark:bg-primary-900/20"
    >
      <div class="flex items-center gap-3 text-sm">
        <span class="font-semibold text-primary-700 dark:text-primary-300">
          {{ t('admin.proxies.selectedCount', { count: selectedCount }) }}
        </span>
        <button
          type="button"
          class="text-xs font-medium text-gray-500 underline-offset-2 hover:text-gray-700 hover:underline dark:text-gray-400 dark:hover:text-gray-200"
          @click="emit('clearSelection')"
        >
          {{ t('admin.proxies.clearSelection') }}
        </button>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <button
          type="button"
          :disabled="batchTesting || loading"
          class="btn btn-secondary btn-sm inline-flex items-center gap-1.5"
          @click="emit('batchTest')"
        >
          <Icon name="play" size="sm" />
          <span>{{ t('admin.proxies.testConnection') }}</span>
        </button>
        <button
          type="button"
          :disabled="batchQualityChecking || loading"
          class="btn btn-secondary btn-sm inline-flex items-center gap-1.5"
          @click="emit('batchQualityCheck')"
        >
          <Icon name="shield" size="sm" :class="batchQualityChecking ? 'animate-pulse' : ''" />
          <span>{{ t('admin.proxies.batchQualityCheck') }}</span>
        </button>
        <button
          type="button"
          class="btn btn-secondary btn-sm inline-flex items-center gap-1.5"
          @click="emit('openExport')"
        >
          <Icon name="download" size="sm" />
          <span>{{ t('admin.proxies.dataExportSelected') }}</span>
        </button>
        <button
          type="button"
          class="btn btn-danger btn-sm inline-flex items-center gap-1.5"
          @click="emit('batchDelete')"
        >
          <Icon name="trash" size="sm" />
          <span>{{ t('admin.proxies.batchDeleteAction') }}</span>
        </button>
      </div>
    </div>

    <!-- More Actions Popover (Teleported to avoid clipping) -->
    <Teleport to="body">
      <div
        v-if="showMoreMenu"
        ref="moreMenuRef"
        class="fixed z-[9999] origin-top-right overflow-hidden rounded-xl border border-gray-200 bg-white shadow-xl dark:border-dark-600 dark:bg-dark-800"
        :style="moreMenuStyle"
        @click.stop
      >
        <div class="overflow-y-auto p-2" :style="{ maxHeight: `${moreMenuPos.maxHeight}px` }">
          <div class="px-2 py-1.5 text-[11px] font-semibold uppercase tracking-wide text-gray-400 dark:text-gray-500">
            {{ t('admin.proxies.menuGroupHealth') }}
          </div>
          <button
            type="button"
            :disabled="batchTesting || loading"
            class="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-sm text-gray-700 transition-colors hover:bg-gray-100 disabled:opacity-50 dark:text-gray-200 dark:hover:bg-dark-700"
            @click="runMenuAction(() => emit('batchTest'))"
          >
            <Icon name="play" size="sm" class="text-emerald-500" />
            <span>{{ t('admin.proxies.testConnection') }}</span>
          </button>
          <button
            type="button"
            :disabled="batchQualityChecking || loading"
            class="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-sm text-gray-700 transition-colors hover:bg-gray-100 disabled:opacity-50 dark:text-gray-200 dark:hover:bg-dark-700"
            @click="runMenuAction(() => emit('batchQualityCheck'))"
          >
            <Icon name="shield" size="sm" class="text-blue-500" />
            <span>{{ t('admin.proxies.batchQualityCheck') }}</span>
          </button>

          <div class="my-1.5 border-t border-gray-100 dark:border-dark-700" />
          <div class="px-2 py-1.5 text-[11px] font-semibold uppercase tracking-wide text-gray-400 dark:text-gray-500">
            {{ t('admin.proxies.menuGroupPolicy') }}
          </div>
          <button
            type="button"
            :disabled="autoAssignmentLoading"
            class="flex w-full items-center justify-between gap-2 rounded-lg px-2.5 py-2 text-left text-sm text-gray-700 transition-colors hover:bg-gray-100 disabled:opacity-50 dark:text-gray-200 dark:hover:bg-dark-700"
            @click="runMenuAction(() => emit('openAutoAssignment'))"
          >
            <span class="flex items-center gap-2.5">
              <Icon name="cog" size="sm" class="text-gray-500 dark:text-gray-400" />
              <span>{{ t('admin.proxies.autoAssignment.action') }}</span>
            </span>
            <span v-if="autoAssignmentEnabled" class="badge badge-success">
              {{ t('admin.proxies.autoAssignment.active') }}
            </span>
          </button>

          <div class="my-1.5 border-t border-gray-100 dark:border-dark-700" />
          <div class="px-2 py-1.5 text-[11px] font-semibold uppercase tracking-wide text-gray-400 dark:text-gray-500">
            {{ t('admin.proxies.menuGroupData') }}
          </div>
          <button
            type="button"
            class="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-sm text-gray-700 transition-colors hover:bg-gray-100 dark:text-gray-200 dark:hover:bg-dark-700"
            @click="runMenuAction(() => emit('openImport'))"
          >
            <Icon name="upload" size="sm" class="text-emerald-500" />
            <span>{{ t('admin.proxies.dataImport') }}</span>
          </button>
          <button
            type="button"
            class="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-sm text-gray-700 transition-colors hover:bg-gray-100 dark:text-gray-200 dark:hover:bg-dark-700"
            @click="runMenuAction(() => emit('openExport'))"
          >
            <Icon name="download" size="sm" class="text-violet-500" />
            <span>{{ selectedCount > 0 ? t('admin.proxies.dataExportSelected') : t('admin.proxies.dataExport') }}</span>
          </button>

          <div class="my-1.5 border-t border-gray-100 dark:border-dark-700" />
          <div class="flex items-center justify-between px-2 py-1.5">
            <span class="text-[11px] font-semibold uppercase tracking-wide text-gray-400 dark:text-gray-500">
              {{ t('admin.proxies.columnSettings') }}
            </span>
            <Icon name="grid" size="xs" class="text-gray-400" />
          </div>
          <div class="space-y-0.5">
            <button
              v-for="col in toggleableColumns"
              :key="col.key"
              type="button"
              class="flex w-full items-center justify-between rounded-lg px-2.5 py-1.5 text-left text-sm text-gray-700 transition-colors hover:bg-gray-100 dark:text-gray-200 dark:hover:bg-dark-700"
              @click="emit('toggleColumn', col.key)"
            >
              <span class="truncate">{{ col.label }}</span>
              <Icon
                v-if="isColumnVisible(col.key)"
                name="check"
                size="sm"
                class="text-primary-500"
                :stroke-width="2"
              />
            </button>
          </div>
        </div>
      </div>
    </Teleport>
  </div>
</template>
