<template>
  <section
    data-testid="plaza-group-detail-pane"
    class="min-w-0 flex-1 overflow-hidden rounded-2xl border bg-white shadow-card dark:bg-dark-800/50"
    :class="platformBorderStrongClass(group.platform)"
  >
    <!-- Group Header -->
    <header class="border-b border-gray-100 bg-gray-50/50 px-5 py-4 dark:border-dark-700/60 dark:bg-dark-900/30">
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div class="min-w-0 flex-1 space-y-2">
          <div class="flex flex-wrap items-center gap-2">
            <GroupBadge
              :name="group.name"
              :platform="group.platform as GroupPlatform"
              :subscription-type="(group.subscription_type || 'standard') as SubscriptionType"
              :rate-multiplier="group.rate_multiplier"
              :user-rate-multiplier="group.user_rate_multiplier ?? null"
              :peak-rate-enabled="group.peak_rate_enabled"
              :peak-start="group.peak_start"
              :peak-end="group.peak_end"
              :peak-rate-multiplier="group.peak_rate_multiplier"
              always-show-rate
            />
            <span
              v-if="group.is_exclusive"
              class="inline-flex items-center gap-1 rounded-md bg-purple-50 px-2 py-0.5 text-xs font-medium text-purple-600 dark:bg-purple-900/20 dark:text-purple-400"
            >
              <Icon name="shield" size="xs" class="h-3 w-3" />
              {{ t('modelPlaza.badges.exclusive') }}
            </span>
            <span
              v-if="group.subscription_type === 'subscription'"
              class="inline-flex items-center rounded-md bg-violet-50 px-2 py-0.5 text-xs font-medium text-violet-600 dark:bg-violet-900/20 dark:text-violet-400"
            >
              {{ t('modelPlaza.badges.subscription') }}
            </span>

            <!-- Live Peak Status Pill -->
            <span
              v-if="group.peak_rate_enabled && peakWindowText"
              class="inline-flex items-center gap-1.5 rounded-md px-2 py-0.5 text-xs font-medium"
              :class="
                rateStatus.isPeakActive
                  ? 'bg-amber-50 text-amber-700 ring-1 ring-inset ring-amber-500/25 dark:bg-amber-900/30 dark:text-amber-300'
                  : 'bg-emerald-50 text-emerald-700 ring-1 ring-inset ring-emerald-500/20 dark:bg-emerald-900/25 dark:text-emerald-300'
              "
            >
              <span
                class="h-1.5 w-1.5 rounded-full"
                :class="rateStatus.isPeakActive ? 'animate-pulse bg-amber-500' : 'bg-emerald-500'"
              />
              <span>
                {{
                  rateStatus.isPeakActive
                    ? t('modelPlaza.peak.activeDetail', { multiplier: group.peak_rate_multiplier })
                    : t('modelPlaza.peak.offPeakDetail')
                }}
              </span>
              <span class="font-mono text-[11px] opacity-80">· {{ peakWindowText }}</span>
            </span>
            <span
              v-else-if="hasModelTimePricingInGroup"
              data-testid="plaza-group-time-pricing-pill"
              class="inline-flex items-center gap-1.5 rounded-md bg-sky-50 px-2 py-0.5 text-xs font-medium text-sky-700 ring-1 ring-inset ring-sky-500/20 dark:bg-sky-900/25 dark:text-sky-300"
            >
              <span class="h-1.5 w-1.5 rounded-full bg-sky-500" />
              <span>{{ t('modelPlaza.peak.timePricingGroupBadge') }}</span>
            </span>

            <!-- Group Passive Health Summary Pill -->
            <PlazaHealthBadge
              v-if="groupHealth"
              :status="groupHealth.status"
              size="md"
              :success-rate="groupHealth.success_rate"
              :p50-ttft-ms="groupHealth.p50_ttft_ms"
            />
            <span
              v-if="groupAlertCount > 0"
              class="inline-flex items-center rounded-md bg-amber-50 px-2 py-0.5 text-[11px] font-medium text-amber-700 dark:bg-amber-900/25 dark:text-amber-300"
            >
              {{ t('modelPlaza.health.groupAlerts', { count: groupAlertCount }) }}
            </span>
          </div>

          <p v-if="group.description" class="text-sm text-gray-600 dark:text-dark-300">
            {{ group.description }}
          </p>
        </div>

        <!-- Quick Connect / Create Key CTA -->
        <button
          type="button"
          data-testid="plaza-detail-create-key"
          class="inline-flex shrink-0 items-center gap-1.5 rounded-xl bg-gradient-to-r from-primary-500 to-primary-600 px-3.5 py-2 text-xs font-semibold text-white shadow-sm transition hover:from-primary-600 hover:to-primary-700 sm:text-sm"
          @click="$emit('quickConnect', group, filteredModels[0] ?? null)"
        >
          <Icon name="plus" size="xs" />
          <span>{{ t('modelPlaza.workbench.bindGroupCreateKey') }}</span>
        </button>
      </div>
    </header>

    <!-- Group Inner Toolbar: Local Search + Modality Sub-tabs + Official Price Toggle -->
    <div class="flex flex-wrap items-center justify-between gap-2.5 border-b border-gray-100 px-5 py-2.5 dark:border-dark-700/60">
      <div class="flex flex-wrap items-center gap-2">
        <!-- Group-inner search -->
        <div class="relative w-48 sm:w-56">
          <Icon
            name="search"
            size="xs"
            class="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-gray-400 dark:text-dark-400"
          />
          <input
            v-model="localSearch"
            type="text"
            data-testid="plaza-detail-search"
            :placeholder="t('modelPlaza.workbench.innerSearchPlaceholder')"
            class="h-8 w-full rounded-lg border border-gray-200 bg-gray-50/80 pl-8 pr-7 text-xs text-gray-900 placeholder:text-gray-400 focus:border-primary-500 focus:bg-white focus:outline-none dark:border-dark-700 dark:bg-dark-800 dark:text-white dark:placeholder:text-dark-400"
          />
          <button
            v-if="localSearch"
            type="button"
            class="absolute right-2 top-1/2 -translate-y-1/2 text-gray-400 hover:text-gray-600"
            @click="localSearch = ''"
          >
            <Icon name="x" size="xs" />
          </button>
        </div>

        <!-- Modality tabs (only when group contains multiple billing modes) -->
        <div v-if="availableModes.length > 1" class="inline-flex flex-wrap items-center rounded-lg bg-gray-100 p-0.5 text-xs dark:bg-dark-800">
          <button
            v-for="tab in modeTabs"
            :key="tab.value"
            type="button"
            class="rounded-md px-2 py-1 font-medium transition"
            :class="
              localMode === tab.value
                ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-white'
                : 'text-gray-500 hover:text-gray-800 dark:text-dark-400 dark:hover:text-gray-200'
            "
            @click="localMode = tab.value"
          >
            {{ tab.label }}
          </button>
        </div>
      </div>

      <!-- Right controls: model count + Official price column toggle -->
      <div class="flex items-center gap-3">
        <span class="font-mono text-xs text-gray-400 dark:text-dark-400">
          {{ t('modelPlaza.workbench.modelCount', { count: filteredModels.length }) }}
        </span>
        <button
          type="button"
          data-testid="plaza-toggle-official-cols"
          class="inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1 text-xs font-medium transition"
          :class="
            showOfficialColumns
              ? 'border-primary-300 bg-primary-50 text-primary-700 dark:border-primary-500/40 dark:bg-primary-900/25 dark:text-primary-300'
              : 'border-gray-200 bg-white text-gray-600 hover:bg-gray-50 dark:border-dark-700 dark:bg-dark-800 dark:text-dark-300'
          "
          @click="showOfficialColumns = !showOfficialColumns"
        >
          <Icon :name="showOfficialColumns ? 'eye' : 'eyeOff'" size="xs" />
          <span>{{ t('modelPlaza.workbench.showOfficialPrice') }}</span>
        </button>
      </div>
    </div>

    <!-- Single-Group Pricing Table -->
    <div>
      <PlazaModelPricingTable
        v-if="visibleModels.length > 0"
        :models="visibleModels"
        :group-id="group.id"
        :group-name="group.name"
        :health="health ?? null"
        :platform="group.platform"
        :rate-multiplier="group.rate_multiplier"
        :user-rate-multiplier="group.user_rate_multiplier ?? null"
        :realtime-peak-multiplier="rateStatus.peakMultiplier"
        :peak-rate-enabled="group.peak_rate_enabled"
        :peak-start="group.peak_start"
        :peak-end="group.peak_end"
        :peak-rate-multiplier="group.peak_rate_multiplier"
        :realtime-peak="realtimePeak"
        :server-utc-offset="serverUtcOffset"
        :image-rate-independent="group.image_rate_independent"
        :image-rate-multiplier="group.image_rate_multiplier"
        :video-rate-independent="group.video_rate_independent"
        :video-rate-multiplier="group.video_rate_multiplier"
        :show-official="showOfficialColumns"
        :show-quick-connect="true"
        @quick-connect="$emit('quickConnect', group, $event)"
        @inspect-health="(id, gn, mn) => $emit('inspectHealth', id, gn, mn)"
      />
      <p v-else class="px-5 py-10 text-center text-sm text-gray-400 dark:text-dark-500">
        {{ localSearch || localMode !== 'all' ? t('modelPlaza.noSearchResult') : t('modelPlaza.detail.noModels') }}
      </p>

      <!-- Progressive windowing for huge composite groups (> 60 models) -->
      <div
        v-if="filteredModels.length > visibleLimit"
        class="flex flex-wrap items-center justify-center gap-3 border-t border-gray-100 bg-gray-50/70 px-4 py-3 text-xs dark:border-dark-700/60 dark:bg-dark-900/40"
      >
        <span class="text-gray-500 dark:text-dark-400">
          {{ t('modelPlaza.catalog.showingCount', { shown: visibleModels.length, total: filteredModels.length }) }}
        </span>
        <button
          type="button"
          class="rounded-lg border border-gray-200 bg-white px-3 py-1.5 font-semibold text-gray-700 transition hover:bg-gray-50 dark:border-dark-600 dark:bg-dark-800 dark:text-dark-200 dark:hover:bg-dark-700"
          @click="visibleLimit += 60"
        >
          {{ t('modelPlaza.catalog.loadMore', { count: Math.min(60, filteredModels.length - visibleLimit) }) }}
        </button>
        <button
          type="button"
          class="text-xs font-medium text-primary-600 hover:underline dark:text-primary-400"
          @click="visibleLimit = filteredModels.length"
        >
          {{ t('modelPlaza.catalog.showAll') }}
        </button>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import GroupBadge from '@/common/widgets/data/GroupBadge.vue'
import PlazaHealthBadge from './PlazaHealthBadge.vue'
import PlazaModelPricingTable from './PlazaModelPricingTable.vue'
import { platformBorderStrongClass } from '@/core/utils/platformColors'
import { formatPeakRateWindow, hasPeakRate, serverTimezoneLabel } from '@/core/utils/peak-rate'
import {
  BILLING_MODE_IMAGE,
  BILLING_MODE_PER_REQUEST,
  BILLING_MODE_TOKEN,
  BILLING_MODE_VIDEO
} from '@/core/constants/channel'
import type { GroupPlatform, SubscriptionType } from '@/types'
import type {
  ModelPlazaGroup,
  PlazaHealthSnapshot,
  PlazaModel
} from '../../data/datasources/modelPlazaDatasource'
import { effectiveGroupDisplayRate, hasModelTimePricing, matchesPlazaMode, modelBillingMode, supportsVideo } from '../utils/plazaPricing'
import { lookupGroupHealth } from '../utils/plazaHealth'

const props = defineProps<{
  group: ModelPlazaGroup
  health?: PlazaHealthSnapshot | null
  realtimePeak: boolean
  serverUtcOffset?: string | null
}>()

defineEmits<{
  quickConnect: [group: ModelPlazaGroup, model: PlazaModel | null]
  inspectHealth: [groupId: number, groupName: string, modelName: string]
}>()

const { t } = useI18n()

const localSearch = ref('')
const localMode = ref<'all' | 'token' | 'image' | 'video' | 'per_request'>('all')
const showOfficialColumns = ref(true)
const visibleLimit = ref(60)

onMounted(() => {
  // Default official columns ON for wide viewports (>= 1280px), OFF for compact screens
  if (typeof window !== 'undefined' && window.innerWidth < 1280) {
    showOfficialColumns.value = false
  }
})

watch(
  () => props.group.id,
  () => {
    localSearch.value = ''
    localMode.value = 'all'
    visibleLimit.value = 60
  }
)

const groupHealth = computed(() => lookupGroupHealth(props.health, props.group.id))
const groupAlertCount = computed(() => {
  if (!groupHealth.value) return 0
  return (groupHealth.value.degraded_models ?? 0) + (groupHealth.value.unhealthy_models ?? 0)
})

const rateStatus = computed(() =>
  effectiveGroupDisplayRate(props.group, {
    realtimePeak: props.realtimePeak,
    serverUtcOffset: props.serverUtcOffset
  })
)

const peakWindowText = computed(() => {
  if (!hasPeakRate(props.group)) return ''
  return formatPeakRateWindow(props.group, serverTimezoneLabel(props.serverUtcOffset))
})

const hasModelTimePricingInGroup = computed(() =>
  props.group.models.some(
    (m) => modelBillingMode(m) === BILLING_MODE_TOKEN && hasModelTimePricing(m)
  )
)

const availableModes = computed(() => {
  const set = new Set<string>()
  for (const m of props.group.models) {
    if (m.pricing || !supportsVideo(m)) set.add(modelBillingMode(m))
    if (supportsVideo(m)) set.add(BILLING_MODE_VIDEO)
  }
  return [...set]
})

watch(availableModes, (available) => {
  if (!available.includes(localMode.value)) localMode.value = 'all'
})

const modeTabs = computed(() => {
  const tabs: Array<{ value: 'all' | 'token' | 'image' | 'video' | 'per_request'; label: string }> = [
    { value: 'all', label: t('modelPlaza.filters.all') }
  ]
  if (availableModes.value.includes(BILLING_MODE_TOKEN)) {
    tabs.push({ value: BILLING_MODE_TOKEN, label: t('modelPlaza.modes.token') })
  }
  if (availableModes.value.includes(BILLING_MODE_IMAGE)) {
    tabs.push({ value: BILLING_MODE_IMAGE, label: t('modelPlaza.modes.image') })
  }
  if (availableModes.value.includes(BILLING_MODE_VIDEO)) {
    tabs.push({ value: BILLING_MODE_VIDEO, label: t('modelPlaza.modes.video') })
  }
  if (availableModes.value.includes(BILLING_MODE_PER_REQUEST)) {
    tabs.push({ value: BILLING_MODE_PER_REQUEST, label: t('modelPlaza.modes.perRequest') })
  }
  return tabs
})

const filteredModels = computed(() => {
  let list = props.group.models
  if (localMode.value !== 'all') {
    list = list.filter((m) => matchesPlazaMode(m, localMode.value))
  }
  const q = localSearch.value.trim().toLowerCase()
  if (q) {
    list = list.filter((m) => m.name.toLowerCase().includes(q))
  }
  return list
})

const visibleModels = computed(() => filteredModels.value.slice(0, visibleLimit.value))
</script>
