<template>
  <div class="space-y-4">
    <!-- Compact Page Header (standalone mode only; AppLayout already renders page header) -->
    <div v-if="!embedded" class="flex flex-wrap items-end justify-between gap-2">
      <div>
        <h1 class="text-2xl font-bold text-gray-900 dark:text-white sm:text-3xl">{{ t('modelPlaza.title') }}</h1>
        <p class="mt-1 text-sm text-gray-500 dark:text-dark-400">{{ t('modelPlaza.description') }}</p>
      </div>
      <p
        v-if="!isAuthenticated"
        class="flex items-center gap-1.5 text-xs text-gray-400 dark:text-dark-500"
      >
        <Icon name="infoCircle" size="xs" class="h-3.5 w-3.5" />
        {{ t('modelPlaza.anonymousHint') }}
      </p>
    </div>
    <p
      v-else-if="!isAuthenticated"
      class="flex items-center gap-1.5 text-xs text-gray-400 dark:text-dark-500"
    >
      <Icon name="infoCircle" size="xs" class="h-3.5 w-3.5" />
      {{ t('modelPlaza.anonymousHint') }}
    </p>

    <!-- 全局价格说明(管理员配置,Markdown;保留 DOMPurify 净化回归约束) -->
    <div
      v-if="descriptionHtml"
      class="plaza-description rounded-2xl border border-gray-100 bg-white px-5 py-3.5 text-sm shadow-card dark:border-dark-700/50 dark:bg-dark-800/50"
      v-html="descriptionHtml"
    ></div>

    <!-- Loading / Error / Empty -->
    <div v-if="loading" class="flex min-h-[240px] items-center justify-center">
      <div class="h-8 w-8 animate-spin rounded-full border-2 border-primary-600/25 border-t-primary-600 dark:border-primary-400/25 dark:border-t-primary-400"></div>
    </div>
    <div
      v-else-if="error"
      class="rounded-2xl border border-red-200 bg-red-50 px-5 py-8 text-center text-sm text-red-600 dark:border-red-500/30 dark:bg-red-500/10 dark:text-red-300"
    >
      {{ t('modelPlaza.loadFailed') }}
    </div>
    <div
      v-else-if="allGroups.length === 0"
      class="rounded-2xl border border-dashed border-gray-300 px-5 py-12 text-center text-sm text-gray-500 dark:border-dark-600 dark:text-dark-400"
    >
      {{ t('modelPlaza.empty') }}
    </div>
    <template v-else>
      <!-- Single-Row 48px Sticky Command Bar -->
      <PlazaCommandBar
        :search="searchQuery"
        :view-mode="viewMode"
        :platforms="platforms"
        :platform="selectedPlatform"
        :billing-mode="selectedBillingMode"
        :rate-bucket="selectedRateBucket"
        :only-exclusive="onlyExclusive"
        :only-subscription="onlySubscription"
        :only-healthy="onlyHealthy"
        :has-health-data="hasHealthData"
        :has-exclusive-groups="hasExclusiveGroups"
        :has-subscription-groups="hasSubscriptionGroups"
        :has-peak-configured="hasPeakConfigured"
        :any-peak-active-now="anyPeakActiveNow"
        :realtime-peak="realtimePeak"
        :embedded="embedded"
        @update:search="searchQuery = $event"
        @update:view-mode="viewMode = $event"
        @update:platform="selectedPlatform = $event"
        @update:billing-mode="selectedBillingMode = $event"
        @update:rate-bucket="selectedRateBucket = $event"
        @update:only-exclusive="onlyExclusive = $event"
        @update:only-subscription="onlySubscription = $event"
        @update:only-healthy="onlyHealthy = $event"
        @update:realtime-peak="realtimePeak = $event"
      />

      <!-- View A (Default): Model-First Deduplicated Catalog -->
      <PlazaModelCatalogView
        v-if="viewMode === 'models'"
        :groups="filteredGroups"
        :health="health ?? null"
        :capabilities="response?.model_capabilities ?? null"
        :vendor="selectedVendor"
        :realtime-peak="realtimePeak"
        :server-utc-offset="serverUtcOffset"
        :total-group-count="filteredGroups.length"
        @update:vendor="selectedVendor = $event"
        @open-group="jumpToGroupWorkbench"
        @quick-connect="openQuickConnect"
        @inspect-health="openHealthDetail"
      />

      <!-- View B: Master-Detail Group Workbench (renders only 1 active group at a time) -->
      <PlazaMasterDetailView
        v-else
        :groups="filteredGroups"
        :health="health ?? null"
        :selected-group-id="selectedGroupId"
        :realtime-peak="realtimePeak"
        :server-utc-offset="serverUtcOffset"
        :embedded="embedded"
        @update:selected-group-id="selectedGroupId = $event"
        @quick-connect="openQuickConnect"
        @inspect-health="openHealthDetail"
      />
    </template>

    <!-- Slide-over Quick Connect & Create Key Drawer -->
    <PlazaQuickConnectDrawer
      :show="quickConnectOpen"
      :group="quickConnectGroup"
      :model="quickConnectModel"
      :all-groups="allGroups"
      :health="health ?? null"
      @close="quickConnectOpen = false"
      @switch-group="switchQuickConnectGroup"
    />

    <!-- Live Passive Health Detail Dialog -->
    <PlazaHealthDetailDialog
      :show="healthDialogOpen"
      :model-name="healthDialogModelName"
      :group-name="healthDialogGroupName"
      :health="healthDialogData"
      :updated-at="health?.updated_at ?? null"
      :trend-updated-at="health?.trend_updated_at ?? null"
      @close="healthDialogOpen = false"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { marked } from 'marked'
import DOMPurify from 'dompurify'
import Icon from '@/common/widgets/icons/Icon.vue'
import PlazaCommandBar, {
  type PlazaBillingFilter,
  type PlazaViewMode
} from './PlazaCommandBar.vue'
import PlazaModelCatalogView, { type VendorFilter } from './PlazaModelCatalogView.vue'
import PlazaMasterDetailView from './PlazaMasterDetailView.vue'
import PlazaQuickConnectDrawer from './PlazaQuickConnectDrawer.vue'
import PlazaHealthDetailDialog from './PlazaHealthDetailDialog.vue'
import type {
  ModelPlazaGroup,
  ModelPlazaResponse,
  PlazaHealthSnapshot,
  PlazaModel
} from '../../data/datasources/modelPlazaDatasource'
import { lookupGroupHealth, lookupModelHealth } from '../utils/plazaHealth'
import { useAppStore } from '@/core/stores/appStore'
import { useAuthStore } from '@/features/auth'
import {
  effectiveModelRate,
  groupHasAnyPeakActiveNow,
  groupHasAnyPeakPricing,
  matchesRateBucket,
  matchesPlazaMode,
  type RateBucket
} from '../utils/plazaPricing'

const props = defineProps<{
  response: ModelPlazaResponse | null
  health?: PlazaHealthSnapshot | null
  loading: boolean
  error?: boolean
  /** 后台内嵌形态(AppLayout 内):隐藏页头。 */
  embedded?: boolean
}>()

const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const route = useRoute()
const router = useRouter()

const isAuthenticated = computed(() => authStore.isAuthenticated)
const serverUtcOffset = computed(() => appStore.cachedPublicSettings?.server_utc_offset ?? null)

function queryString(key: string): string {
  const val = route?.query?.[key]
  if (Array.isArray(val)) return typeof val[0] === 'string' ? val[0] : ''
  return typeof val === 'string' ? val : ''
}

function parseInitialView(): PlazaViewMode {
  return queryString('view') === 'groups' ? 'groups' : 'models'
}

function parseInitialGroupId(): number | null {
  const raw = queryString('group')
  if (!raw) return null
  const num = Number(raw)
  return Number.isInteger(num) && num > 0 ? num : null
}

function parseInitialBillingMode(): PlazaBillingFilter {
  const v = queryString('mode')
  if (v === 'token' || v === 'image' || v === 'video' || v === 'per_request') return v
  return 'all'
}

function parseInitialRateBucket(): RateBucket {
  const v = queryString('rate')
  if (v === 'lte05' || v === 'lte10' || v === 'gt10') return v
  return 'all'
}

function parseInitialVendor(): VendorFilter {
  const v = queryString('vendor')
  if (v === 'claude' || v === 'openai' || v === 'gemini' || v === 'deepseek' || v === 'media' || v === 'other') {
    return v
  }
  return 'all'
}

const viewMode = ref<PlazaViewMode>(parseInitialView())
const selectedGroupId = ref<number | null>(parseInitialGroupId())
const searchQuery = ref<string>(queryString('q'))
const selectedPlatform = ref<string>(queryString('platform') || 'all')
const selectedBillingMode = ref<PlazaBillingFilter>(parseInitialBillingMode())
const selectedRateBucket = ref<RateBucket>(parseInitialRateBucket())
const selectedVendor = ref<VendorFilter>(parseInitialVendor())
const onlyExclusive = ref<boolean>(queryString('exclusive') === '1')
const onlySubscription = ref<boolean>(queryString('subscription') === '1')
const onlyHealthy = ref<boolean>(queryString('healthy') === '1')
const realtimePeak = ref<boolean>(queryString('peak') === '1')

const quickConnectOpen = ref(false)
const quickConnectGroup = ref<ModelPlazaGroup | null>(null)
const quickConnectModel = ref<PlazaModel | null>(null)

const healthDialogOpen = ref(false)
const healthDialogModelName = ref('')
const healthDialogGroupName = ref('')
const healthDialogGroupID = ref(0)
const healthDialogData = computed(() => lookupModelHealth(props.health, healthDialogGroupID.value, healthDialogModelName.value))

const descriptionHtml = computed(() => {
  const md = props.response?.description?.trim()
  if (!md) return ''
  return DOMPurify.sanitize(marked.parse(md) as string)
})

const allGroups = computed(() => props.response?.groups ?? [])

const platforms = computed(() =>
  [...new Set(allGroups.value.map((g) => g.platform).filter(Boolean))].sort()
)

const hasHealthData = computed(() =>
  Boolean(props.health && Object.keys(props.health.groups ?? {}).length > 0)
)
const hasExclusiveGroups = computed(() => allGroups.value.some((g) => g.is_exclusive))
const hasSubscriptionGroups = computed(() =>
  allGroups.value.some((g) => g.subscription_type === 'subscription')
)
const hasPeakConfigured = computed(() => allGroups.value.some((g) => groupHasAnyPeakPricing(g)))
const anyPeakActiveNow = computed(() =>
  allGroups.value.some((g) => groupHasAnyPeakActiveNow(g, { serverUtcOffset: serverUtcOffset.value }))
)

const filteredGroups = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  const peakOpts = {
    realtimePeak: realtimePeak.value,
    serverUtcOffset: serverUtcOffset.value
  }

  const out: ModelPlazaGroup[] = []
  for (const g of allGroups.value) {
    if (selectedPlatform.value !== 'all' && g.platform !== selectedPlatform.value) {
      continue
    }
    if (onlyExclusive.value && !g.is_exclusive) {
      continue
    }
    if (onlySubscription.value && g.subscription_type !== 'subscription') {
      continue
    }
    let models = g.models
    if (selectedBillingMode.value !== 'all') {
      models = models.filter((m) => matchesPlazaMode(m, selectedBillingMode.value))
    }
    if (selectedRateBucket.value !== 'all') {
      models = models.filter((m) => matchesRateBucket(effectiveModelRate(g, m, peakOpts).rate, selectedRateBucket.value))
    }

    if (onlyHealthy.value && hasHealthData.value) {
      if (lookupGroupHealth(props.health, g.id)?.status !== 'healthy') {
        continue
      }
      models = models.filter((m) => lookupModelHealth(props.health, g.id, m.name)?.status === 'healthy')
    }

    if (q) {
      const groupMatches =
        g.name.toLowerCase().includes(q) ||
        g.platform.toLowerCase().includes(q) ||
        (g.description && g.description.toLowerCase().includes(q))
      if (!groupMatches) {
        models = models.filter((m) => m.name.toLowerCase().includes(q))
      }
    }

    if (models.length === 0) {
      continue
    }

    out.push(models === g.models ? g : { ...g, models })
  }

  return out
})

// Bidirectional URL Query synchronization (preserves embedded=1 and other external params)
watch(
  [
    viewMode,
    selectedGroupId,
    searchQuery,
    selectedPlatform,
    selectedBillingMode,
    selectedRateBucket,
    selectedVendor,
    onlyExclusive,
    onlySubscription,
    onlyHealthy,
    realtimePeak
  ],
  () => {
    if (!router || !route) return
    const nextQuery: Record<string, string> = {}
    // Preserve non-plaza query params (e.g. embedded=1)
    for (const [k, v] of Object.entries(route.query ?? {})) {
      if (
        !['view', 'group', 'q', 'platform', 'mode', 'rate', 'vendor', 'exclusive', 'subscription', 'healthy', 'peak'].includes(k) &&
        typeof v === 'string'
      ) {
        nextQuery[k] = v
      }
    }
    if (viewMode.value !== 'models') nextQuery.view = viewMode.value
    if (viewMode.value === 'groups' && selectedGroupId.value != null) {
      nextQuery.group = String(selectedGroupId.value)
    }
    if (searchQuery.value.trim()) nextQuery.q = searchQuery.value.trim()
    if (selectedPlatform.value !== 'all') nextQuery.platform = selectedPlatform.value
    if (selectedBillingMode.value !== 'all') nextQuery.mode = selectedBillingMode.value
    if (selectedRateBucket.value !== 'all') nextQuery.rate = selectedRateBucket.value
    if (viewMode.value === 'models' && selectedVendor.value !== 'all') {
      nextQuery.vendor = selectedVendor.value
    }
    if (onlyExclusive.value) nextQuery.exclusive = '1'
    if (onlySubscription.value) nextQuery.subscription = '1'
    if (onlyHealthy.value) nextQuery.healthy = '1'
    if (realtimePeak.value) nextQuery.peak = '1'

    const currentSerialized = JSON.stringify(
      Object.entries(route.query ?? {}).sort(([a], [b]) => a.localeCompare(b))
    )
    const nextSerialized = JSON.stringify(
      Object.entries(nextQuery).sort(([a], [b]) => a.localeCompare(b))
    )
    if (currentSerialized !== nextSerialized) {
      void router.replace({ query: nextQuery })
    }
  }
)

function jumpToGroupWorkbench(groupId: number) {
  selectedGroupId.value = groupId
  viewMode.value = 'groups'
}

function openQuickConnect(group: ModelPlazaGroup, model: PlazaModel | null) {
  quickConnectGroup.value = group
  quickConnectModel.value = model
  quickConnectOpen.value = true
}

function switchQuickConnectGroup(group: ModelPlazaGroup, model: PlazaModel | null) {
  quickConnectGroup.value = group
  quickConnectModel.value = model
}

function openHealthDetail(groupId: number, groupName: string, modelName: string) {
  healthDialogGroupName.value = groupName
  healthDialogModelName.value = modelName
  healthDialogGroupID.value = groupId
  healthDialogOpen.value = true
}
</script>

<style scoped>
.plaza-description {
  line-height: 1.7;
  overflow-wrap: anywhere;
}

.plaza-description :deep(h1),
.plaza-description :deep(h2),
.plaza-description :deep(h3) {
  @apply mb-2 mt-3 font-semibold text-gray-900 first:mt-0 dark:text-white;
}

.plaza-description :deep(p) {
  @apply mb-2 text-gray-700 last:mb-0 dark:text-dark-200;
}

.plaza-description :deep(a) {
  @apply text-primary-600 underline underline-offset-4 hover:text-primary-700 dark:text-primary-300;
}

.plaza-description :deep(ul) {
  @apply mb-2 list-disc pl-5;
}

.plaza-description :deep(ol) {
  @apply mb-2 list-decimal pl-5;
}

.plaza-description :deep(li) {
  @apply mb-0.5 text-gray-700 dark:text-dark-200;
}

.plaza-description :deep(code) {
  @apply rounded bg-gray-100 px-1.5 py-0.5 font-mono text-xs dark:bg-dark-800;
}

.plaza-description :deep(blockquote) {
  @apply my-2 border-l-4 border-gray-300 pl-3 text-gray-600 dark:border-dark-600 dark:text-dark-300;
}
</style>
