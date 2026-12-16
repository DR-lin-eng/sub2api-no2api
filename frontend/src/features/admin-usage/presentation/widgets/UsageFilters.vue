<template>
  <div :class="flat ? 'p-4 sm:px-5 sm:py-4' : 'card p-4 sm:p-5'">
    <div class="space-y-3">
      <!-- Primary Filters: balanced 4-column grid, never squeezed by action buttons -->
      <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <!-- User Search -->
        <div ref="userSearchRef" class="usage-filter-dropdown relative min-w-0">
          <label class="mb-1 block text-xs font-medium text-gray-500 dark:text-gray-400">
            {{ t('admin.usage.userFilter') }}
          </label>
          <div class="relative">
            <input
              v-model="userKeyword"
              type="text"
              class="input pr-8"
              :placeholder="t('admin.usage.searchUserPlaceholder')"
              @input="debounceUserSearch"
              @focus="showUserDropdown = true"
            />
            <button
              v-if="filters.user_id"
              type="button"
              @click="clearUser"
              class="absolute right-2.5 top-1/2 -translate-y-1/2 text-gray-400 hover:text-gray-600 dark:hover:text-gray-200"
              aria-label="Clear user filter"
            >
              ✕
            </button>
          </div>
          <div
            v-if="showUserDropdown && (userResults.length > 0 || userKeyword)"
            class="absolute z-50 mt-1 max-h-60 w-full overflow-auto rounded-lg border border-gray-200 bg-white shadow-lg dark:border-dark-600 dark:bg-dark-800"
          >
            <button
              v-for="u in userResults"
              :key="u.id"
              type="button"
              @click="selectUser(u)"
              class="w-full px-3 py-2 text-left text-sm hover:bg-gray-100 dark:hover:bg-dark-700"
            >
              <span>{{ u.email }}<span v-if="u.deleted" class="ml-1 text-xs text-gray-400">（{{ t('admin.usage.userDeletedBadge') }}）</span></span>
              <span class="ml-2 text-xs text-gray-400">#{{ u.id }}</span>
            </button>
          </div>
        </div>

        <!-- API Key Search -->
        <div ref="apiKeySearchRef" class="usage-filter-dropdown relative min-w-0">
          <label class="mb-1 block text-xs font-medium text-gray-500 dark:text-gray-400">
            {{ t('usage.apiKeyFilter') }}
          </label>
          <div class="relative">
            <input
              v-model="apiKeyKeyword"
              type="text"
              class="input pr-8"
              :placeholder="t('admin.usage.searchApiKeyPlaceholder')"
              @input="debounceApiKeySearch"
              @focus="onApiKeyFocus"
            />
            <button
              v-if="filters.api_key_id"
              type="button"
              @click="onClearApiKey"
              class="absolute right-2.5 top-1/2 -translate-y-1/2 text-gray-400 hover:text-gray-600 dark:hover:text-gray-200"
              aria-label="Clear API key filter"
            >
              ✕
            </button>
          </div>
          <div
            v-if="showApiKeyDropdown && apiKeyResults.length > 0"
            class="absolute z-50 mt-1 max-h-60 w-full overflow-auto rounded-lg border border-gray-200 bg-white shadow-lg dark:border-dark-600 dark:bg-dark-800"
          >
            <button
              v-for="k in apiKeyResults"
              :key="k.id"
              type="button"
              @click="selectApiKey(k)"
              class="w-full px-3 py-2 text-left text-sm hover:bg-gray-100 dark:hover:bg-dark-700"
            >
              <span class="truncate">{{ k.name || `#${k.id}` }}</span>
              <span class="ml-2 text-xs text-gray-400">#{{ k.id }}</span>
            </button>
          </div>
        </div>

        <!-- Model Filter -->
        <div class="min-w-0">
          <label class="mb-1 block text-xs font-medium text-gray-500 dark:text-gray-400">
            {{ t('usage.model') }}
          </label>
          <Select v-model="filters.model" :options="modelOptions" searchable @change="emitChange" />
        </div>

        <!-- Group Filter -->
        <div class="min-w-0">
          <label class="mb-1 block text-xs font-medium text-gray-500 dark:text-gray-400">
            {{ t('admin.usage.group') }}
          </label>
          <Select v-model="filters.group_id" :options="groupOptions" searchable @change="emitChange" />
        </div>
      </div>

      <!-- Toolbar: Secondary filter toggle (left) + Action buttons (right) -->
      <div class="flex flex-wrap items-center justify-between gap-2.5">
        <button
          type="button"
          class="btn btn-secondary inline-flex items-center gap-1.5"
          :aria-expanded="moreFiltersOpen"
          :aria-controls="moreFiltersId"
          @click="moreFiltersOpen = !moreFiltersOpen"
        >
          <Icon name="filter" size="sm" />
          <span>{{ t('admin.usage.moreFilters') }}</span>
          <span
            v-if="activeSecondaryFilterCount > 0"
            class="rounded-full bg-primary-100 px-1.5 py-0.5 text-xs font-semibold leading-none text-primary-700 dark:bg-primary-900/40 dark:text-primary-300"
          >
            {{ activeSecondaryFilterCount }}
          </span>
          <Icon
            name="chevronDown"
            size="xs"
            class="transition-transform duration-150"
            :class="moreFiltersOpen ? 'rotate-180' : ''"
          />
        </button>

        <div v-if="showActions" class="ml-auto flex flex-wrap items-center justify-end gap-2">
          <button type="button" @click="$emit('refresh')" class="btn btn-secondary">
            {{ t('common.refresh') }}
          </button>
          <button type="button" @click="$emit('reset')" class="btn btn-secondary">
            {{ t('common.reset') }}
          </button>
          <slot name="after-reset" />
          <template v-if="mode === 'usage'">
            <button type="button" @click="$emit('cleanup')" class="btn btn-danger">
              {{ t('admin.usage.cleanup.button') }}
            </button>
            <button type="button" @click="$emit('export')" :disabled="exporting" class="btn btn-primary">
              {{ t('usage.exportExcel') }}
            </button>
          </template>
        </div>
      </div>

      <!-- Secondary Filters Panel (collapsible, stays mounted via v-show) -->
      <div
        v-show="moreFiltersOpen"
        :id="moreFiltersId"
        class="rounded-xl border border-gray-200/80 bg-gray-50/70 p-3 dark:border-dark-700/80 dark:bg-dark-900/40"
      >
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 md:grid-cols-3 xl:grid-cols-5">
          <!-- Account Filter -->
          <div ref="accountSearchRef" class="usage-filter-dropdown relative min-w-0">
            <label class="mb-1 block text-xs font-medium text-gray-500 dark:text-gray-400">
              {{ t('admin.usage.account') }}
            </label>
            <div class="relative">
              <input
                v-model="accountKeyword"
                type="text"
                class="input pr-8"
                :placeholder="t('admin.usage.searchAccountPlaceholder')"
                @input="debounceAccountSearch"
                @focus="showAccountDropdown = true"
              />
              <button
                v-if="filters.account_id"
                type="button"
                @click="clearAccount"
                class="absolute right-2.5 top-1/2 -translate-y-1/2 text-gray-400 hover:text-gray-600 dark:hover:text-gray-200"
                aria-label="Clear account filter"
              >
                ✕
              </button>
            </div>
            <div
              v-if="showAccountDropdown && (accountResults.length > 0 || accountKeyword)"
              class="absolute z-50 mt-1 max-h-60 w-full overflow-auto rounded-lg border border-gray-200 bg-white shadow-lg dark:border-dark-600 dark:bg-dark-800"
            >
              <button
                v-for="a in accountResults"
                :key="a.id"
                type="button"
                @click="selectAccount(a)"
                class="w-full px-3 py-2 text-left text-sm hover:bg-gray-100 dark:hover:bg-dark-700"
              >
                <span class="truncate">{{ a.name }}</span>
                <span class="ml-2 text-xs text-gray-400">#{{ a.id }}</span>
              </button>
            </div>
          </div>

          <!-- Request Type Filter (usage & ranking) -->
          <div v-if="mode !== 'errors'" class="min-w-0">
            <label class="mb-1 block text-xs font-medium text-gray-500 dark:text-gray-400">
              {{ t('usage.type') }}
            </label>
            <Select v-model="filters.request_type" :options="requestTypeOptions" @change="emitChange" />
          </div>

          <!-- Billing Type Filter (usage & ranking) -->
          <div v-if="mode !== 'errors'" class="min-w-0">
            <label class="mb-1 block text-xs font-medium text-gray-500 dark:text-gray-400">
              {{ t('admin.usage.billingType') }}
            </label>
            <Select v-model="filters.billing_type" :options="billingTypeOptions" @change="emitChange" />
          </div>

          <!-- Billing Mode Filter (usage only；用户排行的 user-breakdown 接口不支持该维度) -->
          <div v-if="mode === 'usage'" class="min-w-0">
            <label class="mb-1 block text-xs font-medium text-gray-500 dark:text-gray-400">
              {{ t('admin.usage.billingMode') }}
            </label>
            <Select v-model="filters.billing_mode" :options="billingModeOptions" @change="emitChange" />
          </div>

          <!-- Upstream Model Audit Filter (usage only) -->
          <div v-if="mode === 'usage'" class="min-w-0">
            <label class="mb-1 block text-xs font-medium text-gray-500 dark:text-gray-400">
              {{ t('admin.usage.upstreamModelAudit') }}
            </label>
            <Select v-model="filters.upstream_model_mismatch" :options="upstreamModelMismatchOptions" @change="emitChange" />
          </div>
          <div v-if="mode === 'usage' && showActions" class="min-w-0">
            <label class="mb-1 block text-xs font-medium text-gray-500 dark:text-gray-400">
              {{ t('admin.usage.compactionFilter') }}
            </label>
            <Select v-model="filters.native_compaction_v2" :options="compactionOptions" @change="emitChange" />
          </div>

          <!-- Error Phase Filter (errors only) -->
          <div v-if="mode === 'errors'" class="min-w-0">
            <label class="mb-1 block text-xs font-medium text-gray-500 dark:text-gray-400">
              {{ t('admin.ops.errorLog.type') }}
            </label>
            <Select v-model="filters.error_phase" :options="errorPhaseOptions" @change="emitChange" />
          </div>

          <!-- Error Category Filter (errors only) -->
          <div v-if="mode === 'errors'" class="min-w-0">
            <label class="mb-1 block text-xs font-medium text-gray-500 dark:text-gray-400">
              {{ t('usage.errors.category') }}
            </label>
            <Select v-model="filters.error_category" :options="errorCategoryOptions" @change="emitChange" />
          </div>

          <!-- Status Code Filter (errors only) -->
          <div v-if="mode === 'errors'" class="min-w-0">
            <label class="mb-1 block text-xs font-medium text-gray-500 dark:text-gray-400">
              {{ t('admin.ops.errorLog.status') }}
            </label>
            <Select v-model="filters.status_code" :options="statusCodeOptions" @change="emitChange" />
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, onUnmounted, toRef, watch, computed, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { list as listAdminAccounts } from '@/features/admin-accounts/data/datasources/adminAccountQueries'
import { list as listAdminGroups } from '@/features/admin-groups/data/datasources/adminGroupQueries'
import {
  searchApiKeys,
  searchUsers,
} from '@/features/admin-usage/data/datasources/adminUsageDatasource'
import Select, { type SelectOption } from '@/common/widgets/forms/Select.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import { COMMON_ERROR_STATUS_CODES } from '@/core/utils/errorBadges'
import type { SimpleApiKey, SimpleUser } from '@/features/admin-usage/data/datasources/adminUsageDatasource'
import { usageErrorCategoryLabel } from '@/core/utils/usageLocale'

type ModelValue = Record<string, any>

interface Props {
  modelValue: ModelValue
  exporting: boolean
  startDate: string
  endDate: string
  showActions?: boolean
  modelOptions?: string[]
  /**
   * errors 模式:隐藏用量专属字段/按钮,显示错误类型+状态码(错误请求 tab 用)
   * ranking 模式:同 usage 但隐藏计费模式筛选与清理/导出按钮(用户排行 tab 用)
   */
  mode?: 'usage' | 'errors' | 'ranking' | 'cleanup'
  /** 嵌入统一卡片内使用：去掉自身卡片外观 */
  flat?: boolean
}

const props = withDefaults(defineProps<Props>(), {
  showActions: true,
  mode: 'usage',
  flat: false
})
const emit = defineEmits([
  'update:modelValue',
  'change',
  'refresh',
  'reset',
  'export',
  'cleanup'
])

const { t } = useI18n()
const filters = toRef(props, 'modelValue')

const moreFiltersOpen = ref(false)
const moreFiltersId = useId()
const isFilterActive = (value: unknown) => value !== null && value !== undefined && value !== ''

const activeSecondaryFilterCount = computed(() => {
  const f = filters.value
  const keys: string[] = ['account_id']
  if (props.mode === 'errors') {
    keys.push('error_phase', 'error_category', 'status_code')
  } else {
    keys.push('request_type', 'billing_type')
    if (props.mode === 'usage') {
      keys.push('billing_mode', 'upstream_model_mismatch')
      if (props.showActions) {
        keys.push('native_compaction_v2')
      }
    }
  }
  return keys.filter((key) => isFilterActive(f[key])).length
})

const userSearchRef = ref<HTMLElement | null>(null)
const apiKeySearchRef = ref<HTMLElement | null>(null)
const accountSearchRef = ref<HTMLElement | null>(null)

const userKeyword = ref('')
const userResults = ref<SimpleUser[]>([])
const showUserDropdown = ref(false)
let userSearchTimeout: ReturnType<typeof setTimeout> | null = null
let userSearchSequence = 0

const apiKeyKeyword = ref('')
const apiKeyResults = ref<SimpleApiKey[]>([])
const showApiKeyDropdown = ref(false)
let apiKeySearchTimeout: ReturnType<typeof setTimeout> | null = null

interface SimpleAccount {
  id: number
  name: string
}
const accountKeyword = ref('')
const accountResults = ref<SimpleAccount[]>([])
const showAccountDropdown = ref(false)
let accountSearchTimeout: ReturnType<typeof setTimeout> | null = null

const modelOptions = computed<SelectOption[]>(() => [
  { value: null, label: t('admin.usage.allModels') },
  ...(props.modelOptions ?? []).map((m) => ({ value: m, label: m })),
])
const groupOptions = ref<SelectOption[]>([{ value: null, label: t('admin.usage.allGroups') }])

const requestTypeOptions = computed<SelectOption[]>(() => [
  { value: null, label: t('admin.usage.allTypes') },
  { value: 'ws_v2', label: t('usage.ws') },
  { value: 'live', label: t('usage.live') },
  { value: 'stream', label: t('usage.stream') },
  { value: 'sync', label: t('usage.sync') },
  { value: 'cyber', label: t('usage.cyber') }
])

const billingTypeOptions = computed<SelectOption[]>(() => [
  { value: null, label: t('admin.usage.allBillingTypes') },
  { value: 0, label: t('admin.usage.billingTypeBalance') },
  { value: 1, label: t('admin.usage.billingTypeSubscription') }
])

// 错误类型对应后端 phase 参数(与错误表"类型"徽章同语义)
const errorPhaseOptions = computed<SelectOption[]>(() => [
  { value: null, label: t('admin.usage.allTypes') },
  { value: 'upstream', label: t('admin.ops.errorLog.typeUpstream') },
  { value: 'account_auth', label: t('admin.ops.errorLog.typeAccountAuth') },
  { value: 'request', label: t('admin.ops.errorLog.typeRequest') },
  { value: 'auth', label: t('admin.ops.errorLog.typeAuth') },
  { value: 'routing', label: t('admin.ops.errorLog.typeRouting') },
  { value: 'internal', label: t('admin.ops.errorLog.typeInternal') },
])

// 分类码同用户端 /usage 错误筛选;"other" 无法反查为过滤条件,刻意不列
const errorCategoryCodes = ['auth', 'rate_limit', 'quota', 'invalid_request', 'service_unavailable', 'upstream', 'internal', 'cyber']

const errorCategoryOptions = computed<SelectOption[]>(() => [
  { value: null, label: t('usage.errors.allCategories') },
  ...errorCategoryCodes.map((c) => ({ value: c, label: usageErrorCategoryLabel(t, c) })),
])

const statusCodeOptions = computed<SelectOption[]>(() => [
  { value: null, label: t('usage.errors.allStatuses') },
  ...COMMON_ERROR_STATUS_CODES.map((c) => ({ value: c, label: String(c) })),
])

const billingModeOptions = computed<SelectOption[]>(() => [
  { value: null, label: t('admin.usage.allBillingModes') },
  { value: 'token', label: t('admin.usage.billingModeToken') },
  { value: 'per_request', label: t('admin.usage.billingModePerRequest') },
  { value: 'image', label: t('admin.usage.billingModeImage') },
  { value: 'video', label: t('admin.usage.billingModeVideo') },
  { value: 'live', label: t('admin.usage.billingModeLive') }
])

const compactionOptions = computed<SelectOption[]>(() => [
  { value: null, label: t('admin.usage.allCompactionTypes') },
  { value: true, label: t('admin.usage.compactionOnly') }
])

const upstreamModelMismatchOptions = computed<SelectOption[]>(() => [
  { value: null, label: t('admin.usage.allUpstreamModelAudit') },
  { value: true, label: t('admin.usage.upstreamModelMismatchOnly') },
  { value: false, label: t('admin.usage.upstreamModelMatchedOnly') }
])

const emitChange = () => emit('change')

const clearPendingUserSearch = () => {
  if (userSearchTimeout) {
    clearTimeout(userSearchTimeout)
    userSearchTimeout = null
  }
  userSearchSequence += 1
}

const debounceUserSearch = () => {
  clearPendingUserSearch()
  const query = userKeyword.value.trim()
  if (!query) {
    userResults.value = []
    return
  }

  const sequence = userSearchSequence
  userSearchTimeout = setTimeout(async () => {
    userSearchTimeout = null
    try {
      const results = await searchUsers(query)
      if (sequence === userSearchSequence) {
        userResults.value = results.sort((a, b) => Number(a.deleted) - Number(b.deleted))
      }
    } catch {
      if (sequence === userSearchSequence) {
        userResults.value = []
      }
    }
  }, 300)
}

const debounceApiKeySearch = () => {
  if (apiKeySearchTimeout) clearTimeout(apiKeySearchTimeout)
  apiKeySearchTimeout = setTimeout(async () => {
    try {
      apiKeyResults.value = await searchApiKeys(
        filters.value.user_id,
        apiKeyKeyword.value || ''
      )
    } catch {
      apiKeyResults.value = []
    }
  }, 300)
}

const selectUser = async (u: SimpleUser) => {
  clearPendingUserSearch()
  userKeyword.value = u.email
  showUserDropdown.value = false
  filters.value.user_id = u.id
  clearApiKey()

  // Auto-load API keys for this user
  try {
    apiKeyResults.value = await searchApiKeys(u.id, '')
  } catch {
    apiKeyResults.value = []
  }

  emitChange()
}

const clearUser = () => {
  clearPendingUserSearch()
  userKeyword.value = ''
  userResults.value = []
  showUserDropdown.value = false
  filters.value.user_id = undefined
  clearApiKey()
  emitChange()
}

const selectApiKey = (k: SimpleApiKey) => {
  apiKeyKeyword.value = k.name || String(k.id)
  showApiKeyDropdown.value = false
  filters.value.api_key_id = k.id
  emitChange()
}

const clearApiKey = () => {
  apiKeyKeyword.value = ''
  apiKeyResults.value = []
  showApiKeyDropdown.value = false
  filters.value.api_key_id = undefined
}

const onClearApiKey = () => {
  clearApiKey()
  emitChange()
}

const debounceAccountSearch = () => {
  if (accountSearchTimeout) clearTimeout(accountSearchTimeout)
  accountSearchTimeout = setTimeout(async () => {
    if (!accountKeyword.value) {
      accountResults.value = []
      return
    }
    try {
      const res = await listAdminAccounts(1, 20, { search: accountKeyword.value })
      accountResults.value = res.items.map((a) => ({ id: a.id, name: a.name }))
    } catch {
      accountResults.value = []
    }
  }, 300)
}

const selectAccount = (a: SimpleAccount) => {
  accountKeyword.value = a.name
  showAccountDropdown.value = false
  filters.value.account_id = a.id
  emitChange()
}

const clearAccount = () => {
  accountKeyword.value = ''
  accountResults.value = []
  showAccountDropdown.value = false
  filters.value.account_id = undefined
  emitChange()
}

const onApiKeyFocus = () => {
  showApiKeyDropdown.value = true
  // Trigger search if no results yet
  if (apiKeyResults.value.length === 0) {
    debounceApiKeySearch()
  }
}

const onDocumentClick = (e: MouseEvent) => {
  const target = e.target as Node | null
  if (!target) return

  const clickedInsideUser = userSearchRef.value?.contains(target) ?? false
  const clickedInsideApiKey = apiKeySearchRef.value?.contains(target) ?? false
  const clickedInsideAccount = accountSearchRef.value?.contains(target) ?? false

  if (!clickedInsideUser) showUserDropdown.value = false
  if (!clickedInsideApiKey) showApiKeyDropdown.value = false
  if (!clickedInsideAccount) showAccountDropdown.value = false
}

watch(
  () => props.startDate,
  (value) => {
    filters.value.start_date = value
  },
  { immediate: true }
)

watch(
  () => props.endDate,
  (value) => {
    filters.value.end_date = value
  },
  { immediate: true }
)

watch(
  () => filters.value.user_id,
  (userId) => {
    if (!userId) {
      clearPendingUserSearch()
      userKeyword.value = ''
      userResults.value = []
    }
  }
)

watch(
  () => filters.value.api_key_id,
  (apiKeyId) => {
    if (!apiKeyId) {
      apiKeyKeyword.value = ''
      apiKeyResults.value = []
    }
  }
)

watch(
  () => filters.value.account_id,
  (accountId) => {
    if (!accountId) {
      accountKeyword.value = ''
      accountResults.value = []
    }
  }
)

onMounted(async () => {
  document.addEventListener('click', onDocumentClick)
  try {
    const gs = await listAdminGroups(1, 1000)
    groupOptions.value.push(...gs.items.map((g: any) => ({ value: g.id, label: g.name })))
  } catch {
    // Ignore filter option loading errors (page still usable)
  }
})

onUnmounted(() => {
  clearPendingUserSearch()
  document.removeEventListener('click', onDocumentClick)
})

// 供外部(如用户排行下钻)在程序化设置 user_id 后回显选中的用户邮箱
const setUserKeyword = (email: string) => {
  clearPendingUserSearch()
  userKeyword.value = email
  userResults.value = []
  showUserDropdown.value = false
}

const getUserSearchRevision = () => userSearchSequence

defineExpose({ getUserSearchRevision, setUserKeyword })
</script>
