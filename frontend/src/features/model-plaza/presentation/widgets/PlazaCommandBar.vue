<template>
  <div
    ref="barRef"
    data-testid="plaza-command-bar"
    class="sticky z-20 -mx-1 rounded-2xl border border-gray-200/80 bg-white/95 px-2.5 py-2 shadow-sm backdrop-blur-md dark:border-dark-700/70 dark:bg-dark-900/95"
    :class="embedded ? 'top-2' : 'top-[69px]'"
  >
    <!-- Single-row 48px command strip -->
    <div class="flex flex-wrap items-center gap-2 lg:flex-nowrap">
      <!-- Global search input (model name + group name, `/` shortcut) -->
      <div class="relative min-w-[200px] flex-1">
        <Icon
          name="search"
          size="sm"
          class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-gray-400 dark:text-dark-400"
        />
        <input
          ref="searchInputRef"
          :value="search"
          type="text"
          data-testid="plaza-search-input"
          :placeholder="t('modelPlaza.commandBar.searchPlaceholder')"
          class="h-9 w-full rounded-xl border border-gray-200 bg-gray-50/80 pl-9 pr-14 text-sm text-gray-900 placeholder:text-gray-400 transition focus:border-primary-500 focus:bg-white focus:outline-none focus:ring-2 focus:ring-primary-500/20 dark:border-dark-700 dark:bg-dark-800/80 dark:text-white dark:placeholder:text-dark-400 dark:focus:border-primary-400 dark:focus:bg-dark-800"
          @input="$emit('update:search', ($event.target as HTMLInputElement).value)"
          @keydown.esc="onSearchEscape"
        />
        <button
          v-if="search"
          type="button"
          data-testid="plaza-search-clear"
          class="absolute right-2.5 top-1/2 -translate-y-1/2 rounded p-0.5 text-gray-400 transition hover:bg-gray-200/70 hover:text-gray-700 dark:text-dark-400 dark:hover:bg-dark-700 dark:hover:text-gray-200"
          :aria-label="t('common.clear')"
          @click="$emit('update:search', '')"
        >
          <Icon name="x" size="xs" />
        </button>
        <kbd
          v-else
          class="pointer-events-none absolute right-2.5 top-1/2 hidden -translate-y-1/2 rounded border border-gray-200 bg-white px-1.5 py-0.5 font-mono text-[10px] font-medium text-gray-400 sm:inline-block dark:border-dark-600 dark:bg-dark-800 dark:text-dark-400"
        >
          /
        </kbd>
      </div>

      <!-- Compact Filter Popover trigger -->
      <div ref="popoverRef" class="relative shrink-0">
        <button
          type="button"
          data-testid="plaza-filter-trigger"
          class="inline-flex h-9 items-center gap-1.5 rounded-xl border px-3 text-sm font-medium transition"
          :class="
            activeFilterCount > 0 || showFilterPopover
              ? 'border-primary-500/50 bg-primary-50 text-primary-700 dark:border-primary-400/40 dark:bg-primary-900/25 dark:text-primary-300'
              : 'border-gray-200 bg-white text-gray-700 hover:bg-gray-50 dark:border-dark-700 dark:bg-dark-800 dark:text-dark-200 dark:hover:bg-dark-700'
          "
          @click="showFilterPopover = !showFilterPopover"
        >
          <Icon name="sliders" size="sm" />
          <span>{{ t('modelPlaza.commandBar.filters') }}</span>
          <span
            v-if="activeFilterCount > 0"
            class="inline-flex h-4 min-w-[16px] items-center justify-center rounded-full bg-primary-600 px-1 font-mono text-[10px] font-semibold text-white dark:bg-primary-500"
          >
            {{ activeFilterCount }}
          </span>
          <Icon
            name="chevronDown"
            size="xs"
            class="transition-transform"
            :class="showFilterPopover ? 'rotate-180' : ''"
          />
        </button>

        <!-- Popover panel -->
        <div
          v-if="showFilterPopover"
          data-testid="plaza-filter-popover"
          class="absolute right-0 top-full z-40 mt-2 w-[320px] max-w-[calc(100vw-2rem)] rounded-2xl border border-gray-200 bg-white p-4 shadow-xl sm:w-[380px] dark:border-dark-700 dark:bg-dark-800"
        >
          <div class="mb-3 flex items-center justify-between">
            <span class="text-xs font-semibold uppercase tracking-wider text-gray-500 dark:text-dark-400">
              {{ t('modelPlaza.commandBar.filterTitle') }}
            </span>
            <button
              v-if="activeFilterCount > 0"
              type="button"
              data-testid="plaza-filter-reset"
              class="text-xs font-medium text-primary-600 hover:underline dark:text-primary-400"
              @click="resetAllFilters"
            >
              {{ t('modelPlaza.commandBar.resetFilters') }}
            </button>
          </div>

          <div class="space-y-4">
            <!-- Platform -->
            <div>
              <div class="mb-1.5 text-xs font-medium text-gray-500 dark:text-dark-400">
                {{ t('modelPlaza.filters.platformLabel') }}
              </div>
              <div class="flex flex-wrap gap-1.5">
                <button
                  type="button"
                  class="rounded-lg px-2.5 py-1 text-xs font-medium transition"
                  :class="pillClass(platform === 'all')"
                  @click="$emit('update:platform', 'all')"
                >
                  {{ t('modelPlaza.filters.all') }}
                </button>
                <button
                  v-for="p in platforms"
                  :key="p"
                  type="button"
                  class="inline-flex items-center gap-1 rounded-lg px-2.5 py-1 text-xs font-medium transition"
                  :class="pillClass(platform === p)"
                  @click="$emit('update:platform', platform === p ? 'all' : p)"
                >
                  <PlatformIcon :platform="p as GroupPlatform" size="xs" />
                  <span>{{ platformLabel(p) }}</span>
                </button>
              </div>
            </div>

            <!-- Billing Mode -->
            <div>
              <div class="mb-1.5 text-xs font-medium text-gray-500 dark:text-dark-400">
                {{ t('modelPlaza.commandBar.billingModeLabel') }}
              </div>
              <div class="flex flex-wrap gap-1.5">
                <button
                  v-for="opt in billingModeOptions"
                  :key="opt.value"
                  type="button"
                  class="rounded-lg px-2.5 py-1 text-xs font-medium transition"
                  :class="pillClass(billingMode === opt.value)"
                  @click="$emit('update:billingMode', opt.value)"
                >
                  {{ opt.label }}
                </button>
              </div>
            </div>

            <!-- Rate Bucket -->
            <div>
              <div class="mb-1.5 text-xs font-medium text-gray-500 dark:text-dark-400">
                {{ t('modelPlaza.filters.rateLabel') }}
              </div>
              <div class="flex flex-wrap gap-1.5">
                <button
                  v-for="opt in rateBucketOptions"
                  :key="opt.value"
                  type="button"
                  class="rounded-lg px-2.5 py-1 font-mono text-xs font-medium transition"
                  :class="pillClass(rateBucket === opt.value)"
                  @click="$emit('update:rateBucket', opt.value)"
                >
                  {{ opt.label }}
                </button>
              </div>
            </div>

            <!-- Exclusive / Subscription toggles -->
            <div v-if="hasExclusiveGroups || hasSubscriptionGroups" class="flex flex-wrap gap-2 border-t border-gray-100 pt-3 dark:border-dark-700">
              <label
                v-if="hasExclusiveGroups"
                class="inline-flex cursor-pointer items-center gap-2 rounded-lg border border-gray-200 px-2.5 py-1.5 text-xs font-medium text-gray-700 transition hover:bg-gray-50 dark:border-dark-700 dark:text-dark-200 dark:hover:bg-dark-700/60"
              >
                <input
                  type="checkbox"
                  :checked="onlyExclusive"
                  class="h-3.5 w-3.5 rounded border-gray-300 text-primary-600 focus:ring-primary-500"
                  @change="$emit('update:onlyExclusive', ($event.target as HTMLInputElement).checked)"
                />
                <span>{{ t('modelPlaza.commandBar.onlyExclusive') }}</span>
              </label>
              <label
                v-if="hasSubscriptionGroups"
                class="inline-flex cursor-pointer items-center gap-2 rounded-lg border border-gray-200 px-2.5 py-1.5 text-xs font-medium text-gray-700 transition hover:bg-gray-50 dark:border-dark-700 dark:text-dark-200 dark:hover:bg-dark-700/60"
              >
                <input
                  type="checkbox"
                  :checked="onlySubscription"
                  class="h-3.5 w-3.5 rounded border-gray-300 text-primary-600 focus:ring-primary-500"
                  @change="$emit('update:onlySubscription', ($event.target as HTMLInputElement).checked)"
                />
                <span>{{ t('modelPlaza.commandBar.onlySubscription') }}</span>
              </label>
            </div>
          </div>
        </div>
      </div>

      <!-- Healthy-only quick filter toggle (shown when passive health snapshot is available) -->
      <button
        v-if="hasHealthData"
        type="button"
        data-testid="plaza-healthy-only-toggle"
        class="inline-flex h-9 shrink-0 items-center gap-1.5 rounded-xl border px-3 text-xs font-medium transition"
        :class="
          onlyHealthy
            ? 'border-emerald-400/60 bg-emerald-50 text-emerald-700 dark:border-emerald-500/40 dark:bg-emerald-900/25 dark:text-emerald-300'
            : 'border-gray-200 bg-white text-gray-600 hover:bg-gray-50 dark:border-dark-700 dark:bg-dark-800 dark:text-dark-300 dark:hover:bg-dark-700'
        "
        :title="t('modelPlaza.commandBar.onlyHealthyHint')"
        @click="$emit('update:onlyHealthy', !onlyHealthy)"
      >
        <span
          class="h-2 w-2 rounded-full"
          :class="onlyHealthy ? 'animate-pulse bg-emerald-500' : 'bg-emerald-500/70'"
        />
        <span>{{ t('modelPlaza.commandBar.onlyHealthy') }}</span>
      </button>

      <!-- Live Peak Pricing toggle (when any visible group configures peak rates) -->
      <button
        v-if="hasPeakConfigured"
        type="button"
        data-testid="plaza-peak-toggle"
        class="inline-flex h-9 shrink-0 items-center gap-1.5 rounded-xl border px-3 text-xs font-medium transition"
        :class="
          realtimePeak
            ? 'border-amber-400/60 bg-amber-50 text-amber-800 dark:border-amber-500/40 dark:bg-amber-900/25 dark:text-amber-300'
            : 'border-gray-200 bg-white text-gray-600 hover:bg-gray-50 dark:border-dark-700 dark:bg-dark-800 dark:text-dark-300 dark:hover:bg-dark-700'
        "
        :title="t('modelPlaza.commandBar.peakToggleHint')"
        @click="$emit('update:realtimePeak', !realtimePeak)"
      >
        <span
          class="h-2 w-2 rounded-full"
          :class="
            anyPeakActiveNow
              ? 'animate-pulse bg-amber-500'
              : 'bg-emerald-500'
          "
        />
        <span>{{ realtimePeak ? t('modelPlaza.commandBar.livePeakPrice') : t('modelPlaza.commandBar.basePrice') }}</span>
      </button>

      <!-- Dual-paradigm View Switcher -->
      <div
        class="inline-flex h-9 shrink-0 items-center rounded-xl bg-gray-100 p-0.5 dark:bg-dark-800"
        role="tablist"
        :aria-label="t('modelPlaza.commandBar.viewSwitchLabel')"
      >
        <button
          type="button"
          role="tab"
          data-testid="plaza-view-models"
          :aria-selected="viewMode === 'models'"
          class="inline-flex h-8 items-center gap-1.5 rounded-lg px-3 text-xs font-semibold transition sm:text-sm"
          :class="
            viewMode === 'models'
              ? 'bg-primary-600 text-white shadow-sm'
              : 'text-gray-600 hover:text-gray-900 dark:text-dark-300 dark:hover:text-white'
          "
          @click="$emit('update:viewMode', 'models')"
        >
          <Icon name="layers" size="xs" class="h-3.5 w-3.5" />
          <span>{{ t('modelPlaza.views.models') }}</span>
        </button>
        <button
          type="button"
          role="tab"
          data-testid="plaza-view-groups"
          :aria-selected="viewMode === 'groups'"
          class="inline-flex h-8 items-center gap-1.5 rounded-lg px-3 text-xs font-semibold transition sm:text-sm"
          :class="
            viewMode === 'groups'
              ? 'bg-teal-600 text-white shadow-sm'
              : 'text-gray-600 hover:text-gray-900 dark:text-dark-300 dark:hover:text-white'
          "
          @click="$emit('update:viewMode', 'groups')"
        >
          <Icon name="grid" size="xs" class="h-3.5 w-3.5" />
          <span>{{ t('modelPlaza.views.groups') }}</span>
        </button>
      </div>
    </div>

    <!-- Active filter chips strip (only shown when popover filters are non-default) -->
    <div
      v-if="activeFilterCount > 0"
      class="mt-2 flex flex-wrap items-center gap-1.5 border-t border-gray-100 pt-2 text-xs dark:border-dark-800"
    >
      <span
        v-if="platform !== 'all'"
        class="inline-flex items-center gap-1 rounded-md bg-primary-50 px-2 py-0.5 font-medium text-primary-700 dark:bg-primary-900/30 dark:text-primary-300"
      >
        {{ t('modelPlaza.filters.platformLabel') }}: {{ platformLabel(platform) }}
        <button type="button" class="ml-0.5 hover:opacity-75" @click="$emit('update:platform', 'all')">
          <Icon name="x" size="xs" />
        </button>
      </span>
      <span
        v-if="billingMode !== 'all'"
        class="inline-flex items-center gap-1 rounded-md bg-primary-50 px-2 py-0.5 font-medium text-primary-700 dark:bg-primary-900/30 dark:text-primary-300"
      >
        {{ billingModeLabel(billingMode) }}
        <button type="button" class="ml-0.5 hover:opacity-75" @click="$emit('update:billingMode', 'all')">
          <Icon name="x" size="xs" />
        </button>
      </span>
      <span
        v-if="rateBucket !== 'all'"
        class="inline-flex items-center gap-1 rounded-md bg-primary-50 px-2 py-0.5 font-mono font-medium text-primary-700 dark:bg-primary-900/30 dark:text-primary-300"
      >
        {{ rateBucketLabel(rateBucket) }}
        <button type="button" class="ml-0.5 hover:opacity-75" @click="$emit('update:rateBucket', 'all')">
          <Icon name="x" size="xs" />
        </button>
      </span>
      <span
        v-if="onlyExclusive"
        class="inline-flex items-center gap-1 rounded-md bg-purple-50 px-2 py-0.5 font-medium text-purple-700 dark:bg-purple-900/30 dark:text-purple-300"
      >
        {{ t('modelPlaza.commandBar.onlyExclusive') }}
        <button type="button" class="ml-0.5 hover:opacity-75" @click="$emit('update:onlyExclusive', false)">
          <Icon name="x" size="xs" />
        </button>
      </span>
      <span
        v-if="onlySubscription"
        class="inline-flex items-center gap-1 rounded-md bg-violet-50 px-2 py-0.5 font-medium text-violet-700 dark:bg-violet-900/30 dark:text-violet-300"
      >
        {{ t('modelPlaza.commandBar.onlySubscription') }}
        <button type="button" class="ml-0.5 hover:opacity-75" @click="$emit('update:onlySubscription', false)">
          <Icon name="x" size="xs" />
        </button>
      </span>
      <button
        type="button"
        class="ml-auto text-xs font-medium text-gray-500 hover:text-gray-800 dark:text-dark-400 dark:hover:text-gray-200"
        @click="resetAllFilters"
      >
        {{ t('modelPlaza.commandBar.resetFilters') }}
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import PlatformIcon from '@/common/widgets/icons/PlatformIcon.vue'
import { platformLabel } from '@/core/utils/platformColors'
import {
  BILLING_MODE_IMAGE,
  BILLING_MODE_PER_REQUEST,
  BILLING_MODE_TOKEN,
  BILLING_MODE_VIDEO
} from '@/core/constants/channel'
import type { GroupPlatform } from '@/types'
import type { RateBucket } from '../utils/plazaPricing'

export type PlazaViewMode = 'models' | 'groups'
export type PlazaBillingFilter = 'all' | 'token' | 'image' | 'video' | 'per_request'

const props = defineProps<{
  search: string
  viewMode: PlazaViewMode
  platforms: string[]
  platform: string
  billingMode: PlazaBillingFilter
  rateBucket: RateBucket
  onlyExclusive: boolean
  onlySubscription: boolean
  onlyHealthy?: boolean
  hasHealthData?: boolean
  hasExclusiveGroups: boolean
  hasSubscriptionGroups: boolean
  hasPeakConfigured: boolean
  anyPeakActiveNow: boolean
  realtimePeak: boolean
  embedded?: boolean
}>()

const emit = defineEmits<{
  'update:search': [value: string]
  'update:viewMode': [value: PlazaViewMode]
  'update:platform': [value: string]
  'update:billingMode': [value: PlazaBillingFilter]
  'update:rateBucket': [value: RateBucket]
  'update:onlyExclusive': [value: boolean]
  'update:onlySubscription': [value: boolean]
  'update:onlyHealthy': [value: boolean]
  'update:realtimePeak': [value: boolean]
}>()

const { t } = useI18n()
const showFilterPopover = ref(false)
const popoverRef = ref<HTMLElement | null>(null)
const searchInputRef = ref<HTMLInputElement | null>(null)

const activeFilterCount = computed(() => {
  let count = 0
  if (props.platform !== 'all') count++
  if (props.billingMode !== 'all') count++
  if (props.rateBucket !== 'all') count++
  if (props.onlyExclusive) count++
  if (props.onlySubscription) count++
  return count
})

const billingModeOptions = computed<Array<{ value: PlazaBillingFilter; label: string }>>(() => [
  { value: 'all', label: t('modelPlaza.filters.all') },
  { value: BILLING_MODE_TOKEN, label: t('modelPlaza.modes.token') },
  { value: BILLING_MODE_IMAGE, label: t('modelPlaza.modes.image') },
  { value: BILLING_MODE_VIDEO, label: t('modelPlaza.modes.video') },
  { value: BILLING_MODE_PER_REQUEST, label: t('modelPlaza.modes.perRequest') }
])

const rateBucketOptions = computed<Array<{ value: RateBucket; label: string }>>(() => [
  { value: 'all', label: t('modelPlaza.filters.all') },
  { value: 'lte05', label: '≤ 0.5x' },
  { value: 'lte10', label: '≤ 1.0x' },
  { value: 'gt10', label: '> 1.0x' }
])

function billingModeLabel(mode: PlazaBillingFilter): string {
  return billingModeOptions.value.find((o) => o.value === mode)?.label ?? mode
}

function rateBucketLabel(bucket: RateBucket): string {
  return rateBucketOptions.value.find((o) => o.value === bucket)?.label ?? bucket
}

function pillClass(active: boolean): string {
  return active
    ? 'bg-primary-600 text-white shadow-sm'
    : 'bg-gray-100 text-gray-700 hover:bg-gray-200 dark:bg-dark-700 dark:text-dark-200 dark:hover:bg-dark-600'
}

function resetAllFilters() {
  emit('update:platform', 'all')
  emit('update:billingMode', 'all')
  emit('update:rateBucket', 'all')
  emit('update:onlyExclusive', false)
  emit('update:onlySubscription', false)
}

function onSearchEscape() {
  if (props.search) {
    emit('update:search', '')
  } else {
    searchInputRef.value?.blur()
  }
}

function handleGlobalKeydown(e: KeyboardEvent) {
  if (e.key === '/' && !e.ctrlKey && !e.metaKey && !e.altKey) {
    const target = e.target as HTMLElement | null
    const tag = target?.tagName?.toLowerCase()
    if (tag === 'input' || tag === 'textarea' || tag === 'select' || target?.isContentEditable) {
      return
    }
    e.preventDefault()
    searchInputRef.value?.focus()
  } else if (e.key === 'Escape' && showFilterPopover.value) {
    showFilterPopover.value = false
  }
}

function handleOutsideClick(e: MouseEvent) {
  if (!showFilterPopover.value) return
  const target = e.target as Node | null
  if (popoverRef.value && target && !popoverRef.value.contains(target)) {
    showFilterPopover.value = false
  }
}

onMounted(() => {
  document.addEventListener('keydown', handleGlobalKeydown)
  document.addEventListener('click', handleOutsideClick)
})

onUnmounted(() => {
  document.removeEventListener('keydown', handleGlobalKeydown)
  document.removeEventListener('click', handleOutsideClick)
})
</script>
