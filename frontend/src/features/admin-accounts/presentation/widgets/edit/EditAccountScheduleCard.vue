<template>
  <AccountSectionCard
    icon="sliders"
    :title="t('admin.accounts.providerSetup.ownershipAndScheduling')"
  >
    <!-- Status -->
    <div>
      <label class="input-label">{{ t('common.status') }}</label>
      <Select v-model="form.status" :options="statusOptions" />
    </div>

    <!-- Antigravity scheduling flags -->
    <div
      v-if="account?.platform === 'antigravity'"
      class="space-y-2.5 rounded-lg border border-gray-200 bg-gray-50/50 p-3 dark:border-dark-600 dark:bg-dark-900/30"
    >
      <div class="flex items-center gap-2">
        <label class="flex cursor-not-allowed items-center gap-2 opacity-60">
          <input
            type="checkbox"
            v-model="mixedScheduling"
            disabled
            class="h-4 w-4 cursor-not-allowed rounded border-gray-300 text-primary-500 focus:ring-primary-500 dark:border-dark-500"
          />
          <span class="text-sm font-medium text-gray-700 dark:text-gray-300">
            {{ t('admin.accounts.mixedScheduling') }}
          </span>
        </label>
        <div class="group relative">
          <span class="inline-flex h-4 w-4 cursor-help items-center justify-center rounded-full bg-gray-200 text-xs text-gray-500 dark:bg-dark-600 dark:text-gray-400">?</span>
          <div class="pointer-events-none absolute left-0 top-full z-[100] mt-1.5 w-72 rounded bg-gray-900 px-3 py-2 text-xs text-white opacity-0 transition-opacity group-hover:opacity-100 dark:bg-gray-700">
            {{ t('admin.accounts.mixedSchedulingTooltip') }}
          </div>
        </div>
      </div>
      <div class="flex items-center gap-2">
        <label class="flex cursor-pointer items-center gap-2">
          <input
            type="checkbox"
            v-model="allowOverages"
            class="h-4 w-4 rounded border-gray-300 text-primary-500 focus:ring-primary-500 dark:border-dark-500"
          />
          <span class="text-sm font-medium text-gray-700 dark:text-gray-300">
            {{ t('admin.accounts.allowOverages') }}
          </span>
        </label>
        <div class="group relative">
          <span class="inline-flex h-4 w-4 cursor-help items-center justify-center rounded-full bg-gray-200 text-xs text-gray-500 dark:bg-dark-600 dark:text-gray-400">?</span>
          <div class="pointer-events-none absolute left-0 top-full z-[100] mt-1.5 w-72 rounded bg-gray-900 px-3 py-2 text-xs text-white opacity-0 transition-opacity group-hover:opacity-100 dark:bg-gray-700">
            {{ t('admin.accounts.allowOveragesTooltip') }}
          </div>
        </div>
      </div>
    </div>

    <!-- Group Selection (standard mode) -->
    <GroupSelector
      v-if="!isSimpleMode"
      v-model="form.group_ids"
      :groups="groups"
      :platform="account?.platform"
      :mixed-scheduling="mixedScheduling"
      data-tour="account-form-groups"
    />

    <!-- Proxy Selection (hidden for Spark shadow accounts) -->
    <div v-if="!isSparkShadow">
      <div class="mb-1 flex items-center gap-2">
        <label class="input-label mb-0">{{ t('admin.accounts.proxy') }}</label>
        <ProxyAdBanner />
      </div>
      <ProxySelector v-model="form.proxy_id" :proxies="proxies" />
    </div>

    <!-- Core Scheduling Parameters (2x2 balanced grid) -->
    <div class="grid grid-cols-2 gap-3.5">
      <div>
        <label class="input-label">{{ t('admin.accounts.concurrency') }}</label>
        <input
          v-model.number="form.concurrency"
          type="number"
          inputmode="numeric"
          min="1"
          step="1"
          placeholder="1"
          class="input"
          @blur="form.concurrency = normalizePositiveIntOnBlur(form.concurrency)"
        />
      </div>
      <div>
        <label class="input-label">{{ t('admin.accounts.loadFactor') }}</label>
        <input
          v-model.number="form.load_factor"
          type="number"
          inputmode="numeric"
          min="1"
          step="1"
          class="input"
          :placeholder="String(resolvePositiveIntInput(form.concurrency, 1))"
          @blur="form.load_factor = resolveOptionalPositiveIntInput(form.load_factor)"
        />
        <p class="input-hint">{{ t('admin.accounts.loadFactorHint') }}</p>
      </div>
      <div>
        <label class="input-label">{{ t('admin.accounts.priority') }}</label>
        <input
          v-model.number="form.priority"
          type="number"
          inputmode="numeric"
          min="1"
          step="1"
          placeholder="1"
          class="input"
          data-tour="account-form-priority"
          @blur="form.priority = normalizePositiveIntOnBlur(form.priority)"
        />
        <p class="input-hint">{{ t('admin.accounts.priorityHint') }}</p>
      </div>
      <div>
        <label class="input-label">{{ t('admin.accounts.billingRateMultiplier') }}</label>
        <input
          v-model.number="form.rate_multiplier"
          type="number"
          inputmode="decimal"
          min="0"
          step="0.001"
          placeholder="1"
          class="input disabled:cursor-not-allowed disabled:opacity-60"
          data-testid="account-rate-multiplier"
          :disabled="upstreamBillingRateSyncEnabled"
          @blur="form.rate_multiplier = normalizeNonNegativeNumberOnBlur(form.rate_multiplier)"
        />
        <p class="input-hint">
          {{
            t(
              upstreamBillingRateSyncEnabled
                ? 'admin.accounts.upstreamBilling.syncRateManagedHint'
                : 'admin.accounts.billingRateMultiplierHint'
            )
          }}
        </p>
      </div>
    </div>

    <!-- API Key Billing Safeguards & Upstream Rate Sync -->
    <div
      v-if="account.type === 'apikey'"
      class="space-y-3 rounded-lg border border-gray-200 bg-gray-50/50 p-3.5 dark:border-dark-600 dark:bg-dark-900/30"
    >
      <div class="flex items-center justify-between gap-3">
        <div class="min-w-0">
          <label class="input-label mb-0">
            {{ t('admin.accounts.upstreamBilling.autoDisableOnInsufficientBalance') }}
          </label>
          <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.accounts.upstreamBilling.autoDisableOnInsufficientBalanceHint') }}
          </p>
        </div>
        <Toggle
          v-model="autoDisableOnUpstreamInsufficientBalance"
          data-testid="auto-disable-on-insufficient-balance"
          :aria-label="t('admin.accounts.upstreamBilling.autoDisableOnInsufficientBalance')"
        />
      </div>

      <div
        v-if="isUpstreamBillingProbeEligible(account.platform, account.type)"
        class="space-y-3 border-t border-gray-200 pt-3 dark:border-dark-600"
      >
        <div class="flex items-center justify-between gap-3">
          <div class="min-w-0">
            <label class="input-label mb-0">{{ t('admin.accounts.upstreamBilling.autoProbe') }}</label>
            <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.accounts.upstreamBilling.autoProbeHint') }}
            </p>
          </div>
          <Toggle
            v-model="upstreamBillingAutoProbeEnabled"
            data-testid="upstream-billing-auto-probe"
            :aria-label="t('admin.accounts.upstreamBilling.autoProbe')"
          />
        </div>

        <div class="ml-3 space-y-3 border-l-2 border-gray-200 pl-3.5 dark:border-dark-600">
          <div class="flex items-center justify-between gap-3">
            <div class="min-w-0">
              <label class="input-label mb-0">
                {{ t('admin.accounts.upstreamBilling.syncRate') }}
              </label>
              <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
                {{ t('admin.accounts.upstreamBilling.syncRateHint') }}
              </p>
            </div>
            <Toggle
              v-model="upstreamBillingRateSyncEnabled"
              data-testid="upstream-billing-rate-sync"
              :aria-label="t('admin.accounts.upstreamBilling.syncRate')"
            />
          </div>

          <div class="flex items-center justify-between gap-3 border-t border-gray-200/80 pt-3 dark:border-dark-700">
            <div class="min-w-0">
              <label class="input-label mb-0">
                {{ t('admin.accounts.upstreamBilling.syncGroup') }}
              </label>
              <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
                {{ t('admin.accounts.upstreamBilling.syncGroupHint') }}
              </p>
              <button
                type="button"
                class="btn btn-secondary mt-1.5 inline-flex items-center gap-1.5 px-2.5 py-1 text-xs"
                data-testid="upstream-billing-group-preview"
                :disabled="groupPreviewLoading"
                @click="applyUpstreamGroupPreview"
              >
                <Icon name="refresh" size="xs" :class="groupPreviewLoading && 'animate-spin'" />
                {{ t('admin.accounts.upstreamBilling.previewGroup') }}
              </button>
            </div>
            <Toggle
              v-model="upstreamBillingGroupSyncEnabled"
              data-testid="upstream-billing-group-sync"
              :aria-label="t('admin.accounts.upstreamBilling.syncGroup')"
            />
          </div>
        </div>
      </div>
    </div>

    <!-- Expiry & Auto-Pause -->
    <div class="space-y-3 rounded-lg border border-gray-200 bg-gray-50/50 p-3.5 dark:border-dark-600 dark:bg-dark-900/30">
      <div>
        <div class="mb-1.5 flex items-center justify-between gap-2">
          <label class="input-label mb-0">{{ t('admin.accounts.expiresAt') }}</label>
          <div class="flex items-center gap-1.5">
            <button type="button" class="btn btn-secondary px-2 py-0.5 text-xs" @click="form.expires_at = getAccountExpiryTimestamp(1)">
              {{ t('payment.oneMonth') }}
            </button>
            <button type="button" class="btn btn-secondary px-2 py-0.5 text-xs" @click="form.expires_at = getAccountExpiryTimestamp(12)">
              {{ t('payment.oneYear') }}
            </button>
            <button
              v-if="form.expires_at !== null"
              type="button"
              class="rounded px-2 py-0.5 text-xs text-gray-500 hover:bg-gray-200/70 hover:text-gray-700 dark:text-gray-400 dark:hover:bg-dark-700 dark:hover:text-gray-200"
              @click="form.expires_at = null"
            >
              {{ t('common.clear') }}
            </button>
          </div>
        </div>
        <input v-model="expiresAtInput" type="datetime-local" class="input" />
        <p class="input-hint">
          {{ t('admin.accounts.expiresAtHint') }}
          {{ t('admin.accounts.expiresAtTimezoneHint', { timezone: browserTimeZone }) }}
        </p>
      </div>

      <div class="flex items-center justify-between gap-3 border-t border-gray-200 pt-3 dark:border-dark-600">
        <div class="min-w-0">
          <label class="input-label mb-0">{{ t('admin.accounts.autoPauseOnExpired') }}</label>
          <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.accounts.autoPauseOnExpiredDesc') }}
          </p>
        </div>
        <Toggle
          v-model="autoPauseOnExpired"
          :aria-label="t('admin.accounts.autoPauseOnExpired')"
        />
      </div>
    </div>
  </AccountSectionCard>
</template>

<script setup lang="ts">
import GroupSelector from '@/common/widgets/data/GroupSelector.vue'
import ProxyAdBanner from '@/common/widgets/data/ProxyAdBanner.vue'
import ProxySelector from '@/common/widgets/data/ProxySelector.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import Select from '@/common/widgets/forms/Select.vue'
import { ref, watch } from 'vue'
import Toggle from '@/common/widgets/forms/Toggle.vue'
import { defaultAPIKeyBaseURL } from '@/core/constants/account'
import { useAppStore } from '@/core/stores/appStore'
import { extractApiErrorMessage } from '@/core/utils/apiError'
import {
  normalizeNonNegativeNumberOnBlur,
  normalizePositiveIntOnBlur,
  resolveOptionalPositiveIntInput,
  resolvePositiveIntInput,
} from '@/core/utils/numberInput'
import { previewUpstreamGroup } from '../../../data/datasources/adminAccountActions'
import { getBrowserTimeZone } from '@/core/utils/format'
import AccountSectionCard from '../AccountSectionCard.vue'
import { getAccountExpiryTimestamp } from '../../accountExpiry'
import { isUpstreamBillingProbeEligible } from '../../upstreamBillingProbeEligibility'
import type {
  EditAccountAdvancedContext,
  EditAccountCredentialContext,
  EditAccountPolicyContext,
} from '../../accountEditorContext'

const props = defineProps<{
  advanced: EditAccountAdvancedContext
  credential: EditAccountCredentialContext
  policy: EditAccountPolicyContext
}>()

const browserTimeZone = getBrowserTimeZone()
const {
  account, expiresAtInput, form, isSparkShadow, proxies, t,
  upstreamBillingAutoProbeEnabled, upstreamBillingRateSyncEnabled, upstreamBillingGroupSyncEnabled,
} = props.advanced
const { autoDisableOnUpstreamInsufficientBalance, editApiKey, editBaseUrl } = props.credential
const {
  allowOverages, autoPauseOnExpired, groups, isSimpleMode,
  mixedScheduling, statusOptions,
} = props.policy
const appStore = useAppStore()
const groupPreviewLoading = ref(false)
watch(upstreamBillingGroupSyncEnabled, (enabled) => {
  if (enabled) upstreamBillingAutoProbeEnabled.value = true
})

// Fills the form with the upstream group's text; the admin still decides whether to save.
async function applyUpstreamGroupPreview() {
  if (!account.value) return
  groupPreviewLoading.value = true
  try {
    const defaultUrl = defaultAPIKeyBaseURL(account.value.platform)
    const draftApiKey = editApiKey.value.trim()
    const draftBaseUrl = editBaseUrl.value.trim() || defaultUrl
    const savedCreds = account.value.credentials as Record<string, unknown> | undefined
    const savedBaseUrl = typeof savedCreds?.base_url === 'string' && savedCreds.base_url.trim()
      ? savedCreds.base_url.trim()
      : defaultUrl
    const savedApiKey = typeof savedCreds?.api_key === 'string' ? savedCreds.api_key.trim() : ''
    const connectionEdited = draftBaseUrl !== savedBaseUrl || form.proxy_id !== (account.value.proxy_id ?? null)
    const effectiveDraftApiKey = draftApiKey || (connectionEdited ? savedApiKey : '')
    const group = effectiveDraftApiKey
      ? await previewUpstreamGroup({
          platform: account.value.platform,
          base_url: draftBaseUrl,
          api_key: effectiveDraftApiKey,
          proxy_id: form.proxy_id,
        })
      : await previewUpstreamGroup(account.value.id)
    if (!group.group_name && !group.group_description) {
      appStore.showInfo(t('admin.accounts.upstreamBilling.previewGroupEmpty'))
      return
    }
    if (group.group_name) form.name = group.group_name
    if (group.group_description) form.notes = group.group_description
    appStore.showSuccess(t('admin.accounts.upstreamBilling.previewGroupApplied'))
  } catch (error) {
    appStore.showError(
      extractApiErrorMessage(error, t('admin.accounts.upstreamBilling.previewGroupFailed'))
    )
  } finally {
    groupPreviewLoading.value = false
  }
}
</script>
