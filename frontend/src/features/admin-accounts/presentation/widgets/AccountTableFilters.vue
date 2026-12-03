<template>
  <div class="min-w-0 w-full space-y-2">
    <div class="grid grid-cols-2 items-center gap-2 sm:flex sm:flex-wrap">
      <SearchInput
        :model-value="searchQuery"
        :placeholder="t('admin.accounts.searchAccounts')"
        class="col-span-2 min-w-0 w-full sm:w-56"
        @update:model-value="$emit('update:searchQuery', $event)"
        @search="$emit('change')"
      />
      <Select
        :model-value="filters.platform"
        :aria-label="t('admin.accounts.allPlatforms')"
        class="min-w-0 w-full sm:w-36"
        :options="pOpts"
        @update:model-value="updatePlatform"
        @change="$emit('change')"
      />
      <Select
        :model-value="filters.status"
        :aria-label="t('admin.accounts.allStatus')"
        class="min-w-0 w-full sm:w-36"
        :options="sOpts"
        @update:model-value="updateStatus"
        @change="$emit('change')"
      />
      <button
        type="button"
        class="btn btn-secondary col-span-2 min-w-0 w-full sm:w-auto"
        :aria-expanded="moreFiltersOpen"
        :aria-controls="moreFiltersId"
        :aria-label="activeSecondaryCount ? t('admin.accounts.moreFiltersActive', { count: activeSecondaryCount }) : t('admin.accounts.moreFilters')"
        @click="moreFiltersOpen = !moreFiltersOpen"
      >
        {{ t('admin.accounts.moreFilters') }}
        <span
          v-if="activeSecondaryCount"
          aria-hidden="true"
          class="rounded-full bg-primary-100 px-2 text-xs font-medium text-primary-700 dark:bg-primary-900/40 dark:text-primary-300"
        >
          {{ activeSecondaryCount }}
        </span>
      </button>
    </div>

    <div v-show="moreFiltersOpen" :id="moreFiltersId" class="grid min-w-0 grid-cols-1 gap-2 sm:grid-cols-3">
      <Select :model-value="filters.type" :aria-label="t('admin.accounts.allTypes')" class="min-w-0 w-full" :options="tOpts" @update:model-value="updateType" @change="$emit('change')" />
      <Select data-test="oauth-quota-filter" :model-value="filters.oauth_quota" :aria-label="t('admin.accounts.allOAuthQuota')" class="min-w-0 w-full" :options="qOpts" @update:model-value="updateOAuthQuota" @change="$emit('change')" />
      <Select data-test="oauth-plan-filter" :model-value="filters.plan_type" :aria-label="t('admin.accounts.allOAuthPlans')" class="min-w-0 w-full" :options="planOpts" @update:model-value="updatePlanType" @change="$emit('change')" />
      <Select data-test="excel-bps-filter" :model-value="filters.excel_bps" :aria-label="t('admin.accounts.allExcelBPS')" class="min-w-0 w-full" :options="excelBpsOpts" @update:model-value="updateExcelBps" @change="$emit('change')" />
      <Select :model-value="filters.privacy_mode" :aria-label="t('admin.accounts.allPrivacyModes')" class="min-w-0 w-full" :options="privacyOpts" @update:model-value="updatePrivacyMode" @change="$emit('change')" />
      <Select :model-value="filters.group" :aria-label="t('admin.accounts.allGroups')" class="min-w-0 w-full" :options="gOpts" @update:model-value="updateGroup" @change="$emit('change')" />
    </div>

    <!-- Active Filter Chips -->
    <div
      v-if="activeFilterChips.length > 0"
      class="flex flex-wrap items-center gap-1.5 pt-0.5"
      data-test="active-filter-chips"
    >
      <span
        v-for="chip in activeFilterChips"
        :key="chip.key"
        :data-test="`filter-chip-${chip.key}`"
        class="inline-flex items-center gap-1 rounded-full border border-primary-200/80 bg-primary-50/70 px-2.5 py-0.5 text-xs text-primary-800 dark:border-primary-800/60 dark:bg-primary-900/25 dark:text-primary-200"
      >
        <span class="text-primary-600/80 dark:text-primary-300/80">{{ chip.category }}:</span>
        <span class="max-w-[160px] truncate font-medium">{{ chip.label }}</span>
        <button
          type="button"
          :data-test="`remove-filter-chip-${chip.key}`"
          :aria-label="`${t('common.clear')} ${chip.category}`"
          class="ml-0.5 inline-flex h-4 w-4 items-center justify-center rounded-full text-primary-600 transition-colors hover:bg-primary-200/70 hover:text-primary-900 dark:text-primary-300 dark:hover:bg-primary-800/70 dark:hover:text-white"
          @click="removeChip(chip.key)"
        >
          <span aria-hidden="true">×</span>
        </button>
      </span>
      <button
        type="button"
        data-test="clear-all-filters"
        class="ml-1 text-xs font-medium text-gray-500 transition-colors hover:text-primary-600 dark:text-dark-400 dark:hover:text-primary-400"
        @click="clearAllFilters"
      >
        {{ t('admin.accounts.activeFilters.clearAll') }}
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { modelProviderLabel, modelProviderPlatforms } from '@/core/constants/modelProviders'
import { computed, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import Select from '@/common/widgets/forms/Select.vue'
import SearchInput from '@/common/widgets/forms/SearchInput.vue'
import type { AdminGroup } from '@/types'
import { ACCOUNT_OAUTH_QUOTA_FILTER } from '@/features/admin-accounts/data/dtos/accountQuotaFilters'
import { ACCOUNT_OAUTH_PLAN_FILTER } from '@/features/admin-accounts/data/dtos/accountPlanFilters'

const props = defineProps<{ searchQuery: string; filters: Record<string, any>; groups?: AdminGroup[] }>()
const emit = defineEmits(['update:searchQuery', 'update:filters', 'change', 'reset-all'])
const { t } = useI18n()

const moreFiltersOpen = ref(false)
const moreFiltersId = useId()

const activeSecondaryCount = computed(() =>
  ['type', 'oauth_quota', 'plan_type', 'excel_bps', 'privacy_mode', 'group'].filter(key => {
    const value = props.filters[key]
    return value !== '' && value !== null && value !== undefined
  }).length
)

const openAIQuotaFilters = new Set<string>([
  ACCOUNT_OAUTH_QUOTA_FILTER.withReset,
  ACCOUNT_OAUTH_QUOTA_FILTER.fiveHourExhausted,
  ACCOUNT_OAUTH_QUOTA_FILTER.sevenDayExhausted
])

const updatePlatform = (value: string | number | boolean | null) => {
  const clearQuota = value !== 'openai' && openAIQuotaFilters.has(props.filters.oauth_quota)
  const clearPlan = value !== 'openai' && Boolean(props.filters.plan_type)
  emit('update:filters', {
    ...props.filters,
    platform: value,
    excel_bps: value !== 'openai' ? '' : props.filters.excel_bps,
    oauth_quota: clearQuota ? '' : props.filters.oauth_quota,
    plan_type: clearPlan ? '' : props.filters.plan_type
  })
}

const updateType = (value: string | number | boolean | null) => {
  const clearQuota = value !== 'oauth' && Boolean(props.filters.oauth_quota)
  const clearPlan = value !== 'oauth' && Boolean(props.filters.plan_type)
  emit('update:filters', {
    ...props.filters,
    type: value,
    excel_bps: value !== 'oauth' ? '' : props.filters.excel_bps,
    oauth_quota: clearQuota ? '' : props.filters.oauth_quota,
    plan_type: clearPlan ? '' : props.filters.plan_type
  })
}

const updateStatus = (value: string | number | boolean | null) => {
  emit('update:filters', { ...props.filters, status: value })
}

const updateExcelBps = (value: string | number | boolean | null) => {
  const nextValue = value === 'enabled' || value === 'disabled' ? value : ''
  emit('update:filters', {
    ...props.filters,
    excel_bps: nextValue,
    platform: nextValue ? 'openai' : props.filters.platform,
    type: nextValue ? 'oauth' : props.filters.type
  })
}

const updateOAuthQuota = (value: string | number | boolean | null) => {
  const hasQuotaFilter = typeof value === 'string' && value !== ''
  const openAIFilter = typeof value === 'string' && openAIQuotaFilters.has(value)
  emit('update:filters', {
    ...props.filters,
    platform: openAIFilter ? 'openai' : props.filters.platform,
    type: hasQuotaFilter ? 'oauth' : props.filters.type,
    oauth_quota: value
  })
}

const updatePlanType = (value: string | number | boolean | null) => {
  const plan = typeof value === 'string' ? value : ''
  emit('update:filters', {
    ...props.filters,
    platform: plan ? 'openai' : props.filters.platform,
    type: plan ? 'oauth' : props.filters.type,
    plan_type: plan
  })
}

const updatePrivacyMode = (value: string | number | boolean | null) => {
  emit('update:filters', { ...props.filters, privacy_mode: value })
}

const updateGroup = (value: string | number | boolean | null) => {
  emit('update:filters', { ...props.filters, group: value })
}

const pOpts = computed(() => [
  { value: '', label: t('admin.accounts.allPlatforms') },
  ...modelProviderPlatforms.map(value => ({ value, label: modelProviderLabel(t, value) }))
])

const tOpts = computed(() => [
  { value: '', label: t('admin.accounts.allTypes') },
  { value: 'oauth', label: t('admin.accounts.oauthType') },
  { value: 'setup-token', label: t('admin.accounts.setupToken') },
  { value: 'apikey', label: t('admin.accounts.apiKey') },
  { value: 'bedrock', label: 'AWS Bedrock' }
])

const sOpts = computed(() => [
  { value: '', label: t('admin.accounts.allStatus') },
  { value: 'active', label: t('admin.accounts.status.active') },
  { value: 'inactive', label: t('admin.accounts.status.inactive') },
  { value: 'error', label: t('admin.accounts.status.error') },
  { value: 'rate_limited', label: t('admin.accounts.status.rateLimited') },
  { value: 'temp_unschedulable', label: t('admin.accounts.status.tempUnschedulable') },
  { value: 'unschedulable', label: t('admin.accounts.status.unschedulable') }
])

const excelBpsOpts = computed(() => [
  { value: '', label: t('admin.accounts.allExcelBPS') },
  { value: 'enabled', label: t('admin.accounts.excelBPSEnabled') },
  { value: 'disabled', label: t('admin.accounts.excelBPSDisabled') }
])

const qOpts = computed(() => [
  { value: '', label: t('admin.accounts.allOAuthQuota') },
  { value: ACCOUNT_OAUTH_QUOTA_FILTER.hasQuota, label: t('admin.accounts.oauthQuotaHasQuota') },
  { value: ACCOUNT_OAUTH_QUOTA_FILTER.exhausted, label: t('admin.accounts.oauthQuotaExhausted') },
  { value: ACCOUNT_OAUTH_QUOTA_FILTER.withReset, label: t('admin.accounts.openAIQuotaWithReset') },
  { value: ACCOUNT_OAUTH_QUOTA_FILTER.fiveHourExhausted, label: t('admin.accounts.openAIQuota5hExhausted') },
  { value: ACCOUNT_OAUTH_QUOTA_FILTER.sevenDayExhausted, label: t('admin.accounts.openAIQuota7dExhausted') }
])

const planOpts = computed(() => [
  { value: '', label: t('admin.accounts.allOAuthPlans') },
  { value: ACCOUNT_OAUTH_PLAN_FILTER.free, label: t('admin.accounts.oauthPlanFree') },
  { value: ACCOUNT_OAUTH_PLAN_FILTER.pro5x, label: t('admin.accounts.oauthPlanPro5x') },
  { value: ACCOUNT_OAUTH_PLAN_FILTER.pro20x, label: t('admin.accounts.oauthPlanPro20x') },
  { value: ACCOUNT_OAUTH_PLAN_FILTER.pro50x, label: t('admin.accounts.oauthPlanPro50x') },
  { value: ACCOUNT_OAUTH_PLAN_FILTER.team, label: t('admin.accounts.oauthPlanTeam') },
  { value: ACCOUNT_OAUTH_PLAN_FILTER.plus, label: t('admin.accounts.oauthPlanPlus') },
  { value: ACCOUNT_OAUTH_PLAN_FILTER.pro, label: t('admin.accounts.oauthPlanPro') },
  { value: ACCOUNT_OAUTH_PLAN_FILTER.enterprise, label: t('admin.accounts.oauthPlanEnterprise') },
  { value: ACCOUNT_OAUTH_PLAN_FILTER.edu, label: t('admin.accounts.oauthPlanEdu') }
])

const privacyOpts = computed(() => [
  { value: '', label: t('admin.accounts.allPrivacyModes') },
  { value: '__unset__', label: t('admin.accounts.privacyUnset') },
  { value: 'training_off', label: 'Privacy' },
  { value: 'training_set_cf_blocked', label: 'CF' },
  { value: 'training_set_failed', label: 'Fail' }
])

const gOpts = computed(() => [
  { value: '', label: t('admin.accounts.allGroups') },
  { value: 'ungrouped', label: t('admin.accounts.ungroupedGroup') },
  ...(props.groups || []).map(g => ({ value: String(g.id), label: g.name }))
])

const findOptionLabel = (options: Array<{ value: string; label: string }>, value: unknown) =>
  options.find(opt => opt.value === String(value))?.label ?? String(value)

interface ActiveFilterChip {
  key: string
  category: string
  label: string
}

const activeFilterChips = computed<ActiveFilterChip[]>(() => {
  const chips: ActiveFilterChip[] = []
  const search = (props.searchQuery || '').trim()
  if (search) {
    chips.push({ key: 'search', category: t('admin.accounts.activeFilters.search'), label: search })
  }
  if (props.filters.platform) {
    chips.push({
      key: 'platform',
      category: t('admin.accounts.activeFilters.platform'),
      label: findOptionLabel(pOpts.value, props.filters.platform)
    })
  }
  if (props.filters.status) {
    chips.push({
      key: 'status',
      category: t('admin.accounts.activeFilters.status'),
      label: findOptionLabel(sOpts.value, props.filters.status)
    })
  }
  if (props.filters.type) {
    chips.push({
      key: 'type',
      category: t('admin.accounts.activeFilters.type'),
      label: findOptionLabel(tOpts.value, props.filters.type)
    })
  }
  if (props.filters.oauth_quota) {
    chips.push({
      key: 'oauth_quota',
      category: t('admin.accounts.activeFilters.oauthQuota'),
      label: findOptionLabel(qOpts.value, props.filters.oauth_quota)
    })
  }
  if (props.filters.plan_type) {
    chips.push({
      key: 'plan_type',
      category: t('admin.accounts.activeFilters.planType'),
      label: findOptionLabel(planOpts.value, props.filters.plan_type)
    })
  }
  if (props.filters.excel_bps) {
    chips.push({
      key: 'excel_bps',
      category: t('admin.accounts.activeFilters.excelBps'),
      label: findOptionLabel(excelBpsOpts.value, props.filters.excel_bps)
    })
  }
  if (props.filters.privacy_mode) {
    chips.push({
      key: 'privacy_mode',
      category: t('admin.accounts.activeFilters.privacyMode'),
      label: findOptionLabel(privacyOpts.value, props.filters.privacy_mode)
    })
  }
  if (props.filters.group) {
    chips.push({
      key: 'group',
      category: t('admin.accounts.activeFilters.group'),
      label: findOptionLabel(gOpts.value, props.filters.group)
    })
  }
  return chips
})

const removeChip = (key: string) => {
  if (key === 'search') {
    emit('update:searchQuery', '')
    emit('change')
    return
  }
  if (key === 'platform') {
    updatePlatform('')
  } else if (key === 'type') {
    updateType('')
  } else if (key === 'status') {
    updateStatus('')
  } else if (key === 'oauth_quota') {
    updateOAuthQuota('')
  } else if (key === 'plan_type') {
    updatePlanType('')
  } else if (key === 'excel_bps') {
    updateExcelBps('')
  } else if (key === 'privacy_mode') {
    updatePrivacyMode('')
  } else if (key === 'group') {
    updateGroup('')
  }
  emit('change')
}

const clearAllFilters = () => {
  emit('update:searchQuery', '')
  emit('update:filters', {
    ...props.filters,
    platform: '',
    status: '',
    type: '',
    oauth_quota: '',
    plan_type: '',
    excel_bps: '',
    privacy_mode: '',
    group: ''
  })
  emit('reset-all')
  emit('change')
}
</script>
