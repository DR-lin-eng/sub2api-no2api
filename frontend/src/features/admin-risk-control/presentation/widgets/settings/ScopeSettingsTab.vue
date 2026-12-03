<template>
  <div class="space-y-5">
    <div class="flex flex-col gap-4 lg:flex-row lg:items-center lg:justify-between">
      <div>
        <h3 class="text-base font-semibold text-gray-900 dark:text-white">{{ t('admin.riskControl.groupScope') }}</h3>
        <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('admin.riskControl.groupScopeHint') }}</p>
      </div>
      <div class="inline-flex rounded-lg bg-gray-100 p-1 dark:bg-dark-700">
        <button
          type="button"
          class="rounded-md px-3 py-1.5 text-sm font-medium transition-colors"
          :class="draftForm.all_groups ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-800 dark:text-white' : 'text-gray-500 dark:text-gray-400'"
          @click="draftForm.all_groups = true"
        >
          {{ t('admin.riskControl.allGroups') }}
        </button>
        <button
          type="button"
          class="rounded-md px-3 py-1.5 text-sm font-medium transition-colors"
          :class="!draftForm.all_groups ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-800 dark:text-white' : 'text-gray-500 dark:text-gray-400'"
          @click="draftForm.all_groups = false"
        >
          {{ t('admin.riskControl.selectedGroups') }}
        </button>
      </div>
    </div>

    <div v-if="!draftForm.all_groups" class="space-y-4">
      <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div class="relative flex-1">
          <Icon name="search" size="sm" class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-gray-400" />
          <input
            v-model.trim="groupSearch"
            type="search"
            class="input pl-9"
            :placeholder="t('admin.riskControl.searchGroups')"
          />
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <span class="inline-flex rounded-md bg-gray-100 px-2.5 py-1.5 text-xs font-medium text-gray-600 dark:bg-dark-700 dark:text-gray-300" data-testid="selected-groups-counter">
            {{ t('admin.riskControl.groupSelectedCount', { selected: draftForm.group_ids.length, total: groups.length }) }}
          </span>
          <button
            type="button"
            class="btn btn-secondary text-xs"
            data-testid="groups-select-filtered"
            :disabled="filteredGroups.length === 0"
            @click="emit('select-groups', filteredGroups.map((g) => g.id))"
          >
            {{ t('admin.riskControl.selectFilteredGroups') }}
          </button>
          <button
            type="button"
            class="btn btn-secondary text-xs"
            data-testid="groups-clear-selected"
            :disabled="draftForm.group_ids.length === 0"
            @click="emit('clear-selected-groups')"
          >
            {{ t('admin.riskControl.clearSelectedGroups') }}
          </button>
          <button
            type="button"
            class="btn text-xs"
            :class="onlySelectedGroups ? 'btn-primary' : 'btn-secondary'"
            data-testid="groups-only-selected"
            @click="onlySelectedGroups = !onlySelectedGroups"
          >
            {{ t('admin.riskControl.showOnlySelectedGroups') }}
          </button>
        </div>
      </div>

      <div class="grid max-h-[420px] grid-cols-1 gap-3 overflow-y-auto pr-1 md:grid-cols-2 xl:grid-cols-3">
        <button
          v-for="group in filteredGroups"
          :key="group.id"
          type="button"
          class="flex min-h-20 items-center justify-between rounded-lg border p-4 text-left transition-colors"
          :class="isGroupSelected(group.id) ? 'border-primary-300 bg-primary-50 dark:border-primary-700 dark:bg-primary-900/20' : 'border-gray-100 hover:bg-gray-50 dark:border-dark-700 dark:hover:bg-dark-700/60'"
          @click="emit('toggle-group', group.id)"
        >
          <span class="min-w-0">
            <span class="block truncate text-sm font-semibold text-gray-900 dark:text-white">{{ group.name }}</span>
            <span class="mt-1 inline-flex rounded-md bg-gray-100 px-2 py-0.5 text-xs text-gray-500 dark:bg-dark-700 dark:text-gray-400">{{ group.platform }}</span>
          </span>
          <span
            class="flex h-5 w-5 flex-shrink-0 items-center justify-center rounded-full border"
            :class="isGroupSelected(group.id) ? 'border-primary-500 bg-primary-500 text-white' : 'border-gray-300 text-transparent dark:border-dark-500'"
          >
            <Icon name="check" size="xs" :stroke-width="2" />
          </span>
        </button>
        <p v-if="filteredGroups.length === 0" class="text-sm text-gray-500 dark:text-gray-400">{{ t('admin.riskControl.noGroups') }}</p>
      </div>
    </div>

    <div class="space-y-4 rounded-lg border border-gray-100 p-4 dark:border-dark-700">
      <div class="flex flex-col gap-2 lg:flex-row lg:items-center lg:justify-between">
        <div>
          <h3 class="text-base font-semibold text-gray-900 dark:text-white">{{ t('admin.riskControl.modelFilter') }}</h3>
          <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('admin.riskControl.modelFilterHint') }}</p>
        </div>
        <span class="inline-flex w-fit rounded-md bg-gray-100 px-2.5 py-1 text-xs font-medium text-gray-600 dark:bg-dark-700 dark:text-gray-300">
          {{ draftModelFilterSummary }}
        </span>
      </div>

      <OptionCardGroup
        :model-value="draftForm.model_filter_type"
        :options="modelFilterOptions"
        :aria-label="t('admin.riskControl.modelFilter')"
        columns-class="md:grid-cols-3"
        @update:model-value="emit('set-model-filter-type', $event as ContentModerationModelFilterType)"
      />

      <div v-if="draftForm.model_filter_type !== 'all'" class="space-y-2">
        <label class="input-label">{{ t('admin.riskControl.modelFilterModels') }}</label>
        <slot name="model-whitelist-selector" />
        <p v-if="fieldErrors.model_filter_models" class="text-xs text-red-600 dark:text-red-400" data-testid="error-model-filter-models">
          {{ fieldErrors.model_filter_models }}
        </p>
        <p class="text-xs text-gray-500 dark:text-gray-400">
          {{ t('admin.riskControl.modelFilterModelCount', { count: draftForm.model_filter_models.length }) }}
        </p>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import OptionCardGroup, { type OptionCardItem } from '@/features/admin-risk-control/presentation/widgets/OptionCardGroup.vue'
import type { ContentModerationModelFilterType } from '@/features/admin-risk-control/data/datasources/adminRiskControlDatasource'
import type { RiskControlDraftForm } from '@/features/admin-risk-control/presentation/composables/useRiskControlConfig'
import type { RiskControlFieldErrors } from '@/features/admin-risk-control/presentation/composables/riskControlValidation'
import type { AdminGroup } from '@/types'

const { t } = useI18n()

const draftForm = defineModel<RiskControlDraftForm>('draftForm', { required: true })

const props = defineProps<{
  groups: AdminGroup[]
  modelFilterOptions: OptionCardItem[]
  fieldErrors: RiskControlFieldErrors
  isGroupSelected: (groupID: number) => boolean
}>()

const emit = defineEmits<{
  (e: 'toggle-group', groupID: number): void
  (e: 'select-groups', groupIDs: number[]): void
  (e: 'clear-selected-groups'): void
  (e: 'set-model-filter-type', type: ContentModerationModelFilterType): void
}>()

const groupSearch = ref('')
const onlySelectedGroups = ref(false)

const filteredGroups = computed(() => {
  const keyword = groupSearch.value.trim().toLowerCase()
  return props.groups.filter((group) => {
    if (onlySelectedGroups.value && !props.isGroupSelected(group.id)) {
      return false
    }
    if (!keyword) return true
    return group.name.toLowerCase().includes(keyword) || String(group.platform).toLowerCase().includes(keyword)
  })
})

const draftModelFilterSummary = computed(() => {
  if (draftForm.value.model_filter_type === 'include') {
    return t('admin.riskControl.modelFilterIncludeSummary', { count: draftForm.value.model_filter_models.length })
  }
  if (draftForm.value.model_filter_type === 'exclude') {
    return t('admin.riskControl.modelFilterExcludeSummary', { count: draftForm.value.model_filter_models.length })
  }
  return t('admin.riskControl.modelFilterAllSummary')
})
</script>
