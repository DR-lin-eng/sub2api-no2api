<template>
  <div class="relative" ref="containerRef" data-test="view-settings-popover">
    <button
      type="button"
      data-test="view-settings-trigger"
      class="btn btn-secondary px-2 md:px-3"
      :title="t('admin.accounts.viewSettings.button')"
      :aria-expanded="show"
      @click="$emit('toggle')"
    >
      <Icon name="grid" size="sm" class="md:mr-1.5" />
      <span class="hidden md:inline">{{ t('admin.accounts.viewSettings.button') }}</span>
      <span
        v-if="activePreset !== 'operations' || density === 'compact'"
        class="ml-1 hidden rounded bg-primary-100 px-1.5 py-0.5 text-[10px] font-medium text-primary-700 dark:bg-primary-900/40 dark:text-primary-300 lg:inline"
      >
        {{ presetBadgeLabel }}
      </span>
      <Icon name="chevronDown" size="xs" class="ml-1 hidden md:inline" />
    </button>

    <div
      v-if="show"
      data-test="view-settings-panel"
      class="absolute right-0 z-50 mt-2 w-72 origin-top-right rounded-xl border border-gray-200 bg-white p-3 shadow-xl dark:border-dark-700 dark:bg-dark-800"
      @click.stop
    >
      <!-- View Presets -->
      <div class="mb-3">
        <div class="mb-1.5 flex items-center justify-between">
          <span class="text-xs font-semibold uppercase tracking-wide text-gray-400 dark:text-gray-500">
            {{ t('admin.accounts.viewSettings.presets') }}
          </span>
          <span
            v-if="activePreset === 'custom'"
            class="rounded bg-gray-100 px-1.5 py-0.5 text-[10px] font-medium text-gray-500 dark:bg-dark-700 dark:text-dark-300"
          >
            {{ t('admin.accounts.viewSettings.presetCustom') }}
          </span>
        </div>
        <div class="grid grid-cols-3 gap-1 rounded-lg bg-gray-100 p-1 dark:bg-dark-900">
          <button
            v-for="preset in presetItems"
            :key="preset.key"
            type="button"
            :data-test="`view-preset-${preset.key}`"
            :class="[
              'rounded-md px-2 py-1.5 text-xs font-medium transition-colors',
              activePreset === preset.key
                ? 'bg-white text-primary-700 shadow-sm dark:bg-dark-700 dark:text-primary-300'
                : 'text-gray-600 hover:text-gray-900 dark:text-gray-400 dark:hover:text-white'
            ]"
            @click="$emit('apply-preset', preset.key)"
          >
            {{ preset.label }}
          </button>
        </div>
      </div>

      <!-- Row Density -->
      <div class="mb-3 border-t border-gray-100 pt-3 dark:border-dark-700">
        <div class="mb-1.5 text-xs font-semibold uppercase tracking-wide text-gray-400 dark:text-gray-500">
          {{ t('admin.accounts.viewSettings.density') }}
        </div>
        <div class="grid grid-cols-2 gap-1 rounded-lg bg-gray-100 p-1 dark:bg-dark-900">
          <button
            type="button"
            data-test="density-standard"
            :class="[
              'rounded-md px-2 py-1.5 text-xs font-medium transition-colors',
              density === 'standard'
                ? 'bg-white text-primary-700 shadow-sm dark:bg-dark-700 dark:text-primary-300'
                : 'text-gray-600 hover:text-gray-900 dark:text-gray-400 dark:hover:text-white'
            ]"
            @click="$emit('update:density', 'standard')"
          >
            {{ t('admin.accounts.viewSettings.densityStandard') }}
          </button>
          <button
            type="button"
            data-test="density-compact"
            :class="[
              'rounded-md px-2 py-1.5 text-xs font-medium transition-colors',
              density === 'compact'
                ? 'bg-white text-primary-700 shadow-sm dark:bg-dark-700 dark:text-primary-300'
                : 'text-gray-600 hover:text-gray-900 dark:text-gray-400 dark:hover:text-white'
            ]"
            @click="$emit('update:density', 'compact')"
          >
            {{ t('admin.accounts.viewSettings.densityCompact') }}
          </button>
        </div>
      </div>

      <!-- Toggleable Columns -->
      <div class="border-t border-gray-100 pt-3 dark:border-dark-700">
        <div class="mb-1.5 flex items-center justify-between">
          <span class="text-xs font-semibold uppercase tracking-wide text-gray-400 dark:text-gray-500">
            {{ t('admin.accounts.viewSettings.columns') }}
          </span>
          <button
            type="button"
            data-test="view-settings-reset"
            class="text-xs font-medium text-primary-600 hover:text-primary-700 dark:text-primary-400 dark:hover:text-primary-300"
            @click="$emit('reset')"
          >
            {{ t('admin.accounts.viewSettings.resetDefaults') }}
          </button>
        </div>
        <div class="max-h-60 space-y-0.5 overflow-y-auto pr-1">
          <button
            v-for="col in toggleableColumns"
            :key="col.key"
            type="button"
            :data-test="`toggle-column-${col.key}`"
            class="flex w-full items-center justify-between rounded-md px-2.5 py-1.5 text-sm text-gray-700 transition-colors hover:bg-gray-100 dark:text-gray-200 dark:hover:bg-dark-700"
            @click="$emit('toggle-column', col.key)"
          >
            <span class="truncate">{{ col.label }}</span>
            <Icon v-if="isColumnVisible(col.key)" name="check" size="sm" class="flex-shrink-0 text-primary-500" />
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import type { Column } from '@/common/types/uiTypes'
import type { AccountTableDensity, AccountViewPreset } from '@/features/admin-accounts/presentation/composables/useAccountColumnPreferences'

const props = defineProps<{
  show: boolean
  activePreset: AccountViewPreset
  density: AccountTableDensity
  toggleableColumns: Column[]
  isColumnVisible: (key: string) => boolean
}>()

defineEmits<{
  toggle: []
  'apply-preset': [preset: Exclude<AccountViewPreset, 'custom'>]
  'update:density': [density: AccountTableDensity]
  'toggle-column': [key: string]
  reset: []
}>()

const { t } = useI18n()
const containerRef = ref<HTMLElement | null>(null)
defineExpose({ containerRef })

const presetItems = computed(() => [
  { key: 'operations' as const, label: t('admin.accounts.viewSettings.presetOperations') },
  { key: 'quota' as const, label: t('admin.accounts.viewSettings.presetQuota') },
  { key: 'billing' as const, label: t('admin.accounts.viewSettings.presetBilling') }
])

const presetBadgeLabel = computed(() => {
  switch (props.activePreset) {
    case 'quota':
      return t('admin.accounts.viewSettings.presetQuota')
    case 'billing':
      return t('admin.accounts.viewSettings.presetBilling')
    case 'custom':
      return t('admin.accounts.viewSettings.presetCustom')
    default:
      return t('admin.accounts.viewSettings.densityCompact')
  }
})
</script>
