<template>
  <div class="flex flex-wrap items-start justify-between gap-4">
    <div class="flex flex-1 flex-wrap items-center gap-3">
      <div class="w-full sm:w-64">
        <UserSearchSelect
          :model-value="selectedFilterUser"
          search-key="filter-bar-user"
          :show-search-icon="true"
          :placeholder="t('admin.users.searchUsers')"
          @update:model-value="emit('update:selectedFilterUser', $event)"
          @select="emit('select-user', $event)"
          @clear="emit('clear-user')"
        />
      </div>

      <div class="w-full sm:w-40">
        <Select
          :model-value="status"
          :options="statusOptions"
          :placeholder="t('admin.subscriptions.allStatus')"
          @update:model-value="emit('update:status', String($event ?? ''))"
          @change="emit('status-change')"
        />
      </div>
      <div class="w-full sm:w-48">
        <Select
          :model-value="groupId"
          :options="groupOptions"
          :placeholder="t('admin.subscriptions.allGroups')"
          @update:model-value="emit('update:groupId', String($event ?? ''))"
          @change="emit('filter-change')"
        />
      </div>
      <div class="w-full sm:w-40">
        <Select
          :model-value="platform"
          :options="platformFilterOptions"
          :placeholder="t('admin.subscriptions.allPlatforms')"
          @update:model-value="emit('update:platform', String($event ?? ''))"
          @change="emit('filter-change')"
        />
      </div>

      <button
        type="button"
        data-test="expiring-soon-filter-btn"
        :class="[
          'btn btn-sm inline-flex items-center gap-1.5',
          expiringSoonOnly
            ? 'border-amber-300 bg-amber-50 text-amber-800 hover:bg-amber-100 dark:border-amber-700 dark:bg-amber-900/30 dark:text-amber-300'
            : 'btn-secondary'
        ]"
        @click="emit('toggle-expiring-soon')"
      >
        <Icon name="calendar" size="xs" />
        <span>{{ t('admin.subscriptions.expiringWithin7Days') }}</span>
      </button>

      <button
        v-if="hasActiveFilters"
        type="button"
        data-test="reset-filters-btn"
        class="btn btn-secondary btn-sm inline-flex items-center gap-1"
        @click="emit('reset-filters')"
      >
        <Icon name="x" size="xs" />
        <span>{{ t('admin.subscriptions.resetFilters') }}</span>
      </button>
    </div>

    <div class="ml-auto flex flex-wrap items-center justify-end gap-3">
      <button
        type="button"
        :disabled="loading"
        class="btn btn-secondary"
        :title="t('common.refresh')"
        @click="emit('refresh')"
      >
        <Icon name="refresh" size="md" :class="loading ? 'animate-spin' : ''" />
      </button>

      <div ref="columnDropdownRef" class="relative">
        <button
          type="button"
          class="btn btn-secondary px-2 md:px-3"
          :title="t('admin.users.columnSettings')"
          @click="showColumnDropdown = !showColumnDropdown"
        >
          <svg
            class="h-4 w-4 md:mr-1.5"
            fill="none"
            stroke="currentColor"
            viewBox="0 0 24 24"
            stroke-width="1.5"
          >
            <path
              stroke-linecap="round"
              stroke-linejoin="round"
              d="M9 4.5v15m6-15v15m-10.875 0h15.75c.621 0 1.125-.504 1.125-1.125V5.625c0-.621-.504-1.125-1.125-1.125H4.125C3.504 4.5 3 5.004 3 5.625v12.75c0 .621.504 1.125 1.125 1.125z"
            />
          </svg>
          <span class="hidden md:inline">{{ t('admin.users.columnSettings') }}</span>
        </button>
        <div
          v-if="showColumnDropdown"
          class="absolute right-0 z-50 mt-2 w-48 origin-top-right rounded-lg border border-gray-200 bg-white shadow-lg dark:border-dark-700 dark:bg-dark-800"
        >
          <div class="p-2">
            <div class="mb-2 border-b border-gray-200 pb-2 dark:border-dark-700">
              <div class="px-3 py-1 text-xs font-medium text-gray-500 dark:text-gray-400">
                {{ t('admin.subscriptions.columns.user') }}
              </div>
              <button
                type="button"
                class="flex w-full items-center justify-between rounded-md px-3 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-200 dark:hover:bg-dark-700"
                @click="emit('set-user-column-mode', 'email')"
              >
                <span>{{ t('admin.users.columns.email') }}</span>
                <Icon v-if="userColumnMode === 'email'" name="check" size="sm" class="text-primary-500" />
              </button>
              <button
                type="button"
                class="flex w-full items-center justify-between rounded-md px-3 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-200 dark:hover:bg-dark-700"
                @click="emit('set-user-column-mode', 'username')"
              >
                <span>{{ t('admin.users.columns.username') }}</span>
                <Icon v-if="userColumnMode === 'username'" name="check" size="sm" class="text-primary-500" />
              </button>
            </div>
            <button
              v-for="col in toggleableColumns"
              :key="col.key"
              type="button"
              class="flex w-full items-center justify-between rounded-md px-3 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-200 dark:hover:bg-dark-700"
              @click="emit('toggle-column', col.key)"
            >
              <span>{{ col.label }}</span>
              <Icon v-if="isColumnVisible(col.key)" name="check" size="sm" class="text-primary-500" />
            </button>
          </div>
        </div>
      </div>

      <button
        type="button"
        class="btn btn-secondary"
        :title="t('admin.subscriptions.guide.showGuide')"
        @click="emit('open-guide')"
      >
        <Icon name="questionCircle" size="md" />
      </button>
      <button type="button" class="btn btn-primary" @click="emit('open-assign')">
        <Icon name="plus" size="md" class="mr-2" />
        {{ t('admin.subscriptions.assignSubscription') }}
      </button>
    </div>
  </div>

  <div
    v-if="selectedCount > 0"
    data-test="bulk-selection-bar"
    class="mt-3 flex flex-wrap items-center justify-between gap-3 rounded-lg border border-primary-200 bg-primary-50/70 px-4 py-2.5 dark:border-primary-800/50 dark:bg-primary-900/20"
  >
    <span class="text-sm font-medium text-primary-800 dark:text-primary-200">
      {{ t('admin.subscriptions.bulkAction.selectedCount', { count: selectedCount }) }}
    </span>
    <div class="flex items-center gap-2">
      <button
        type="button"
        class="btn btn-primary btn-sm"
        data-test="bulk-action"
        @click="emit('open-bulk-action')"
      >
        {{ t('admin.subscriptions.bulkAction.button', { count: selectedCount }) }}
      </button>
      <button
        type="button"
        class="btn btn-secondary btn-sm"
        data-test="clear-selection"
        @click="emit('clear-selection')"
      >
        {{ t('common.clearSelection') }}
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Column } from '@/common/types/uiTypes'
import type { SimpleUser } from '@/features/admin-usage/data/datasources/adminUsageDatasource'
import Select from '@/common/widgets/forms/Select.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import UserSearchSelect from './UserSearchSelect.vue'

interface OptionItem extends Record<string, unknown> {
  value: string
  label: string
}

interface Props {
  selectedFilterUser: SimpleUser | null
  status: string
  groupId: string
  platform: string
  expiringSoonOnly: boolean
  hasActiveFilters: boolean
  loading: boolean
  statusOptions: OptionItem[]
  groupOptions: OptionItem[]
  platformFilterOptions: OptionItem[]
  userColumnMode: 'email' | 'username'
  toggleableColumns: Column[]
  isColumnVisible: (key: string) => boolean
  selectedCount: number
}

interface Emits {
  (e: 'update:selectedFilterUser', value: SimpleUser | null): void
  (e: 'update:status', value: string): void
  (e: 'update:groupId', value: string): void
  (e: 'update:platform', value: string): void
  (e: 'select-user', user: SimpleUser): void
  (e: 'clear-user'): void
  (e: 'status-change'): void
  (e: 'filter-change'): void
  (e: 'toggle-expiring-soon'): void
  (e: 'reset-filters'): void
  (e: 'refresh'): void
  (e: 'set-user-column-mode', mode: 'email' | 'username'): void
  (e: 'toggle-column', key: string): void
  (e: 'open-guide'): void
  (e: 'open-assign'): void
  (e: 'open-bulk-action'): void
  (e: 'clear-selection'): void
}

defineProps<Props>()
const emit = defineEmits<Emits>()

const { t } = useI18n()

const showColumnDropdown = ref(false)
const columnDropdownRef = ref<HTMLElement | null>(null)

function handleClickOutside(event: MouseEvent) {
  if (columnDropdownRef.value && !columnDropdownRef.value.contains(event.target as Node)) {
    showColumnDropdown.value = false
  }
}

onMounted(() => {
  document.addEventListener('click', handleClickOutside)
})

onUnmounted(() => {
  document.removeEventListener('click', handleClickOutside)
})
</script>
