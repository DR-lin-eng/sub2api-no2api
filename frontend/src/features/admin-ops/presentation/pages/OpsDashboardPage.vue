<template>
  <component :is="isFullscreen ? 'div' : AppLayout" :class="isFullscreen ? 'flex min-h-screen flex-col justify-center bg-gray-50 dark:bg-dark-950' : ''">
    <div :class="[isFullscreen ? 'p-4 md:p-6' : '', 'space-y-6 pb-12']">
      <div
        v-if="errorMessage"
        class="rounded-2xl bg-red-50 p-4 text-sm text-red-600 dark:bg-red-900/20 dark:text-red-400"
      >
        {{ errorMessage }}
      </div>

      <OpsDashboardSkeleton v-if="loading && !hasLoadedOnce" :fullscreen="isFullscreen" />

      <template v-else-if="opsEnabled">
        <!-- Sticky Anchor Navigation Bar (hidden in fullscreen) -->
        <OpsAnchorNav
          v-if="!isFullscreen"
          :items="anchorNavItems"
          :active-id="activeSectionId"
          :all-secondary-expanded="allSecondaryExpanded"
          @navigate="navigateToSection"
          @expand-all="expandAllSections"
          @focus-core="focusCoreSections"
        />

        <!-- 1) Core Section: Health & Metrics Overview (always expanded) -->
        <section id="ops-overview" class="scroll-mt-32">
          <OpsDashboardHeader
            :overview="overview"
            :platform="platform"
            :group-id="groupId"
            :time-range="timeRange"
            :query-mode="queryMode"
            :loading="loading"
            :last-updated="lastUpdated"
            :thresholds="metricThresholds"
            :auto-refresh-enabled="autoRefreshEnabled"
            :auto-refresh-countdown="autoRefreshCountdown"
            :fullscreen="isFullscreen"
            :custom-start-time="customStartTime"
            :custom-end-time="customEndTime"
            @update:time-range="onTimeRangeChange"
            @update:platform="onPlatformChange"
            @update:group="onGroupChange"
            @update:query-mode="onQueryModeChange"
            @update:custom-time-range="onCustomTimeRangeChange"
            @refresh="fetchData"
            @open-request-details="handleOpenRequestDetails"
            @open-error-details="openErrorDetails"
            @open-settings="showSettingsDialog = true"
            @open-alert-rules="showAlertRulesCard = true"
            @enter-fullscreen="enterFullscreen"
            @exit-fullscreen="exitFullscreen"
          />
        </section>

        <!-- 2) Core Section: Error Trend (elevated directly under Overview, expanded by default) -->
        <template v-if="showErrorTrend">
          <div v-if="isFullscreen" id="ops-error-trend" class="h-[340px]">
            <OpsErrorTrendChart
              :points="errorTrend?.points ?? []"
              :loading="loadingErrorTrend"
              :time-range="timeRange"
              @open-request-errors="openErrorDetails('request')"
              @open-upstream-errors="openErrorDetails('upstream')"
            />
          </div>
          <OpsCollapsibleSection
            v-else
            id="ops-error-trend"
            v-model="sectionExpanded.errorTrend"
            :title="t('admin.ops.sections.errorTrend')"
            :description="t('admin.ops.tooltips.errorTrend')"
            icon="trendingUp"
            accent="rose"
          >
            <div class="h-[320px]">
              <OpsErrorTrendChart
                embedded
                :points="errorTrend?.points ?? []"
                :loading="loadingErrorTrend"
                :time-range="timeRange"
                @open-request-errors="openErrorDetails('request')"
                @open-upstream-errors="openErrorDetails('upstream')"
              />
            </div>
          </OpsCollapsibleSection>
        </template>

        <!-- 3) Secondary Section: Concurrency, Throughput & Network Bandwidth -->
        <template v-if="hasTrafficSection">
          <div v-if="isFullscreen" id="ops-traffic" class="space-y-6">
            <div v-if="showPrimaryPanels" class="grid grid-cols-1 gap-6 xl:grid-cols-4">
              <div v-if="showConcurrency" class="min-h-[360px]" :class="primaryPanelGridClass">
                <OpsConcurrencyCard :platform-filter="platform" :group-id-filter="groupId" :refresh-token="dashboardRefreshToken" />
              </div>
              <div v-if="showSwitchRateTrend" class="h-[360px]" :class="primaryPanelGridClass">
                <OpsSwitchRateTrendChart
                  :points="switchTrend?.points ?? []"
                  :loading="loadingSwitchTrend"
                  :time-range="switchTrendTimeRange"
                  :fullscreen="isFullscreen"
                />
              </div>
              <div v-if="showThroughputTrend" class="h-[360px]" :class="throughputPanelGridClass">
                <OpsThroughputTrendChart
                  :points="throughputTrend?.points ?? []"
                  :by-platform="throughputTrend?.by_platform ?? []"
                  :top-groups="throughputTrend?.top_groups ?? []"
                  :loading="loadingTrend"
                  :time-range="timeRange"
                  :fullscreen="isFullscreen"
                  @select-platform="handleThroughputSelectPlatform"
                  @select-group="handleThroughputSelectGroup"
                  @open-details="handleOpenRequestDetails"
                />
              </div>
            </div>
            <div v-if="showNetworkBandwidth" class="h-[340px]">
              <OpsNetworkBandwidthChart
                :points="networkBandwidthTrend?.points ?? []"
                :interfaces="overview?.system_metrics?.network_interfaces ?? []"
                :loading="loadingNetworkBandwidth"
                :time-range="timeRange"
              />
            </div>
          </div>

          <OpsCollapsibleSection
            v-else
            id="ops-traffic"
            v-model="sectionExpanded.traffic"
            :title="t('admin.ops.sections.traffic')"
            :description="t('admin.ops.sections.trafficDesc')"
            icon="chartBar"
          >
            <div class="space-y-4">
              <div v-if="showPrimaryPanels" class="grid grid-cols-1 gap-4 xl:grid-cols-4">
                <div v-if="showConcurrency" class="min-h-[340px]" :class="primaryPanelGridClass">
                  <OpsConcurrencyCard :platform-filter="platform" :group-id-filter="groupId" :refresh-token="dashboardRefreshToken" />
                </div>
                <div v-if="showSwitchRateTrend" class="h-[340px]" :class="primaryPanelGridClass">
                  <OpsSwitchRateTrendChart
                    :points="switchTrend?.points ?? []"
                    :loading="loadingSwitchTrend"
                    :time-range="switchTrendTimeRange"
                    :fullscreen="isFullscreen"
                  />
                </div>
                <div v-if="showThroughputTrend" class="h-[340px]" :class="throughputPanelGridClass">
                  <OpsThroughputTrendChart
                    :points="throughputTrend?.points ?? []"
                    :by-platform="throughputTrend?.by_platform ?? []"
                    :top-groups="throughputTrend?.top_groups ?? []"
                    :loading="loadingTrend"
                    :time-range="timeRange"
                    :fullscreen="isFullscreen"
                    @select-platform="handleThroughputSelectPlatform"
                    @select-group="handleThroughputSelectGroup"
                    @open-details="handleOpenRequestDetails"
                  />
                </div>
              </div>

              <div v-if="showNetworkBandwidth" class="h-[340px]">
                <OpsNetworkBandwidthChart
                  :points="networkBandwidthTrend?.points ?? []"
                  :interfaces="overview?.system_metrics?.network_interfaces ?? []"
                  :loading="loadingNetworkBandwidth"
                  :time-range="timeRange"
                />
              </div>
            </div>
          </OpsCollapsibleSection>
        </template>

        <!-- 4) Secondary Section: Latency Histogram & Error Distribution -->
        <template v-if="hasAnalysisSection">
          <div v-if="isFullscreen" id="ops-analysis" class="grid grid-cols-1 gap-6" :class="analysisPanelGridClass">
            <OpsLatencyChart v-if="showLatencyHistogram" :latency-data="latencyHistogram" :loading="loadingLatency" />
            <OpsErrorDistributionChart
              v-if="showErrorDistribution"
              :data="errorDistribution"
              :loading="loadingErrorDistribution"
              @open-details="openErrorDetails('request')"
            />
          </div>

          <OpsCollapsibleSection
            v-else
            id="ops-analysis"
            v-model="sectionExpanded.analysis"
            :title="t('admin.ops.sections.analysis')"
            :description="t('admin.ops.sections.analysisDesc')"
            icon="clock"
          >
            <div class="grid grid-cols-1 gap-4" :class="analysisPanelGridClass">
              <OpsLatencyChart v-if="showLatencyHistogram" :latency-data="latencyHistogram" :loading="loadingLatency" />
              <OpsErrorDistributionChart
                v-if="showErrorDistribution"
                :data="errorDistribution"
                :loading="loadingErrorDistribution"
                @open-details="openErrorDetails('request')"
              />
            </div>
          </OpsCollapsibleSection>
        </template>

        <!-- 5) Secondary Section: Workload & Account Insights -->
        <OpsCollapsibleSection
          v-if="!isFullscreen && hasInsightsSection"
          id="ops-insights"
          v-model="sectionExpanded.insights"
          :title="t('admin.ops.sections.insights')"
          :description="t('admin.ops.sections.insightsDesc')"
          icon="sparkles"
        >
          <div class="space-y-4">
            <OpsImageGenerationStatsCard
              v-if="showImageGenerationStats"
              :time-range="timeRange"
              :custom-start-time="customStartTime"
              :custom-end-time="customEndTime"
              :platform-filter="platform"
              :group-id-filter="groupId"
              :refresh-token="dashboardRefreshToken"
            />
            <OpsOpenAITokenStatsCard
              v-if="showOpenAITokenStats"
              :platform-filter="platform"
              :group-id-filter="groupId"
              :refresh-token="dashboardRefreshToken"
            />
            <OpsUserUsageStatsCard
              v-if="showUserUsageStats"
              :platform-filter="platform"
              :group-id-filter="groupId"
              :refresh-token="dashboardRefreshToken"
            />
            <OpsOAuthPlanExpiryDistributionCard
              v-if="showOAuthPlanExpiryDistribution"
              :platform-filter="platform"
              :group-id-filter="groupId"
              :refresh-token="dashboardRefreshToken"
            />
          </div>
        </OpsCollapsibleSection>

        <!-- 6) Secondary Section: Alert Events -->
        <OpsCollapsibleSection
          v-if="!isFullscreen && showAlertEvents"
          id="ops-alerts"
          v-model="sectionExpanded.alerts"
          :title="t('admin.ops.sections.alerts')"
          :description="t('admin.ops.sections.alertsDesc')"
          icon="bell"
        >
          <OpsAlertEventsCard />
        </OpsCollapsibleSection>

        <!-- 7) Secondary Section: System Logs -->
        <OpsCollapsibleSection
          v-if="!isFullscreen && showSystemLogs"
          id="ops-logs"
          v-model="sectionExpanded.logs"
          :title="t('admin.ops.sections.logs')"
          :description="t('admin.ops.sections.logsDesc')"
          icon="document"
        >
          <OpsSystemLogTable
            :platform-filter="platform"
            :refresh-token="dashboardRefreshToken"
          />
        </OpsCollapsibleSection>
      </template>

      <!-- Settings Dialog (hidden in fullscreen mode) -->
      <template v-if="!isFullscreen">
        <OpsSettingsDialog :show="showSettingsDialog" @close="showSettingsDialog = false" @saved="onSettingsSaved" />

        <BaseDialog :show="showAlertRulesCard" :title="t('admin.ops.alertRules.title')" width="extra-wide" @close="showAlertRulesCard = false">
          <OpsAlertRulesCard />
        </BaseDialog>

        <OpsErrorDetailsDialog
          :show="showErrorDetails"
          :time-range="timeRange"
          :custom-start-time="customStartTime"
          :custom-end-time="customEndTime"
          :platform="platform"
          :group-id="groupId"
          :error-type="errorDetailsType"
          @update:show="showErrorDetails = $event"
          @openErrorDetail="openError"
        />

        <OpsErrorDetailDialog v-model:show="showErrorModal" :error-id="selectedErrorId" :error-type="errorDetailsType" />

        <OpsRequestDetailsDialog
          v-model="showRequestDetails"
          :time-range="timeRange"
          :preset="requestDetailsPreset"
          :platform="platform"
          :group-id="groupId"
          @openErrorDetail="openError"
        />
      </template>
    </div>
  </component>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { useDebounceFn, useIntervalFn } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import AppLayout from '@/common/widgets/layout/AppLayout.vue'
import BaseDialog from '@/common/widgets/feedback/BaseDialog.vue'
import {
  type OpsDashboardOverview,
  type OpsErrorDistributionResponse,
  type OpsErrorTrendResponse,
  type OpsLatencyHistogramResponse,
  type OpsNetworkBandwidthQueryParams,
  type OpsNetworkBandwidthTrendResponse,
  type OpsThroughputTrendResponse
} from '@/features/admin-ops/data/dtos/opsDashboardDtos'
import type {
  OpsAdvancedSettings,
  OpsMetricThresholds
} from '@/features/admin-ops/data/dtos/opsSettingsDtos'
import {
  getDashboardOverview,
  getDashboardSnapshotV2,
  getErrorDistribution,
  getErrorTrend,
  getLatencyHistogram,
  getNetworkBandwidthTrend,
  getSwitchTrend,
  getThroughputTrend
} from '@/features/admin-ops/data/datasources/opsDashboardQueries'
import {
  getAdvancedSettings,
  getMetricThresholds,
  getSettingsSnapshot
} from '@/features/admin-ops/data/datasources/opsSettingsQueries'
import { useAppStore } from '@/core/stores/appStore'
import { useAdminSettingsStore } from '@/features/admin-settings/adminSettingsStore'
import OpsDashboardHeader from '../widgets/OpsDashboardHeader.vue'
import OpsAnchorNav, { type OpsAnchorItem } from '../widgets/OpsAnchorNav.vue'
import OpsCollapsibleSection from '../widgets/OpsCollapsibleSection.vue'
import OpsDashboardSkeleton from '../widgets/OpsDashboardSkeleton.vue'
import OpsConcurrencyCard from '../widgets/OpsConcurrencyCard.vue'
import OpsErrorDetailDialog from '../widgets/OpsErrorDetailDialog.vue'
import OpsErrorDistributionChart from '../widgets/OpsErrorDistributionChart.vue'
import OpsErrorDetailsDialog from '../widgets/OpsErrorDetailsDialog.vue'
import OpsErrorTrendChart from '../widgets/OpsErrorTrendChart.vue'
import OpsLatencyChart from '../widgets/OpsLatencyChart.vue'
import OpsNetworkBandwidthChart from '../widgets/OpsNetworkBandwidthChart.vue'
import OpsImageGenerationStatsCard from '../widgets/OpsImageGenerationStatsCard.vue'
import OpsThroughputTrendChart from '../widgets/OpsThroughputTrendChart.vue'
import OpsSwitchRateTrendChart from '../widgets/OpsSwitchRateTrendChart.vue'
import OpsAlertEventsCard from '../widgets/OpsAlertEventsCard.vue'
import OpsOpenAITokenStatsCard from '../widgets/OpsOpenAITokenStatsCard.vue'
import OpsUserUsageStatsCard from '../widgets/OpsUserUsageStatsCard.vue'
import OpsOAuthPlanExpiryDistributionCard from '../widgets/OpsOAuthPlanExpiryDistributionCard.vue'
import OpsSystemLogTable from '../widgets/OpsSystemLogTable.vue'
import OpsRequestDetailsDialog from '../widgets/OpsRequestDetailsDialog.vue'
import type { OpsRequestDetailsPreset } from '../opsTypeSignals'
import OpsSettingsDialog from '../widgets/OpsSettingsDialog.vue'
import OpsAlertRulesCard from '../widgets/OpsAlertRulesCard.vue'

const route = useRoute()
const router = useRouter()
const appStore = useAppStore()
const adminSettingsStore = useAdminSettingsStore()
const { t } = useI18n()

const opsEnabled = computed(() => adminSettingsStore.opsMonitoringEnabled)

type TimeRange = '5m' | '30m' | '1h' | '6h' | '24h' | 'custom'
const allowedTimeRanges = new Set<TimeRange>(['5m', '30m', '1h', '6h', '24h', 'custom'])

type QueryMode = 'auto' | 'raw' | 'preagg'
const allowedQueryModes = new Set<QueryMode>(['auto', 'raw', 'preagg'])

const loading = ref(true)
const hasLoadedOnce = ref(false)
const errorMessage = ref('')
const lastUpdated = ref<Date | null>(new Date())

const timeRange = ref<TimeRange>('1h')
const platform = ref<string>('')
const groupId = ref<number | null>(null)
const queryMode = ref<QueryMode>('auto')
const customStartTime = ref<string | null>(null)
const customEndTime = ref<string | null>(null)
const switchTrendTimeRange = '5h' as const

const QUERY_KEYS = {
  timeRange: 'tr',
  platform: 'platform',
  groupId: 'group_id',
  queryMode: 'mode',
  fullscreen: 'fullscreen',

  // Deep links
  openErrorDetails: 'open_error_details',
  errorType: 'error_type',
  alertRuleId: 'alert_rule_id',
  openAlertRules: 'open_alert_rules'
} as const

const isApplyingRouteQuery = ref(false)
const isSyncingRouteQuery = ref(false)

// Fullscreen mode
const isFullscreen = computed(() => {
  const val = route.query[QUERY_KEYS.fullscreen]
  return val === '1' || val === 'true'
})

function exitFullscreen() {
  const nextQuery = { ...route.query }
  delete nextQuery[QUERY_KEYS.fullscreen]
  router.replace({ query: nextQuery })
}

function enterFullscreen() {
  const nextQuery = { ...route.query, [QUERY_KEYS.fullscreen]: '1' }
  router.replace({ query: nextQuery })
}

function handleKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape' && isFullscreen.value) {
    exitFullscreen()
  }
}

let dashboardFetchController: AbortController | null = null
let dashboardFetchSeq = 0

function isCanceledRequest(err: unknown): boolean {
  return (
    !!err &&
    typeof err === 'object' &&
    'code' in err &&
    (err as Record<string, unknown>).code === 'ERR_CANCELED'
  )
}

function abortDashboardFetch() {
  if (dashboardFetchController) {
    dashboardFetchController.abort()
    dashboardFetchController = null
  }
}

const readQueryString = (key: string): string => {
  const value = route.query[key]
  if (typeof value === 'string') return value
  if (Array.isArray(value) && typeof value[0] === 'string') return value[0]
  return ''
}

const readQueryNumber = (key: string): number | null => {
  const raw = readQueryString(key)
  if (!raw) return null
  const n = Number.parseInt(raw, 10)
  return Number.isFinite(n) ? n : null
}

const applyRouteQueryToState = () => {
  const nextTimeRange = readQueryString(QUERY_KEYS.timeRange)
  if (nextTimeRange && allowedTimeRanges.has(nextTimeRange as TimeRange)) {
    timeRange.value = nextTimeRange as TimeRange
  }

  platform.value = readQueryString(QUERY_KEYS.platform) || ''

  const groupIdRaw = readQueryNumber(QUERY_KEYS.groupId)
  groupId.value = typeof groupIdRaw === 'number' && groupIdRaw > 0 ? groupIdRaw : null

  const nextMode = readQueryString(QUERY_KEYS.queryMode)
  if (nextMode && allowedQueryModes.has(nextMode as QueryMode)) {
    queryMode.value = nextMode as QueryMode
  } else {
    const fallback = adminSettingsStore.opsQueryModeDefault || 'auto'
    queryMode.value = allowedQueryModes.has(fallback as QueryMode) ? (fallback as QueryMode) : 'auto'
  }

  // Deep links
  const openRules = readQueryString(QUERY_KEYS.openAlertRules)
  if (openRules === '1' || openRules === 'true') {
    showAlertRulesCard.value = true
  }

  const ruleID = readQueryNumber(QUERY_KEYS.alertRuleId)
  if (typeof ruleID === 'number' && ruleID > 0) {
    showAlertRulesCard.value = true
  }

  const openErr = readQueryString(QUERY_KEYS.openErrorDetails)
  if (openErr === '1' || openErr === 'true') {
    const typ = readQueryString(QUERY_KEYS.errorType)
    errorDetailsType.value = typ === 'upstream' ? 'upstream' : 'request'
    showErrorDetails.value = true
  }
}

const buildQueryFromState = () => {
  const next: Record<string, any> = { ...route.query }

  Object.values(QUERY_KEYS).forEach((k) => {
    delete next[k]
  })

  if (timeRange.value !== '1h') next[QUERY_KEYS.timeRange] = timeRange.value
  if (platform.value) next[QUERY_KEYS.platform] = platform.value
  if (typeof groupId.value === 'number' && groupId.value > 0) next[QUERY_KEYS.groupId] = String(groupId.value)
  if (queryMode.value !== 'auto') next[QUERY_KEYS.queryMode] = queryMode.value

  return next
}

const syncQueryToRoute = useDebounceFn(async () => {
  if (isApplyingRouteQuery.value) return
  const nextQuery = buildQueryFromState()

  const curr = route.query as Record<string, any>
  const nextKeys = Object.keys(nextQuery)
  const currKeys = Object.keys(curr)
  const sameLength = nextKeys.length === currKeys.length
  const sameValues = sameLength && nextKeys.every((k) => String(curr[k] ?? '') === String(nextQuery[k] ?? ''))
  if (sameValues) return

  try {
    isSyncingRouteQuery.value = true
    await router.replace({ query: nextQuery })
  } finally {
    isSyncingRouteQuery.value = false
  }
}, 250)

const overview = ref<OpsDashboardOverview | null>(null)
const metricThresholds = ref<OpsMetricThresholds | null>(null)

const throughputTrend = ref<OpsThroughputTrendResponse | null>(null)
const loadingTrend = ref(false)

const networkBandwidthTrend = ref<OpsNetworkBandwidthTrendResponse | null>(null)
const loadingNetworkBandwidth = ref(false)

const switchTrend = ref<OpsThroughputTrendResponse | null>(null)
const loadingSwitchTrend = ref(false)

const latencyHistogram = ref<OpsLatencyHistogramResponse | null>(null)
const loadingLatency = ref(false)

const errorTrend = ref<OpsErrorTrendResponse | null>(null)
const loadingErrorTrend = ref(false)

const errorDistribution = ref<OpsErrorDistributionResponse | null>(null)
const loadingErrorDistribution = ref(false)

const selectedErrorId = ref<number | null>(null)
const showErrorModal = ref(false)

const showErrorDetails = ref(false)
const errorDetailsType = ref<'request' | 'upstream'>('request')

const showRequestDetails = ref(false)
const requestDetailsPreset = ref<OpsRequestDetailsPreset>({
  title: '',
  kind: 'all',
  sort: 'created_at_desc'
})

const showSettingsDialog = ref(false)
const showAlertRulesCard = ref(false)

applyRouteQueryToState()

// Auto refresh settings
const showAlertEvents = ref(true)
const showOpenAITokenStats = ref(false)
const showUserUsageStats = ref(false)
const showOAuthPlanExpiryDistribution = ref(true)
const showSystemLogs = ref(true)
const showConcurrency = ref(true)
const showSwitchRateTrend = ref(true)
const showThroughputTrend = ref(true)
const showNetworkBandwidth = ref(true)
const showLatencyHistogram = ref(true)
const showErrorDistribution = ref(true)
const showErrorTrend = ref(true)
const showImageGenerationStats = ref(true)
const autoRefreshEnabled = ref(false)
const autoRefreshIntervalMs = ref(30000) // default 30 seconds
const autoRefreshCountdown = ref(0)

// Used to trigger child component refreshes in a single shared cadence.
const dashboardRefreshToken = ref(0)

const primaryPanelCount = computed(
  () => Number(showConcurrency.value) + Number(showSwitchRateTrend.value) + Number(showThroughputTrend.value)
)
const showPrimaryPanels = computed(() => primaryPanelCount.value > 0)
const primaryPanelGridClass = computed(() => (primaryPanelCount.value === 3 ? 'xl:col-span-1' : primaryPanelCount.value === 2 ? 'xl:col-span-2' : 'xl:col-span-4'))
const throughputPanelGridClass = computed(() => (primaryPanelCount.value === 3 ? 'xl:col-span-2' : primaryPanelCount.value === 2 ? 'xl:col-span-2' : 'xl:col-span-4'))

const hasTrafficSection = computed(() => showPrimaryPanels.value || showNetworkBandwidth.value)
const analysisPanelCount = computed(
  () => Number(showLatencyHistogram.value) + Number(showErrorDistribution.value)
)
const hasAnalysisSection = computed(() => analysisPanelCount.value > 0)
const analysisPanelGridClass = computed(() => (analysisPanelCount.value === 2 ? 'lg:grid-cols-2' : 'lg:grid-cols-1'))
const hasInsightsSection = computed(
  () =>
    showImageGenerationStats.value ||
    showOpenAITokenStats.value ||
    showUserUsageStats.value ||
    showOAuthPlanExpiryDistribution.value
)

// Collapsible section states (persisted; core Overview + Error Trend expanded by default)
const OPS_SECTIONS_STORAGE_KEY = 'ops-dashboard-sections-v1'
type OpsSectionKey = 'errorTrend' | 'traffic' | 'analysis' | 'insights' | 'alerts' | 'logs'
const DEFAULT_SECTION_STATE: Record<OpsSectionKey, boolean> = {
  errorTrend: true,
  traffic: false,
  analysis: false,
  insights: false,
  alerts: false,
  logs: false,
}

function loadSavedSectionState(): Record<OpsSectionKey, boolean> {
  try {
    const raw = localStorage.getItem(OPS_SECTIONS_STORAGE_KEY)
    if (!raw) return { ...DEFAULT_SECTION_STATE }
    const parsed = JSON.parse(raw) as Partial<Record<OpsSectionKey, unknown>>
    return {
      errorTrend: typeof parsed.errorTrend === 'boolean' ? parsed.errorTrend : true,
      traffic: typeof parsed.traffic === 'boolean' ? parsed.traffic : false,
      analysis: typeof parsed.analysis === 'boolean' ? parsed.analysis : false,
      insights: typeof parsed.insights === 'boolean' ? parsed.insights : false,
      alerts: typeof parsed.alerts === 'boolean' ? parsed.alerts : false,
      logs: typeof parsed.logs === 'boolean' ? parsed.logs : false,
    }
  } catch {
    return { ...DEFAULT_SECTION_STATE }
  }
}

const sectionExpanded = reactive<Record<OpsSectionKey, boolean>>(loadSavedSectionState())

watch(
  sectionExpanded,
  (state) => {
    try {
      localStorage.setItem(OPS_SECTIONS_STORAGE_KEY, JSON.stringify({ ...state }))
    } catch {
      // Ignore storage errors
    }
  },
  { deep: true }
)

const activeSectionId = ref('ops-overview')

const anchorNavItems = computed<OpsAnchorItem[]>(() => {
  const items: OpsAnchorItem[] = [
    { id: 'ops-overview', label: t('admin.ops.sections.overview'), icon: 'pulse' },
  ]
  if (showErrorTrend.value) {
    items.push({
      id: 'ops-error-trend',
      label: t('admin.ops.sections.errorTrend'),
      icon: 'trendingUp',
      collapsible: true,
      expanded: sectionExpanded.errorTrend,
    })
  }
  if (hasTrafficSection.value) {
    items.push({
      id: 'ops-traffic',
      label: t('admin.ops.sections.traffic'),
      icon: 'chartBar',
      collapsible: true,
      expanded: sectionExpanded.traffic,
    })
  }
  if (hasAnalysisSection.value) {
    items.push({
      id: 'ops-analysis',
      label: t('admin.ops.sections.analysis'),
      icon: 'clock',
      collapsible: true,
      expanded: sectionExpanded.analysis,
    })
  }
  if (hasInsightsSection.value) {
    items.push({
      id: 'ops-insights',
      label: t('admin.ops.sections.insights'),
      icon: 'sparkles',
      collapsible: true,
      expanded: sectionExpanded.insights,
    })
  }
  if (showAlertEvents.value) {
    items.push({
      id: 'ops-alerts',
      label: t('admin.ops.sections.alerts'),
      icon: 'bell',
      collapsible: true,
      expanded: sectionExpanded.alerts,
    })
  }
  if (showSystemLogs.value) {
    items.push({
      id: 'ops-logs',
      label: t('admin.ops.sections.logs'),
      icon: 'document',
      collapsible: true,
      expanded: sectionExpanded.logs,
    })
  }
  return items
})

const SECTION_ID_TO_KEY: Record<string, OpsSectionKey> = {
  'ops-error-trend': 'errorTrend',
  'ops-traffic': 'traffic',
  'ops-analysis': 'analysis',
  'ops-insights': 'insights',
  'ops-alerts': 'alerts',
  'ops-logs': 'logs',
}

const secondarySectionKeys = computed<OpsSectionKey[]>(() => {
  const keys: OpsSectionKey[] = []
  if (hasTrafficSection.value) keys.push('traffic')
  if (hasAnalysisSection.value) keys.push('analysis')
  if (hasInsightsSection.value) keys.push('insights')
  if (showAlertEvents.value) keys.push('alerts')
  if (showSystemLogs.value) keys.push('logs')
  return keys
})

const allSecondaryExpanded = computed(
  () => secondarySectionKeys.value.length > 0 && secondarySectionKeys.value.every((key) => sectionExpanded[key])
)

async function navigateToSection(sectionId: string) {
  activeSectionId.value = sectionId
  const key = SECTION_ID_TO_KEY[sectionId]
  if (key && !sectionExpanded[key]) {
    sectionExpanded[key] = true
    await nextTick()
  }
  const el = document.getElementById(sectionId)
  el?.scrollIntoView({ behavior: 'smooth', block: 'start' })
}

function expandAllSections() {
  sectionExpanded.errorTrend = true
  for (const key of secondarySectionKeys.value) {
    sectionExpanded[key] = true
  }
}

function focusCoreSections() {
  sectionExpanded.errorTrend = true
  for (const key of secondarySectionKeys.value) {
    sectionExpanded[key] = false
  }
  activeSectionId.value = 'ops-overview'
  document.getElementById('ops-overview')?.scrollIntoView({ behavior: 'smooth', block: 'start' })
}

let sectionObserver: IntersectionObserver | null = null
const disconnectSectionObserver = () => {
  sectionObserver?.disconnect()
  sectionObserver = null
}
const setupSectionObserver = () => {
  disconnectSectionObserver()
  if (typeof window === 'undefined' || typeof IntersectionObserver === 'undefined' || isFullscreen.value) return
  sectionObserver = new IntersectionObserver(
    (entries) => {
      const visible = entries
        .filter((entry) => entry.isIntersecting)
        .sort((a, b) => a.boundingClientRect.top - b.boundingClientRect.top)
      if (visible.length > 0 && visible[0].target.id) {
        activeSectionId.value = visible[0].target.id
      }
    },
    { rootMargin: '-136px 0px -60% 0px', threshold: 0 }
  )
  for (const item of anchorNavItems.value) {
    const el = document.getElementById(item.id)
    if (el) sectionObserver.observe(el)
  }
}

watch(
  () => [anchorNavItems.value.map((item) => item.id).join(','), hasLoadedOnce.value, isFullscreen.value] as const,
  async () => {
    await nextTick()
    setupSectionObserver()
  }
)

// Countdown timer (drives auto refresh; updates every second)
const { pause: pauseCountdown, resume: resumeCountdown } = useIntervalFn(
  () => {
    if (!autoRefreshEnabled.value) return
    if (!opsEnabled.value) return
    if (loading.value) return

    if (autoRefreshCountdown.value <= 0) {
      // Fetch immediately when the countdown reaches 0.
      // fetchData() will reset the countdown to the full interval.
      fetchData()
      return
    }

    autoRefreshCountdown.value -= 1
  },
  1000,
  { immediate: false }
)

function applyDashboardAdvancedSettings(settings: OpsAdvancedSettings) {
  showConcurrency.value = settings.display_concurrency
  showSwitchRateTrend.value = settings.display_switch_rate_trend
  showThroughputTrend.value = settings.display_throughput_trend
  showNetworkBandwidth.value = settings.display_network_bandwidth ?? true
  showLatencyHistogram.value = settings.display_latency_histogram
  showErrorDistribution.value = settings.display_error_distribution
  showErrorTrend.value = settings.display_error_trend
  showImageGenerationStats.value = settings.display_image_generation_stats ?? true
  showAlertEvents.value = settings.display_alert_events
  showOpenAITokenStats.value = settings.display_openai_token_stats
  showUserUsageStats.value = settings.display_user_usage_stats
  showOAuthPlanExpiryDistribution.value = settings.display_oauth_plan_expiry_distribution ?? true
  showSystemLogs.value = settings.display_system_logs
  autoRefreshEnabled.value = settings.auto_refresh_enabled
  autoRefreshIntervalMs.value = settings.auto_refresh_interval_seconds * 1000
  autoRefreshCountdown.value = settings.auto_refresh_interval_seconds

  if (!showSwitchRateTrend.value) switchTrend.value = null
  if (!showThroughputTrend.value) throughputTrend.value = null
  if (!showNetworkBandwidth.value) networkBandwidthTrend.value = null
  if (!showLatencyHistogram.value) latencyHistogram.value = null
  if (!showErrorDistribution.value) errorDistribution.value = null
  if (!showErrorTrend.value) errorTrend.value = null
}

function resetDashboardAdvancedSettings() {
  showConcurrency.value = true
  showSwitchRateTrend.value = true
  showThroughputTrend.value = true
  showNetworkBandwidth.value = true
  showLatencyHistogram.value = true
  showErrorDistribution.value = true
  showErrorTrend.value = true
  showImageGenerationStats.value = true
  showAlertEvents.value = true
  showOpenAITokenStats.value = false
  showUserUsageStats.value = false
  showOAuthPlanExpiryDistribution.value = true
  showSystemLogs.value = true
  autoRefreshEnabled.value = false
  autoRefreshIntervalMs.value = 30000
  autoRefreshCountdown.value = 0
}

async function loadDashboardAdvancedSettings() {
  try {
    const settings = await getAdvancedSettings()
    applyDashboardAdvancedSettings(settings)
  } catch (err) {
    console.error('[OpsDashboard] Failed to load dashboard advanced settings', err)
    resetDashboardAdvancedSettings()
  }
}

async function loadDashboardSettingsSnapshot() {
  try {
    const settings = await getSettingsSnapshot()
    applyDashboardAdvancedSettings(settings.advanced)
    metricThresholds.value = settings.metric_thresholds || null
  } catch (err) {
    console.warn('[OpsDashboard] Failed to load settings snapshot, using split endpoints', err)
    await Promise.all([loadDashboardAdvancedSettings(), loadThresholds()])
  }
}

function handleThroughputSelectPlatform(nextPlatform: string) {
  platform.value = nextPlatform || ''
  groupId.value = null
}

function handleThroughputSelectGroup(nextGroupId: number) {
  const id = Number.isFinite(nextGroupId) && nextGroupId > 0 ? nextGroupId : null
  groupId.value = id
}

function handleOpenRequestDetails(preset?: OpsRequestDetailsPreset) {
  const basePreset: OpsRequestDetailsPreset = {
    title: t('admin.ops.requestDetails.title'),
    kind: 'all',
    sort: 'created_at_desc'
  }

  requestDetailsPreset.value = { ...basePreset, ...(preset ?? {}) }
  if (!requestDetailsPreset.value.title) requestDetailsPreset.value.title = basePreset.title
  // Ensure only one modal visible at a time.
  showErrorDetails.value = false
  showErrorModal.value = false
  showRequestDetails.value = true
}

function openErrorDetails(kind: 'request' | 'upstream') {
  errorDetailsType.value = kind
  // Ensure only one modal visible at a time.
  showRequestDetails.value = false
  showErrorModal.value = false
  showErrorDetails.value = true
}

function onTimeRangeChange(v: string | number | boolean | null) {
  if (typeof v !== 'string') return
  if (!allowedTimeRanges.has(v as TimeRange)) return
  timeRange.value = v as TimeRange
}

function onCustomTimeRangeChange(startTime: string, endTime: string) {
  customStartTime.value = startTime
  customEndTime.value = endTime
}

async function onSettingsSaved() {
  await loadDashboardSettingsSnapshot()
  fetchData()
}

function onPlatformChange(v: string | number | boolean | null) {
  platform.value = typeof v === 'string' ? v : ''
}

function onGroupChange(v: string | number | boolean | null) {
  if (v === null) {
    groupId.value = null
    return
  }
  if (typeof v === 'number') {
    groupId.value = v > 0 ? v : null
    return
  }
  if (typeof v === 'string') {
    const n = Number.parseInt(v, 10)
    groupId.value = Number.isFinite(n) && n > 0 ? n : null
  }
}

function onQueryModeChange(v: string | number | boolean | null) {
  if (typeof v !== 'string') return
  if (!allowedQueryModes.has(v as QueryMode)) return
  queryMode.value = v as QueryMode
}

function openError(id: number) {
  selectedErrorId.value = id
  // Ensure only one modal visible at a time.
  showErrorDetails.value = false
  showRequestDetails.value = false
  showErrorModal.value = true
}

function buildApiParams() {
  const params: any = {
    platform: platform.value || undefined,
    group_id: groupId.value ?? undefined,
    mode: queryMode.value
  }

  if (timeRange.value === 'custom') {
    if (customStartTime.value && customEndTime.value) {
      params.start_time = customStartTime.value
      params.end_time = customEndTime.value
    } else {
      // Safety fallback: avoid sending time_range=custom (backend may not support it)
      params.time_range = '1h'
    }
  } else {
    params.time_range = timeRange.value
  }

  return params
}

function buildSnapshotApiParams() {
  return {
    ...buildApiParams(),
    include_throughput_trend: showThroughputTrend.value,
    include_network_bandwidth: showNetworkBandwidth.value,
    include_latency_histogram: showLatencyHistogram.value,
    include_error_trend: showErrorTrend.value,
    include_error_distribution: showErrorDistribution.value,
    // Switch-rate uses its own 5h request; the throughput panel only needs QPS/TPS.
    include_switch_count: false
  }
}

function buildNetworkBandwidthApiParams(): OpsNetworkBandwidthQueryParams {
  if (timeRange.value === 'custom') {
    if (customStartTime.value && customEndTime.value) {
      return {
        start_time: customStartTime.value,
        end_time: customEndTime.value
      }
    }
    return { time_range: '1h' }
  }
  return { time_range: timeRange.value }
}

function buildSwitchTrendParams() {
  return {
    platform: platform.value || undefined,
    group_id: groupId.value ?? undefined,
    mode: queryMode.value,
    time_range: switchTrendTimeRange
  }
}

async function refreshOverviewWithCancel(fetchSeq: number, signal: AbortSignal) {
  if (!opsEnabled.value) return
  try {
    const data = await getDashboardOverview(buildApiParams(), { signal })
    if (fetchSeq !== dashboardFetchSeq) return
    overview.value = data
  } catch (err: any) {
    if (fetchSeq !== dashboardFetchSeq || isCanceledRequest(err)) return
    overview.value = null
    appStore.showError(err?.message || t('admin.ops.failedToLoadOverview'))
  }
}

async function refreshSwitchTrendWithCancel(fetchSeq: number, signal: AbortSignal) {
  if (!opsEnabled.value || !showSwitchRateTrend.value) return
  loadingSwitchTrend.value = true
  try {
    const data = await getSwitchTrend(buildSwitchTrendParams(), { signal })
    if (fetchSeq !== dashboardFetchSeq) return
    switchTrend.value = data
  } catch (err: any) {
    if (fetchSeq !== dashboardFetchSeq || isCanceledRequest(err)) return
    switchTrend.value = null
    appStore.showError(err?.message || t('admin.ops.failedToLoadSwitchTrend'))
  } finally {
    if (fetchSeq === dashboardFetchSeq) {
      loadingSwitchTrend.value = false
    }
  }
}

async function refreshThroughputTrendWithCancel(fetchSeq: number, signal: AbortSignal) {
  if (!opsEnabled.value || !showThroughputTrend.value) return
  loadingTrend.value = true
  try {
    const data = await getThroughputTrend(buildApiParams(), { signal })
    if (fetchSeq !== dashboardFetchSeq) return
    throughputTrend.value = data
  } catch (err: any) {
    if (fetchSeq !== dashboardFetchSeq || isCanceledRequest(err)) return
    throughputTrend.value = null
    appStore.showError(err?.message || t('admin.ops.failedToLoadThroughputTrend'))
  } finally {
    if (fetchSeq === dashboardFetchSeq) {
      loadingTrend.value = false
    }
  }
}

async function refreshNetworkBandwidthWithCancel(fetchSeq: number, signal: AbortSignal) {
  if (!opsEnabled.value || !showNetworkBandwidth.value) return
  loadingNetworkBandwidth.value = true
  try {
    const data = await getNetworkBandwidthTrend(buildNetworkBandwidthApiParams(), { signal })
    if (fetchSeq !== dashboardFetchSeq) return
    networkBandwidthTrend.value = data
  } catch (err) {
    if (fetchSeq !== dashboardFetchSeq || isCanceledRequest(err)) return
    // Mixed-version deployments may temporarily serve an older backend without this endpoint.
    networkBandwidthTrend.value = null
    console.warn('[OpsDashboard] Failed to load public network bandwidth', err)
  } finally {
    if (fetchSeq === dashboardFetchSeq) {
      loadingNetworkBandwidth.value = false
    }
  }
}

async function refreshCoreSnapshotWithCancel(fetchSeq: number, signal: AbortSignal) {
  if (!opsEnabled.value) return
  loadingTrend.value = showThroughputTrend.value
  loadingNetworkBandwidth.value = showNetworkBandwidth.value
  loadingErrorTrend.value = showErrorTrend.value
  loadingLatency.value = showLatencyHistogram.value
  loadingErrorDistribution.value = showErrorDistribution.value
  try {
    const data = await getDashboardSnapshotV2(buildSnapshotApiParams(), { signal })
    if (fetchSeq !== dashboardFetchSeq) return
    overview.value = data.overview
    throughputTrend.value = showThroughputTrend.value ? data.throughput_trend ?? null : null
    networkBandwidthTrend.value = showNetworkBandwidth.value ? data.network_bandwidth_trend ?? null : null
    errorTrend.value = showErrorTrend.value ? data.error_trend ?? null : null
    latencyHistogram.value = showLatencyHistogram.value ? data.latency_histogram ?? null : null
    errorDistribution.value = showErrorDistribution.value ? data.error_distribution ?? null : null

    const missingRequests: Array<Promise<void>> = []
    if (showThroughputTrend.value && !data.throughput_trend) missingRequests.push(refreshThroughputTrendWithCancel(fetchSeq, signal))
    if (showNetworkBandwidth.value && !data.network_bandwidth_trend) missingRequests.push(refreshNetworkBandwidthWithCancel(fetchSeq, signal))
    if (showLatencyHistogram.value && !data.latency_histogram) missingRequests.push(refreshLatencyHistogramWithCancel(fetchSeq, signal))
    if (showErrorTrend.value && !data.error_trend) missingRequests.push(refreshErrorTrendWithCancel(fetchSeq, signal))
    if (showErrorDistribution.value && !data.error_distribution) missingRequests.push(refreshErrorDistributionWithCancel(fetchSeq, signal))
    if (missingRequests.length > 0) await Promise.all(missingRequests)
  } catch (err: any) {
    if (fetchSeq !== dashboardFetchSeq || isCanceledRequest(err)) return
    // Fallback to legacy split endpoints when snapshot endpoint is unavailable.
    const fallbackRequests: Array<Promise<void>> = [refreshOverviewWithCancel(fetchSeq, signal)]
    if (showThroughputTrend.value) fallbackRequests.push(refreshThroughputTrendWithCancel(fetchSeq, signal))
    if (showNetworkBandwidth.value) fallbackRequests.push(refreshNetworkBandwidthWithCancel(fetchSeq, signal))
    if (showLatencyHistogram.value) fallbackRequests.push(refreshLatencyHistogramWithCancel(fetchSeq, signal))
    if (showErrorTrend.value) fallbackRequests.push(refreshErrorTrendWithCancel(fetchSeq, signal))
    if (showErrorDistribution.value) fallbackRequests.push(refreshErrorDistributionWithCancel(fetchSeq, signal))
    await Promise.all(fallbackRequests)
  } finally {
    if (fetchSeq === dashboardFetchSeq) {
      loadingTrend.value = false
      loadingNetworkBandwidth.value = false
      loadingErrorTrend.value = false
      loadingLatency.value = false
      loadingErrorDistribution.value = false
    }
  }
}

async function refreshLatencyHistogramWithCancel(fetchSeq: number, signal: AbortSignal) {
  if (!opsEnabled.value || !showLatencyHistogram.value) return
  loadingLatency.value = true
  try {
    const data = await getLatencyHistogram(buildApiParams(), { signal })
    if (fetchSeq !== dashboardFetchSeq) return
    latencyHistogram.value = data
  } catch (err: any) {
    if (fetchSeq !== dashboardFetchSeq || isCanceledRequest(err)) return
    latencyHistogram.value = null
    appStore.showError(err?.message || t('admin.ops.failedToLoadLatencyHistogram'))
  } finally {
    if (fetchSeq === dashboardFetchSeq) {
      loadingLatency.value = false
    }
  }
}

async function refreshErrorTrendWithCancel(fetchSeq: number, signal: AbortSignal) {
  if (!opsEnabled.value || !showErrorTrend.value) return
  loadingErrorTrend.value = true
  try {
    const data = await getErrorTrend(buildApiParams(), { signal })
    if (fetchSeq !== dashboardFetchSeq) return
    errorTrend.value = data
  } catch (err: any) {
    if (fetchSeq !== dashboardFetchSeq || isCanceledRequest(err)) return
    errorTrend.value = null
    appStore.showError(err?.message || t('admin.ops.failedToLoadErrorTrend'))
  } finally {
    if (fetchSeq === dashboardFetchSeq) {
      loadingErrorTrend.value = false
    }
  }
}

async function refreshErrorDistributionWithCancel(fetchSeq: number, signal: AbortSignal) {
  if (!opsEnabled.value || !showErrorDistribution.value) return
  loadingErrorDistribution.value = true
  try {
    const data = await getErrorDistribution(buildApiParams(), { signal })
    if (fetchSeq !== dashboardFetchSeq) return
    errorDistribution.value = data
  } catch (err: any) {
    if (fetchSeq !== dashboardFetchSeq || isCanceledRequest(err)) return
    errorDistribution.value = null
    appStore.showError(err?.message || t('admin.ops.failedToLoadErrorDistribution'))
  } finally {
    if (fetchSeq === dashboardFetchSeq) {
      loadingErrorDistribution.value = false
    }
  }
}

function isOpsDisabledError(err: unknown): boolean {
  return (
    !!err &&
    typeof err === 'object' &&
    'code' in err &&
    typeof (err as Record<string, unknown>).code === 'string' &&
    (err as Record<string, unknown>).code === 'OPS_DISABLED'
  )
}

async function fetchData() {
  if (!opsEnabled.value) return

  abortDashboardFetch()
  dashboardFetchSeq += 1
  const fetchSeq = dashboardFetchSeq
  dashboardFetchController = new AbortController()

  loading.value = true
  errorMessage.value = ''
  try {
    await refreshCoreSnapshotWithCancel(fetchSeq, dashboardFetchController.signal)
    if (fetchSeq !== dashboardFetchSeq) return

    lastUpdated.value = new Date()

    // Trigger child component refreshes using the same cadence as the header.
    dashboardRefreshToken.value += 1

    // Switch-event JSON expansion is the slow path. Start it only after the core
    // snapshot has released its database work; the backend coalesces refreshes.
    if (showSwitchRateTrend.value) {
      void refreshSwitchTrendWithCancel(fetchSeq, dashboardFetchController.signal)
    }

    // Reset auto refresh countdown after successful fetch
    if (autoRefreshEnabled.value) {
      autoRefreshCountdown.value = Math.floor(autoRefreshIntervalMs.value / 1000)
    }

  } catch (err) {
    if (!isOpsDisabledError(err)) {
      console.error('[ops] failed to fetch dashboard data', err)
      errorMessage.value = t('admin.ops.failedToLoadData')
    }
  } finally {
    if (fetchSeq === dashboardFetchSeq) {
      loading.value = false
      hasLoadedOnce.value = true
    }
  }
}

watch(
  () => [timeRange.value, platform.value, groupId.value, queryMode.value] as const,
  () => {
    if (isApplyingRouteQuery.value) return
    if (opsEnabled.value) {
      fetchData()
    }
    syncQueryToRoute()
  }
)

watch(
  () => route.query,
  () => {
    if (isSyncingRouteQuery.value) return

    const prevTimeRange = timeRange.value
    const prevPlatform = platform.value
    const prevGroupId = groupId.value

    isApplyingRouteQuery.value = true
    applyRouteQueryToState()
    isApplyingRouteQuery.value = false

    const changed =
      prevTimeRange !== timeRange.value || prevPlatform !== platform.value || prevGroupId !== groupId.value
    if (changed) {
      if (opsEnabled.value) {
        fetchData()
      }
    }
  }
)

onMounted(async () => {
  // Fullscreen mode: listen for ESC key
  window.addEventListener('keydown', handleKeydown)

  await adminSettingsStore.fetch()
  if (!adminSettingsStore.opsMonitoringEnabled) {
    await router.replace('/admin/settings')
    return
  }

  await loadDashboardSettingsSnapshot()

  if (opsEnabled.value) {
    await fetchData()
  }

  // Start auto refresh if enabled
  if (autoRefreshEnabled.value) {
    resumeCountdown()
  }
})

async function loadThresholds() {
  try {
    const thresholds = await getMetricThresholds()
    metricThresholds.value = thresholds || null
  } catch (err) {
    console.warn('[OpsDashboard] Failed to load thresholds', err)
    metricThresholds.value = null
  }
}

onUnmounted(() => {
  window.removeEventListener('keydown', handleKeydown)
  disconnectSectionObserver()
  abortDashboardFetch()
  pauseCountdown()
})

// Watch auto refresh settings changes
watch(autoRefreshEnabled, (enabled) => {
  if (enabled) {
    autoRefreshCountdown.value = Math.floor(autoRefreshIntervalMs.value / 1000)
    resumeCountdown()
  } else {
    pauseCountdown()
    autoRefreshCountdown.value = 0
  }
})

// Reload auto refresh settings after settings dialog is closed
watch(showSettingsDialog, async (show) => {
  if (!show) {
    await loadDashboardAdvancedSettings()
  }
})
</script>
