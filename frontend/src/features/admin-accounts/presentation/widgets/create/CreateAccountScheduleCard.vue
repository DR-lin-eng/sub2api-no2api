<template>
  <AccountSectionCard
    icon="sliders"
    :title="t('admin.accounts.providerSetup.ownershipAndScheduling')"
  >
    <!-- Antigravity scheduling options -->
    <div v-if="form.platform === 'antigravity'" class="space-y-2.5 rounded-lg border border-gray-200 bg-gray-50/50 p-3 dark:border-dark-600 dark:bg-dark-900/30">
      <div class="flex items-center gap-2">
        <label class="flex cursor-pointer items-center gap-2">
          <input
            type="checkbox"
            v-model="mixedScheduling"
            class="h-4 w-4 rounded border-gray-300 text-primary-500 focus:ring-primary-500 dark:border-dark-500"
          />
          <span class="text-sm font-medium text-gray-700 dark:text-gray-300">
            {{ t('admin.accounts.mixedScheduling') }}
          </span>
        </label>
        <div class="group relative">
          <span class="inline-flex h-4 w-4 cursor-help items-center justify-center rounded-full bg-gray-200 text-xs text-gray-500 hover:bg-gray-300 dark:bg-dark-600 dark:text-gray-400">?</span>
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
          <span class="inline-flex h-4 w-4 cursor-help items-center justify-center rounded-full bg-gray-200 text-xs text-gray-500 hover:bg-gray-300 dark:bg-dark-600 dark:text-gray-400">?</span>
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
      :platform="form.platform"
      :mixed-scheduling="mixedScheduling"
      data-tour="account-form-groups"
    />

    <!-- Proxy Selection -->
    <div>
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
          class="input"
          @blur="form.rate_multiplier = normalizeNonNegativeNumberOnBlur(form.rate_multiplier)"
        />
        <p class="input-hint">{{ t('admin.accounts.billingRateMultiplierHint') }}</p>
      </div>
    </div>

    <!-- Expiry & Auto-pause -->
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

    <!-- API Key Billing Safeguards -->
    <div
      v-if="form.type === 'apikey' && form.platform !== 'antigravity'"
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
        v-if="isUpstreamBillingProbeEligible(form.platform, form.type)"
        class="space-y-2 border-t border-gray-200 pt-3 dark:border-dark-600"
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
        <button
          v-if="canPreviewUpstreamGroup"
          type="button"
          class="btn btn-secondary inline-flex items-center gap-1.5 px-2.5 py-1 text-xs"
          data-testid="upstream-billing-group-preview"
          :disabled="groupPreviewLoading"
          @click="applyUpstreamGroupPreview"
        >
          <Icon name="refresh" size="xs" :class="groupPreviewLoading && 'animate-spin'" />
          {{ t('admin.accounts.upstreamBilling.previewGroup') }}
        </button>
      </div>
    </div>
  </AccountSectionCard>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import GroupSelector from '@/common/widgets/data/GroupSelector.vue'
import ProxyAdBanner from '@/common/widgets/data/ProxyAdBanner.vue'
import ProxySelector from '@/common/widgets/data/ProxySelector.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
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
import { getBrowserTimeZone } from '@/core/utils/format'
import { previewUpstreamGroup } from '../../../data/datasources/adminAccountActions'
import AccountSectionCard from '../AccountSectionCard.vue'
import { getAccountExpiryTimestamp } from '../../accountExpiry'
import { isUpstreamBillingProbeEligible } from '../../upstreamBillingProbeEligibility'
import type {
  CreateAccountAdvancedContext,
  CreateAccountCredentialContext,
} from '../../accountEditorContext'

const props = defineProps<{
  advanced: CreateAccountAdvancedContext
  credential: CreateAccountCredentialContext
}>()

const browserTimeZone = getBrowserTimeZone()
const appStore = useAppStore()
const groupPreviewLoading = ref(false)
const {
  allowOverages, autoPauseOnExpired, expiresAtInput, form, groups,
  isSimpleMode, mixedScheduling, proxies, t,
} = props.advanced
const {
  apiKeyBaseUrl,
  apiKeyValue,
  autoDisableOnUpstreamInsufficientBalance,
  upstreamBillingAutoProbeEnabled,
} = props.credential

const canPreviewUpstreamGroup = computed(
  () =>
    isUpstreamBillingProbeEligible(form.platform, form.type) &&
    Boolean(apiKeyValue.value.trim())
)

async function applyUpstreamGroupPreview() {
  const apiKey = apiKeyValue.value.trim()
  if (!apiKey) return
  groupPreviewLoading.value = true
  try {
    const baseUrl = apiKeyBaseUrl.value.trim() || defaultAPIKeyBaseURL(form.platform)
    const group = await previewUpstreamGroup({
      platform: form.platform,
      base_url: baseUrl,
      api_key: apiKey,
      proxy_id: form.proxy_id,
    })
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
