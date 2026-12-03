<template>
  <BaseDialog :show="show" :title="t('admin.riskControl.settingsTitle')" width="extra-wide" @close="handleRequestClose">
    <div class="space-y-6">
      <div
        role="tablist"
        :aria-label="t('admin.riskControl.settingsTitle')"
        class="flex gap-2 overflow-x-auto border-b border-gray-100 pb-3 dark:border-dark-700"
      >
        <button
          v-for="(tab, idx) in settingsTabs"
          :id="`risk-settings-tab-${tab.id}`"
          :key="tab.id"
          type="button"
          role="tab"
          :aria-selected="activeTab === tab.id"
          :aria-controls="`risk-settings-panel-${tab.id}`"
          :tabindex="activeTab === tab.id ? 0 : -1"
          class="inline-flex items-center gap-1.5 whitespace-nowrap rounded-lg px-3 py-2 text-sm font-medium transition-colors focus:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40"
          :class="activeTab === tab.id ? 'bg-primary-50 text-primary-700 dark:bg-primary-900/30 dark:text-primary-300' : 'text-gray-500 hover:bg-gray-50 hover:text-gray-900 dark:text-gray-400 dark:hover:bg-dark-700 dark:hover:text-white'"
          @click="emit('update:activeTab', tab.id)"
          @keydown.right.prevent="focusRelativeTab(idx, 1)"
          @keydown.left.prevent="focusRelativeTab(idx, -1)"
        >
          <span>{{ tab.label }}</span>
          <span
            v-if="errorTabs.has(tab.id)"
            class="h-2 w-2 rounded-full bg-red-500"
            :data-testid="`tab-error-dot-${tab.id}`"
            aria-hidden="true"
          ></span>
          <span
            v-else-if="dirtyTabs.has(tab.id)"
            class="h-2 w-2 rounded-full bg-amber-500"
            :data-testid="`tab-dirty-dot-${tab.id}`"
            aria-hidden="true"
          ></span>
        </button>
      </div>

      <div
        :id="`risk-settings-panel-${activeTab}`"
        role="tabpanel"
        :aria-labelledby="`risk-settings-tab-${activeTab}`"
      >
        <BasicEngineTab
          v-if="activeTab === 'basic'"
          v-model:draft-form="draftForm"
          :mode-options="modeOptions"
          :proxies="proxies"
          :active-engine-defaults="activeEngineDefaults"
          :field-errors="fieldErrors"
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
          @switch-engine="emit('switch-engine', $event)"
          @test-api-keys="emit('test-api-keys', $event)"
          @toggle-clear-api-key="emit('toggle-clear-api-key')"
          @set-api-keys-mode="emit('set-api-keys-mode', $event)"
          @toggle-delete-stored-api-key="emit('toggle-delete-stored-api-key', $event)"
          @toggle-expand-rows="emit('toggle-expand-rows')"
        />

        <AuditSandboxTab
          v-else-if="activeTab === 'sandbox'"
          :draft-form="draftForm"
          :prompt="moderationTestPrompt"
          :images="moderationTestImages"
          :result="moderationTestResult"
          :score-rows="moderationScoreRows"
          :api-key-testing="apiKeyTesting"
          :input-api-key-count="inputApiKeyCount"
          :effective-stored-api-key-count="effectiveStoredApiKeyCount"
          :pending-deleted-api-key-count="pendingDeletedApiKeyCount"
          :stored-api-key-test-button-text="storedApiKeyTestButtonText"
          @update:prompt="emit('update:moderationTestPrompt', $event)"
          @upload-image="emit('upload-image', $event)"
          @drop-image="emit('drop-image', $event)"
          @paste-image="emit('paste-image', $event)"
          @remove-image="emit('remove-image', $event)"
          @clear="emit('clear-moderation-test')"
          @test-api-keys="emit('test-api-keys', $event)"
        />

        <ScopeSettingsTab
          v-else-if="activeTab === 'scope'"
          v-model:draft-form="draftForm"
          :groups="groups"
          :model-filter-options="modelFilterOptions"
          :field-errors="fieldErrors"
          :is-group-selected="isGroupSelected"
          @toggle-group="emit('toggle-group', $event)"
          @select-groups="emit('select-groups', $event)"
          @clear-selected-groups="emit('clear-selected-groups')"
          @set-model-filter-type="emit('set-model-filter-type', $event)"
        >
          <template #model-whitelist-selector>
            <slot name="model-whitelist-selector" />
          </template>
        </ScopeSettingsTab>

        <RuntimeSettingsTab
          v-else-if="activeTab === 'runtime'"
          v-model:draft-form="draftForm"
          :status="status"
          :field-errors="fieldErrors"
          :flagged-hash-input="flaggedHashInput"
          :is-flagged-hash-input-valid="isFlaggedHashInputValid"
          :hash-action-loading="hashActionLoading"
          @update:flagged-hash-input="emit('update:flaggedHashInput', $event)"
          @delete-hash="emit('delete-hash')"
          @request-clear-hashes="emit('request-clear-hashes')"
        />

        <ResponseSettingsTab
          v-else-if="activeTab === 'response'"
          v-model:draft-form="draftForm"
          :field-errors="fieldErrors"
        />

        <ThresholdsSettingsTab
          v-else-if="activeTab === 'riskThresholds'"
          v-model:draft-form="draftForm"
          :field-errors="fieldErrors"
          @reset-all="emit('reset-thresholds')"
          @reset-single="emit('reset-single-threshold', $event)"
          @apply-preset="emit('apply-threshold-preset', $event)"
        />

        <KeywordsSettingsTab
          v-else-if="activeTab === 'keywords'"
          v-model:draft-form="draftForm"
          :keyword-blocking-mode-options="keywordBlockingModeOptions"
          :keyword-notice="keywordNotice"
          :field-errors="fieldErrors"
        />

        <RetentionSettingsTab
          v-else
          v-model:draft-form="draftForm"
          :status="status"
          :field-errors="fieldErrors"
        />
      </div>
    </div>

    <template #footer>
      <div class="flex items-center justify-between gap-3">
        <span v-if="isDirty" class="text-xs font-medium text-amber-600 dark:text-amber-400" data-testid="unsaved-changes-indicator">
          {{ t('admin.riskControl.unsavedChangesIndicator') }}
        </span>
        <span v-else></span>
        <div class="flex justify-end gap-2">
          <button type="button" class="btn btn-secondary" @click="handleRequestClose">{{ t('common.cancel') }}</button>
          <button type="button" class="btn btn-primary inline-flex items-center gap-2" :disabled="saving" @click="emit('save')">
            <Icon v-if="saving" name="refresh" size="sm" class="animate-spin" />
            <Icon v-else name="check" size="sm" />
            {{ saving ? t('common.saving') : t('admin.riskControl.saveConfig') }}
          </button>
        </div>
      </div>
    </template>
  </BaseDialog>

  <ConfirmDialog
    :show="discardConfirmOpen"
    :title="t('admin.riskControl.discardChangesTitle')"
    :message="t('admin.riskControl.discardChangesMessage')"
    :confirm-text="t('admin.riskControl.discardChangesConfirm')"
    :cancel-text="t('admin.riskControl.discardChangesKeepEditing')"
    :danger="true"
    :z-index="60"
    @confirm="confirmDiscard"
    @cancel="discardConfirmOpen = false"
  />
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/common/widgets/feedback/BaseDialog.vue'
import ConfirmDialog from '@/common/widgets/feedback/ConfirmDialog.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import BasicEngineTab from '@/features/admin-risk-control/presentation/widgets/settings/BasicEngineTab.vue'
import AuditSandboxTab from '@/features/admin-risk-control/presentation/widgets/settings/AuditSandboxTab.vue'
import ScopeSettingsTab from '@/features/admin-risk-control/presentation/widgets/settings/ScopeSettingsTab.vue'
import RuntimeSettingsTab from '@/features/admin-risk-control/presentation/widgets/settings/RuntimeSettingsTab.vue'
import ResponseSettingsTab from '@/features/admin-risk-control/presentation/widgets/settings/ResponseSettingsTab.vue'
import ThresholdsSettingsTab from '@/features/admin-risk-control/presentation/widgets/settings/ThresholdsSettingsTab.vue'
import KeywordsSettingsTab from '@/features/admin-risk-control/presentation/widgets/settings/KeywordsSettingsTab.vue'
import RetentionSettingsTab from '@/features/admin-risk-control/presentation/widgets/settings/RetentionSettingsTab.vue'
import type { OptionCardItem } from '@/features/admin-risk-control/presentation/widgets/OptionCardGroup.vue'
import type {
  ContentModerationAPIKeyStatus,
  ContentModerationModelFilterType,
  ContentModerationRuntimeStatus,
  ContentModerationTestAuditResult,
  ModerationEngine,
} from '@/features/admin-risk-control/data/datasources/adminRiskControlDatasource'
import type { RiskControlDraftForm } from '@/features/admin-risk-control/presentation/composables/useRiskControlConfig'
import type {
  RiskControlFieldErrors,
  RiskThresholdPreset,
} from '@/features/admin-risk-control/presentation/composables/riskControlValidation'
import type { RiskControlSettingsTab } from '@/features/admin-risk-control/presentation/composables/useRiskControlOptions'
import type { ModerationTestImageItem } from '@/features/admin-risk-control/presentation/composables/useModerationTestImages'
import type {
  APIKeysWriteMode,
  ModerationScoreRow,
} from '@/features/admin-risk-control/presentation/composables/useRiskControlApiKeys'
import type { AdminGroup, Proxy, SelectOption } from '@/types'

const { t } = useI18n()

const draftForm = defineModel<RiskControlDraftForm>('draftForm', { required: true })

const props = defineProps<{
  show: boolean
  saving: boolean
  activeTab: RiskControlSettingsTab
  settingsTabs: Array<{ id: RiskControlSettingsTab; label: string }>
  status: ContentModerationRuntimeStatus | null
  groups: AdminGroup[]
  proxies: Proxy[]
  modeOptions: SelectOption[]
  modelFilterOptions: OptionCardItem[]
  keywordBlockingModeOptions: OptionCardItem[]
  keywordNotice: {
    icon: 'infoCircle' | 'exclamationTriangle'
    toneClass: string
    iconClass: string
    titleClass: string
    title: string
    description: string
  }
  activeEngineDefaults: { base_url: string; model: string }
  fieldErrors: RiskControlFieldErrors
  errorTabs: Set<RiskControlSettingsTab>
  dirtyTabs: Set<RiskControlSettingsTab>
  isDirty: boolean
  apiKeyTesting: boolean
  inputApiKeyCount: number
  effectiveStoredApiKeyCount: number
  pendingDeletedApiKeyCount: number
  storedApiKeyTestButtonText: string
  apiKeysPlaceholder: string
  apiKeysModeHint: string
  apiKeyRows: ContentModerationAPIKeyStatus[]
  visibleApiKeyRows: ContentModerationAPIKeyStatus[]
  hiddenApiKeyRowCount: number
  canToggleApiKeyRows: boolean
  apiKeyRowsExpanded: boolean
  isStoredApiKeyPendingDelete: (row: ContentModerationAPIKeyStatus) => boolean
  moderationTestPrompt: string
  moderationTestImages: ModerationTestImageItem[]
  moderationTestResult: ContentModerationTestAuditResult | null
  moderationScoreRows: ModerationScoreRow[]
  isGroupSelected: (groupID: number) => boolean
  flaggedHashInput: string
  isFlaggedHashInputValid: boolean
  hashActionLoading: boolean
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'save'): void
  (e: 'update:activeTab', tab: RiskControlSettingsTab): void
  (e: 'switch-engine', engine: ModerationEngine): void
  (e: 'test-api-keys', useInputKeys: boolean): void
  (e: 'toggle-clear-api-key'): void
  (e: 'set-api-keys-mode', mode: APIKeysWriteMode): void
  (e: 'toggle-delete-stored-api-key', row: ContentModerationAPIKeyStatus): void
  (e: 'toggle-expand-rows'): void
  (e: 'update:moderationTestPrompt', value: string): void
  (e: 'upload-image', event: Event): void
  (e: 'drop-image', event: DragEvent): void
  (e: 'paste-image', event: ClipboardEvent): void
  (e: 'remove-image', index: number): void
  (e: 'clear-moderation-test'): void
  (e: 'toggle-group', groupID: number): void
  (e: 'select-groups', groupIDs: number[]): void
  (e: 'clear-selected-groups'): void
  (e: 'set-model-filter-type', type: ContentModerationModelFilterType): void
  (e: 'update:flaggedHashInput', value: string): void
  (e: 'delete-hash'): void
  (e: 'request-clear-hashes'): void
  (e: 'reset-thresholds'): void
  (e: 'reset-single-threshold', category: string): void
  (e: 'apply-threshold-preset', preset: RiskThresholdPreset): void
}>()

const discardConfirmOpen = ref(false)

function handleRequestClose() {
  if (props.saving) return
  if (props.isDirty) {
    discardConfirmOpen.value = true
    return
  }
  emit('close')
}

function confirmDiscard() {
  discardConfirmOpen.value = false
  emit('close')
}

function focusRelativeTab(currentIndex: number, delta: number) {
  const total = props.settingsTabs.length
  if (total === 0) return
  const nextIndex = (currentIndex + delta + total) % total
  const nextTab = props.settingsTabs[nextIndex]
  if (!nextTab) return
  emit('update:activeTab', nextTab.id)
  const el = document.getElementById(`risk-settings-tab-${nextTab.id}`)
  el?.focus()
}
</script>
