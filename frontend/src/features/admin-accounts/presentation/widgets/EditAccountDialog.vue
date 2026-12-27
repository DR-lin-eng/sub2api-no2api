<template>
  <BaseDialog
    :show="show"
    :title="t('admin.accounts.editAccount')"
    width="drawer"
    :close-label="t('common.close')"
    @close="handleClose"
  >
    <template #after-title>
      <EditAccountHeaderMeta
        v-if="account"
        :account="account"
        :name="state.form.name"
        :status="state.form.status"
      />
    </template>
    <form
      v-if="account"
      id="edit-account-form"
      @submit.prevent="handleSubmit"
      class="mx-auto max-w-7xl"
      @invalid.capture="revealInvalid"
    >
      <AccountFormTabs :openai="account.platform === 'openai'" :badges="state.tabBadges.value" v-model="tab" />

      <div v-show="tab === 'connection'" data-account-tab="connection" class="space-y-5">
        <div class="grid items-start gap-5 lg:grid-cols-2">
          <AccountSectionCard
            icon="key"
            :title="t('admin.accounts.providerSetup.basicsAndCredentials')"
          >
            <EditAccountCredentialFields :context="editAccountCredentialContext" />
          </AccountSectionCard>

          <EditAccountScheduleCard
            :advanced="editAccountAdvancedContext"
            :credential="editAccountCredentialContext"
            :policy="editAccountPolicyContext"
          />
        </div>
        <GrokAccountPanels v-if="show && account.platform === 'grok'" :account="account" @updated="emit('updated', $event)" />
      </div>

      <div v-if="account.platform === 'openai'" v-show="tab === 'openai'" data-account-tab="openai" class="mx-auto max-w-5xl space-y-5">
        <EditOpenAISettings :context="editAccountAdvancedContext" :policy="editAccountPolicyContext">
          <template #connection-extra>
            <EditResponsesSettings :context="editAccountAdvancedContext" />
          </template>
          <template #models-tools-extra>
            <OpenAIImageSizeTiersField v-model="openAIImageSizeTiers" />
          </template>
        </EditOpenAISettings>
      </div>

      <div v-show="tab === 'scheduling'" data-account-tab="scheduling" class="mx-auto max-w-5xl space-y-5">
        <EditAccountAdvancedFields :context="editAccountAdvancedContext" />
        <EditAccountResilienceFields :context="editAccountCredentialContext" />
        <EditAccountPolicyFields :context="editAccountPolicyContext" />
      </div>
    </form>

    <template #footer>
      <EditAccountDialogFooter
        v-if="account"
        :submitting="state.submitting.value"
        :is-simple-mode="isSimpleMode"
        :is-spark-shadow="state.isSparkShadow.value"
        :group-count="state.form.group_ids.length"
        :proxy-id="state.form.proxy_id"
        :proxies="availableProxies"
        :concurrency="resolvePositiveIntInput(state.form.concurrency)"
        @close="handleClose"
      />
    </template>
  </BaseDialog>

  <!-- Mixed Channel Warning Dialog -->
  <ConfirmDialog
    :show="state.showMixedChannelWarning.value"
    :title="t('admin.accounts.mixedChannelWarningTitle')"
    :message="state.mixedChannelWarningMessageText.value"
    :confirm-text="t('common.confirm')"
    :cancel-text="t('common.cancel')"
    :danger="true"
    @confirm="handleMixedChannelConfirm"
    @cancel="handleMixedChannelCancel"
  />
</template>

<script setup lang="ts">
import { resolvePositiveIntInput } from '@/core/utils/numberInput'
import { computed, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/common/widgets/feedback/BaseDialog.vue'
import ConfirmDialog from '@/common/widgets/feedback/ConfirmDialog.vue'
import { useAppStore } from '@/core/stores/appStore'
import { useAuthStore } from '@/features/auth'
import { syncUpstreamModels } from '@/features/admin-accounts/data/datasources/adminAccountActions'
import { getWebSearchEmulationConfig } from '@/features/admin-settings/data/datasources/adminSettingsQueries'
import { list as listTLSFingerprintProfiles } from '@/features/admin-settings/data/datasources/tlsFingerprintProfileDatasource'
import type { Account, AdminGroup, Proxy } from '@/types'
import AccountFormTabs from './AccountFormTabs.vue'
import AccountSectionCard from './AccountSectionCard.vue'
import GrokAccountPanels from './GrokAccountPanels.vue'
import OpenAIImageSizeTiersField from './OpenAIImageSizeTiersField.vue'
import EditAccountAdvancedFields from './edit/EditAccountAdvancedFields.vue'
import EditAccountCredentialFields from './edit/EditAccountCredentialFields.vue'
import EditAccountDialogFooter from './edit/EditAccountDialogFooter.vue'
import EditAccountHeaderMeta from './edit/EditAccountHeaderMeta.vue'
import EditAccountPolicyFields from './edit/EditAccountPolicyFields.vue'
import EditAccountResilienceFields from './edit/EditAccountResilienceFields.vue'
import EditAccountScheduleCard from './edit/EditAccountScheduleCard.vue'
import EditOpenAISettings from './edit/EditOpenAISettings.vue'
import EditResponsesSettings from './edit/EditResponsesSettings.vue'
import { useAccountFormTab } from '../composables/useAccountFormTab'
import { useEditAccountActions } from '../composables/useEditAccountActions'
import { useEditAccountFormState } from '../composables/useEditAccountFormState'
import { syncEditAccountFormFromAccount } from '../composables/useEditAccountHydration'
import { useEditAccountSubmission } from '../composables/useEditAccountSubmission'

interface Props {
  show: boolean
  account: Account | null
  proxies: Proxy[]
  groups: AdminGroup[]
}

const props = defineProps<Props>()
const emit = defineEmits<{
  close: []
  updated: [account: Account]
}>()

const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const { tab, revealInvalid } = useAccountFormTab()

watch(() => [props.show, props.account?.id], () => { tab.value = 'connection' })

const activeAccount = computed(() => props.account as Account)
const availableGroups = computed(() => props.groups)
const availableProxies = computed(() => props.proxies)
const isSimpleMode = computed(() => authStore.isSimpleMode)

const notifications = {
  showError: (message: string) => appStore.showError(message),
  showSuccess: (message: string) => appStore.showSuccess(message),
  showInfo: (message: string) => appStore.showInfo(message),
}

const state = useEditAccountFormState({
  account: () => props.account,
  t,
  notifications,
})

const { openAIImageSizeTiers } = state

// Load global feature states once
if (props.account?.platform !== 'multimodal') {
  getWebSearchEmulationConfig()
    .then((cfg) => {
      state.webSearchGlobalEnabled.value = cfg?.enabled === true && (cfg?.providers?.length ?? 0) > 0
    })
    .catch(() => {
      state.webSearchGlobalEnabled.value = false
    })
}

state.loadQuotaNotifyGlobal()

async function loadTLSProfiles() {
  try {
    const profiles = await listTLSFingerprintProfiles()
    state.tlsFingerprintProfiles.value = profiles.map((p) => ({ id: p.id, name: p.name }))
  } catch {
    state.tlsFingerprintProfiles.value = []
  }
}

watch(
  [() => props.show, () => props.account],
  ([show, newAccount], [wasShow, previousAccount]) => {
    if (!show || !newAccount) return
    if (!wasShow || newAccount !== previousAccount) {
      syncEditAccountFormFromAccount(state, newAccount)
      void loadTLSProfiles()
    }
  },
  { immediate: true }
)

const {
  submissionContext,
  editAccountCredentialContext,
  editAccountAdvancedContext,
  editAccountPolicyContext,
} = useEditAccountActions({
  state,
  account: () => props.account,
  activeAccount,
  availableGroups,
  availableProxies,
  isSimpleMode,
  t,
  notifications,
  syncUpstreamModels,
  onClose: () => emit('close'),
  onUpdated: (updated) => emit('updated', updated),
})

const {
  handleClose,
  handleMixedChannelCancel,
  handleMixedChannelConfirm,
  handleSubmit,
} = useEditAccountSubmission(submissionContext)
</script>
