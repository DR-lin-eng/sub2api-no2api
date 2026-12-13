<template>
  <AppLayout>
    <div class="space-y-6">
      <div v-if="loading" class="flex items-center justify-center py-16">
        <div class="h-8 w-8 animate-spin rounded-full border-b-2 border-primary-600"></div>
      </div>

      <template v-else>
        <div class="flex flex-col gap-4 lg:flex-row lg:items-center lg:justify-between">
          <div>
            <h1 class="text-2xl font-semibold text-gray-900 dark:text-white">{{ t('admin.riskControl.title') }}</h1>
            <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('admin.riskControl.description') }}</p>
          </div>
          <div class="flex flex-wrap items-center gap-2">
            <button type="button" class="btn btn-secondary inline-flex items-center gap-2" :disabled="statusLoading" @click="loadStatus(false)">
              <Icon name="refresh" size="sm" :class="statusLoading ? 'animate-spin' : ''" />
              {{ t('admin.riskControl.refreshStatus') }}
            </button>
            <button type="button" class="btn btn-secondary inline-flex items-center gap-2" data-testid="open-sandbox-btn" @click="openSettings('sandbox')">
              <Icon name="beaker" size="sm" />
              {{ t('admin.riskControl.openSandbox') }}
            </button>
            <button type="button" class="btn btn-primary inline-flex items-center gap-2" @click="openSettings('basic')">
              <Icon name="cog" size="sm" />
              {{ t('admin.riskControl.openSettings') }}
            </button>
          </div>
        </div>

        <RiskControlOverviewCards :items="overviewItems" />
        <RiskControlRuntimeCards
          :status="status"
          :mode="savedConfig.mode"
          :worker-count="savedConfig.worker_count"
          :queue-size="savedConfig.queue_size"
        />

        <RiskControlRecordsPanel
          :logs="logs"
          :loading="logsLoading"
          :filters="filters"
          :result-options="resultOptions"
          :group-filter-options="groupFilterOptions"
          :endpoint-options="endpointOptions"
          :model-filter-summary="savedModelFilterSummary"
          :model-filter-preview-models="savedModelFilterPreviewModels"
          :hidden-model-filter-model-count="savedHiddenModelFilterModelCount"
          :pagination="pagination"
          :unbanning-user-id="unbanningUserID"
          @refresh="loadLogs"
          @reload="reloadLogsFromFirstPage"
          @page-change="onPageChange"
          @page-size-change="onPageSizeChange"
          @unban="unbanUser"
          @update-filter="updateLogFilter"
        />
      </template>

      <RiskControlSettingsDialog
        v-if="settingsOpen"
        v-model:draft-form="draftFormModel"
        :show="settingsOpen"
        :saving="saving"
        :active-tab="activeSettingsTab"
        :settings-tabs="settingsTabs"
        :status="status"
        :groups="groups"
        :proxies="proxies"
        :mode-options="modeOptions"
        :model-filter-options="modelFilterOptions"
        :keyword-blocking-mode-options="keywordBlockingModeOptions"
        :keyword-notice="keywordNotice"
        :active-engine-defaults="activeEngineDefaults"
        :field-errors="fieldErrors"
        :error-tabs="errorTabs"
        :dirty-tabs="dirtyTabs"
        :is-dirty="isDirty"
        :api-key-testing="apiKeyTesting"
        :input-api-key-count="inputApiKeyCount"
        :effective-stored-api-key-count="effectiveStoredApiKeyCount"
        :pending-deleted-api-key-count="pendingDeletedApiKeyCount"
        :stored-api-key-test-button-text="storedApiKeyTestButtonText"
        :api-keys-placeholder="apiKeysPlaceholder"
        :api-keys-mode-hint="apiKeysModeHint"
        :api-key-rows="apiKeyRows"
        :visible-api-key-rows="visibleApiKeyRows"
        :hidden-api-key-row-count="hiddenApiKeyRowCount"
        :can-toggle-api-key-rows="canToggleApiKeyRows"
        :api-key-rows-expanded="apiKeyRowsExpanded"
        :is-stored-api-key-pending-delete="isStoredApiKeyPendingDelete"
        :moderation-test-prompt="moderationTestPrompt"
        :moderation-test-images="moderationTestImages"
        :moderation-test-result="moderationTestResult"
        :moderation-score-rows="moderationScoreRows"
        :is-group-selected="isGroupSelected"
        :flagged-hash-input="flaggedHashInput"
        :is-flagged-hash-input-valid="isFlaggedHashInputValid"
        :hash-action-loading="hashActionLoading"
        @close="closeSettings"
        @save="handleSaveConfig"
        @update:active-tab="activeSettingsTab = $event"
        @switch-engine="switchModerationEngine"
        @test-api-keys="testApiKeys"
        @toggle-clear-api-key="toggleClearApiKey"
        @set-api-keys-mode="setAPIKeysMode"
        @toggle-delete-stored-api-key="toggleDeleteStoredApiKey"
        @toggle-expand-rows="apiKeyRowsExpanded = !apiKeyRowsExpanded"
        @update:moderation-test-prompt="moderationTestPrompt = $event"
        @upload-image="handleModerationImageUpload"
        @drop-image="handleModerationImageDrop"
        @paste-image="handleModerationImagePaste"
        @remove-image="removeModerationTestImage"
        @clear-moderation-test="clearModerationTestInput"
        @toggle-group="toggleGroup"
        @select-groups="selectGroups"
        @clear-selected-groups="clearSelectedGroups"
        @set-model-filter-type="setModelFilterType"
        @update:flagged-hash-input="flaggedHashInput = $event"
        @delete-hash="deleteFlaggedHash"
        @request-clear-hashes="requestClearFlaggedHashes"
        @reset-thresholds="resetRiskThresholds"
        @reset-single-threshold="resetSingleThreshold"
        @apply-threshold-preset="applyThresholdPreset"
      >
        <template #model-whitelist-selector>
          <ModelWhitelistSelector v-model="draftForm.model_filter_models" />
        </template>
      </RiskControlSettingsDialog>

      <ConfirmDialog
        :show="clearConfirmOpen"
        :title="t('admin.riskControl.clearFlaggedHashes')"
        :message="t('admin.riskControl.clearFlaggedHashesConfirm')"
        :danger="true"
        :loading="hashActionLoading"
        :z-index="60"
        @confirm="confirmClearFlaggedHashes"
        @cancel="cancelClearFlaggedHashes"
      />
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/common/widgets/layout/AppLayout.vue'
import ConfirmDialog from '@/common/widgets/feedback/ConfirmDialog.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import ModelWhitelistSelector from '@/features/admin-accounts/modelWhitelistSelector'
import RiskControlOverviewCards from '@/features/admin-risk-control/presentation/widgets/RiskControlOverviewCards.vue'
import RiskControlRuntimeCards from '@/features/admin-risk-control/presentation/widgets/RiskControlRuntimeCards.vue'
import RiskControlRecordsPanel from '@/features/admin-risk-control/presentation/widgets/RiskControlRecordsPanel.vue'
import RiskControlSettingsDialog from '@/features/admin-risk-control/presentation/widgets/settings/RiskControlSettingsDialog.vue'
import { useRiskControlPolling } from '@/features/admin-risk-control/presentation/composables/useRiskControlPolling'
import {
  useRiskControlOptions,
  type RiskControlSettingsTab,
} from '@/features/admin-risk-control/presentation/composables/useRiskControlOptions'
import { useRiskControlLogs } from '@/features/admin-risk-control/presentation/composables/useRiskControlLogs'
import { useFlaggedHashes } from '@/features/admin-risk-control/presentation/composables/useFlaggedHashes'
import {
  buildApiKeyHealthSummary,
  useRiskControlApiKeys,
} from '@/features/admin-risk-control/presentation/composables/useRiskControlApiKeys'
import { useRiskControlConfig } from '@/features/admin-risk-control/presentation/composables/useRiskControlConfig'
import { formatRiskNumber } from '@/features/admin-risk-control/presentation/composables/riskControlFormResolvers'
import { proxiesAPI } from '@/features/admin-proxies/data/datasources/adminProxiesDatasource'
import { riskControlAPI } from '@/features/admin-risk-control/data/datasources/adminRiskControlDatasource'
import { getAll as getAllAdminGroups } from '@/features/admin-groups/data/datasources/adminGroupQueries'
import type {
  ContentModerationRuntimeStatus,
  ModerationEngine,
  ModerationMode,
} from '@/features/admin-risk-control/data/datasources/adminRiskControlDatasource'
import type { AdminGroup, Proxy } from '@/types'
import { useAppStore } from '@/core/stores/appStore'
import { extractApiErrorMessage } from '@/core/utils/apiError'

type OverviewIcon = 'shield' | 'key' | 'users' | 'document'
type OverviewItem = {
  key: string
  label: string
  value: string
  meta: string
  icon: OverviewIcon
  iconClass: string
  badge?: string
  badgeClass?: string
}

const { t } = useI18n()
const appStore = useAppStore()

const loading = ref(true)
const statusLoading = ref(false)
const settingsOpen = ref(false)
const activeSettingsTab = ref<RiskControlSettingsTab>('basic')
const groups = ref<AdminGroup[]>([])
const proxies = ref<Proxy[]>([])
const status = ref<ContentModerationRuntimeStatus | null>(null)

const {
  logs,
  logsLoading,
  unbanningUserID,
  pagination,
  filters,
  loadLogs,
  reloadLogsFromFirstPage,
  updateLogFilter,
  onPageChange,
  onPageSizeChange,
  unbanUser,
} = useRiskControlLogs()

const {
  flaggedHashInput,
  isFlaggedHashInputValid,
  hashActionLoading,
  clearConfirmOpen,
  deleteFlaggedHash,
  requestClearFlaggedHashes,
  cancelClearFlaggedHashes,
  confirmClearFlaggedHashes,
} = useFlaggedHashes({ refreshStatus: loadStatus })

let resetTransientApiKeysFn: (clearTestResult?: boolean) => void = () => {}
const pendingDeleteHashesBridge = ref<string[]>([])

const {
  savedConfig,
  draftForm,
  saving,
  savedEngine,
  activeEngineDefaults,
  fieldErrors,
  errorTabs,
  dirtyTabs,
  isDirty,
  applySavedConfig,
  resetDraftFromSaved,
  switchModerationEngine,
  toggleGroup,
  isGroupSelected,
  selectGroups,
  clearSelectedGroups,
  setModelFilterType,
  resetRiskThresholds,
  applyThresholdPreset,
  resetSingleThreshold,
  saveConfig,
} = useRiskControlConfig({
  pendingDeleteApiKeyHashes: pendingDeleteHashesBridge,
  onEngineSwitch: () => resetTransientApiKeysFn(true),
  onResetTransientApiKeys: (clearTestResult) => resetTransientApiKeysFn(clearTestResult),
})

const {
  apiKeyTesting,
  apiKeyRowsExpanded,
  moderationTestPrompt,
  moderationTestImages,
  moderationTestResult,
  inputApiKeyCount,
  pendingDeletedApiKeyCount,
  effectiveStoredApiKeyCount,
  apiKeysPlaceholder,
  apiKeysModeHint,
  storedApiKeyTestButtonText,
  apiKeyRows,
  visibleApiKeyRows,
  hiddenApiKeyRowCount,
  canToggleApiKeyRows,
  moderationScoreRows,
  removeModerationTestImage,
  handleModerationImageUpload,
  handleModerationImageDrop,
  handleModerationImagePaste,
  isStoredApiKeyPendingDelete,
  toggleClearApiKey,
  setAPIKeysMode,
  toggleDeleteStoredApiKey,
  prunePendingDeleteAPIKeyHashes,
  testApiKeys,
  clearModerationTestInput,
  resetTransientState,
} = useRiskControlApiKeys({
  draftForm,
  savedEngine,
  status,
  pendingDeleteApiKeyHashes: pendingDeleteHashesBridge,
  refreshStatus: loadStatus,
})

resetTransientApiKeysFn = resetTransientState

const draftFormModel = computed({
  get: () => draftForm,
  set: (value) => Object.assign(draftForm, value),
})

const {
  endpointOptions,
  groupFilterOptions,
  keywordBlockingModeOptions,
  keywordNotice,
  modeOptions,
  modelFilterOptions,
  resultOptions,
  settingsTabs,
} = useRiskControlOptions(t, groups, draftForm)

const savedModelFilterSummary = computed(() => {
  if (savedConfig.value.model_filter_type === 'include') {
    return t('admin.riskControl.modelFilterIncludeSummary', { count: savedConfig.value.model_filter_models.length })
  }
  if (savedConfig.value.model_filter_type === 'exclude') {
    return t('admin.riskControl.modelFilterExcludeSummary', { count: savedConfig.value.model_filter_models.length })
  }
  return t('admin.riskControl.modelFilterAllSummary')
})

const savedModelFilterPreviewModels = computed(() => savedConfig.value.model_filter_models.slice(0, 6))
const savedHiddenModelFilterModelCount = computed(() =>
  Math.max(0, savedConfig.value.model_filter_models.length - savedModelFilterPreviewModels.value.length),
)

const savedApiKeyHealthSummary = computed(() => {
  const rows = status.value?.api_key_statuses?.length
    ? status.value.api_key_statuses
    : savedConfig.value.api_key_statuses
  return buildApiKeyHealthSummary(
    rows,
    savedConfig.value.api_key_count,
    savedConfig.value.api_key_configured,
    t,
  )
})

const runtimeBadgeText = computed(() => {
  if (!status.value?.risk_control_enabled) return t('admin.riskControl.riskSwitchOff')
  if (!savedConfig.value.enabled || savedConfig.value.mode === 'off') return t('admin.riskControl.overview.disabled')
  return t('admin.riskControl.overview.enabled')
})

const runtimeBadgeClass = computed(() => {
  if (!status.value?.risk_control_enabled || !savedConfig.value.enabled || savedConfig.value.mode === 'off') {
    return 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300'
  }
  return 'bg-emerald-50 text-emerald-700 dark:bg-emerald-900/20 dark:text-emerald-300'
})

const overviewItems = computed<OverviewItem[]>(() => [
  {
    key: 'status',
    label: t('admin.riskControl.overview.status'),
    value: savedConfig.value.enabled ? t('admin.riskControl.overview.enabled') : t('admin.riskControl.overview.disabled'),
    meta: `${modeLabel(savedConfig.value.mode)} · ${engineLabel(savedConfig.value.engine)}`,
    icon: 'shield',
    iconClass: savedConfig.value.enabled
      ? 'bg-emerald-50 text-emerald-600 dark:bg-emerald-900/20 dark:text-emerald-300'
      : 'bg-gray-100 text-gray-500 dark:bg-dark-700 dark:text-gray-400',
    badge: runtimeBadgeText.value,
    badgeClass: runtimeBadgeClass.value,
  },
  {
    key: 'api-key',
    label: t('admin.riskControl.overview.apiKey'),
    value: savedConfig.value.api_key_configured
      ? t('admin.riskControl.apiKeyCount', { count: savedConfig.value.api_key_count })
      : t('admin.riskControl.notConfigured'),
    meta: savedConfig.value.api_key_configured
      ? savedApiKeyHealthSummary.value || savedConfig.value.model || '-'
      : savedConfig.value.model || '-',
    icon: 'key',
    iconClass: 'bg-sky-50 text-sky-600 dark:bg-sky-900/20 dark:text-sky-300',
  },
  {
    key: 'scope',
    label: t('admin.riskControl.overview.groupScope'),
    value: savedConfig.value.all_groups ? t('admin.riskControl.allGroups') : String(savedConfig.value.group_ids.length),
    meta: savedModelFilterSummary.value,
    icon: 'users',
    iconClass: 'bg-violet-50 text-violet-600 dark:bg-violet-900/20 dark:text-violet-300',
  },
  {
    key: 'logs',
    label: t('admin.riskControl.overview.logs'),
    value: formatRiskNumber(pagination.total),
    meta: t('admin.riskControl.overview.currentFilter'),
    icon: 'document',
    iconClass: 'bg-amber-50 text-amber-600 dark:bg-amber-900/20 dark:text-amber-300',
  },
])

async function loadAll() {
  loading.value = true
  try {
    const [config, groupItems, runtimeStatus, proxyItems] = await Promise.all([
      riskControlAPI.getConfig(),
      getAllAdminGroups(),
      riskControlAPI.getStatus(),
      proxiesAPI.getAll().catch(() => [] as Proxy[]),
      loadLogs(),
    ])
    applySavedConfig(config)
    groups.value = groupItems
    proxies.value = proxyItems
    status.value = runtimeStatus
    prunePendingDeleteAPIKeyHashes()
  } catch (err: unknown) {
    appStore.showError(extractApiErrorMessage(err, t('admin.riskControl.loadFailed')))
  } finally {
    loading.value = false
  }
}

async function loadStatus(silent = true) {
  statusLoading.value = true
  try {
    const runtimeStatus = await riskControlAPI.getStatus()
    status.value = runtimeStatus
    prunePendingDeleteAPIKeyHashes()
  } catch (err: unknown) {
    if (!silent) {
      appStore.showError(extractApiErrorMessage(err, t('admin.riskControl.statusFailed')))
    }
  } finally {
    statusLoading.value = false
  }
}

function openSettings(tab: RiskControlSettingsTab = 'basic') {
  resetDraftFromSaved()
  activeSettingsTab.value = tab
  settingsOpen.value = true
}

function closeSettings() {
  settingsOpen.value = false
  resetDraftFromSaved()
}

async function handleSaveConfig() {
  const result = await saveConfig()
  if (!result.ok) {
    if (result.firstErrorTab) {
      activeSettingsTab.value = result.firstErrorTab
    }
    return
  }
  settingsOpen.value = false
  await Promise.all([loadStatus(true), loadLogs()])
}

function engineLabel(engine: ModerationEngine | string): string {
  if (engine === 'typesafe') return t('admin.riskControl.engineTypeSafe')
  if (engine === 'openai') return t('admin.riskControl.engineOpenAI')
  return engine || '-'
}

function modeLabel(mode: ModerationMode): string {
  const found = modeOptions.value.find((option) => option.value === mode)
  return found?.label ?? mode
}

useRiskControlPolling({
  loadInitial: loadAll,
  refreshStatus: loadStatus,
})
</script>
