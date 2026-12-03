<template>
  <div class="relative" ref="containerRef">
    <button
      ref="triggerRef"
      type="button"
      data-test="account-tools-trigger"
      class="btn btn-secondary px-2 md:px-3"
      :title="t('admin.accounts.moreActions')"
      :aria-expanded="show"
      @click="$emit('toggle')"
    >
      <Icon name="more" size="sm" class="md:mr-1.5" />
      <span class="hidden md:inline">{{ t('admin.accounts.moreActions') }}</span>
      <Icon name="chevronDown" size="xs" class="ml-1 hidden md:inline" />
    </button>
    <Teleport to="body">
      <div
        v-if="show"
        data-test="account-tools-menu"
        class="fixed z-[9999] origin-top-right overflow-hidden rounded-lg border border-gray-200 bg-white shadow-xl dark:border-dark-700 dark:bg-dark-800"
        :style="dropdownStyle"
        @click.stop
      >
        <div class="overflow-y-auto p-2" :style="{ maxHeight: `${maxHeight}px` }">
          <div class="px-2 py-2">
            <div class="text-xs font-semibold uppercase tracking-wide text-gray-400 dark:text-gray-500">
              {{ t('admin.accounts.dataActions') }}
            </div>
          </div>
          <button
            type="button"
            data-test="tools-edit-filtered"
            class="account-tools-menu-item"
            @click="$emit('edit-filtered')"
          >
            <span class="account-tools-menu-icon bg-primary-50 text-primary-600 dark:bg-primary-900/30 dark:text-primary-300">
              <Icon name="edit" size="sm" />
            </span>
            <span class="flex-1 text-left">{{ t('admin.accounts.bulkActions.editFiltered') }}</span>
          </button>
          <button type="button" class="account-tools-menu-item" @click="$emit('sync-crs')">
            <span class="account-tools-menu-icon bg-blue-50 text-blue-600 dark:bg-blue-900/30 dark:text-blue-300">
              <Icon name="sync" size="sm" />
            </span>
            <span class="flex-1 text-left">{{ t('admin.accounts.syncFromCrs') }}</span>
          </button>
          <button type="button" class="account-tools-menu-item" @click="$emit('import-data')">
            <span class="account-tools-menu-icon bg-emerald-50 text-emerald-600 dark:bg-emerald-900/30 dark:text-emerald-300">
              <Icon name="upload" size="sm" />
            </span>
            <span class="flex-1 text-left">{{ t('admin.accounts.dataImport') }}</span>
          </button>
          <button type="button" class="account-tools-menu-item" @click="$emit('export-data')">
            <span class="account-tools-menu-icon bg-violet-50 text-violet-600 dark:bg-violet-900/30 dark:text-violet-300">
              <Icon name="download" size="sm" />
            </span>
            <span class="flex-1 text-left">
              {{ selectedCount ? t('admin.accounts.dataExportSelected') : t('admin.accounts.dataExport') }}
            </span>
            <span
              v-if="selectedCount"
              class="rounded-full bg-primary-100 px-2 py-0.5 text-xs font-medium text-primary-700 dark:bg-primary-900/40 dark:text-primary-300"
            >
              {{ t('admin.accounts.selectedCount', { count: selectedCount }) }}
            </span>
          </button>

          <div class="my-2 border-t border-gray-100 dark:border-dark-700"></div>
          <div class="px-2 py-2">
            <div class="text-xs font-semibold uppercase tracking-wide text-gray-400 dark:text-gray-500">
              {{ t('admin.accounts.toolActions') }}
            </div>
          </div>
          <button type="button" class="account-tools-menu-item" @click="$emit('error-passthrough')">
            <span class="account-tools-menu-icon bg-amber-50 text-amber-600 dark:bg-amber-900/30 dark:text-amber-300">
              <Icon name="shield" size="sm" />
            </span>
            <span class="flex-1 text-left">{{ t('admin.errorPassthrough.title') }}</span>
          </button>
          <button type="button" class="account-tools-menu-item" @click="$emit('tls-profiles')">
            <span class="account-tools-menu-icon bg-slate-100 text-slate-600 dark:bg-slate-700 dark:text-slate-200">
              <Icon name="lock" size="sm" />
            </span>
            <span class="flex-1 text-left">{{ t('admin.tlsFingerprintProfiles.title') }}</span>
          </button>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { ref, type CSSProperties } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'

defineProps<{
  show: boolean
  selectedCount: number
  dropdownStyle: CSSProperties
  maxHeight: number
}>()

defineEmits<{
  toggle: []
  'edit-filtered': []
  'sync-crs': []
  'import-data': []
  'export-data': []
  'error-passthrough': []
  'tls-profiles': []
}>()

const { t } = useI18n()
const containerRef = ref<HTMLElement | null>(null)
const triggerRef = ref<HTMLElement | null>(null)
defineExpose({ containerRef, triggerRef })
</script>

<style scoped>
.account-tools-menu-item {
  @apply flex w-full items-center gap-3 rounded-md px-3 py-2 text-sm text-gray-700 transition-colors hover:bg-gray-100 dark:text-gray-200 dark:hover:bg-dark-700;
}

.account-tools-menu-icon {
  @apply inline-flex h-8 w-8 flex-shrink-0 items-center justify-center rounded-md;
}
</style>
