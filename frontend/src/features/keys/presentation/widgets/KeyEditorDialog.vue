<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/common/widgets/feedback/BaseDialog.vue'
import Select from '@/common/widgets/forms/Select.vue'
import ToggleSwitch from '@/common/widgets/forms/ToggleSwitch.vue'
import { formatDateTime } from '@/core/utils/format'
import KeyGroupBindingsEditor from './KeyGroupBindingsEditor.vue'
import KeyRateLimitFields from './KeyRateLimitFields.vue'
import {
  findInvalidIPLines,
  formatDateTimeLocal,
  formatReadableDateTime
} from '../keyEditorUtils'
import type { KeyEditorDialogContext } from '../keysPageContext'

const props = defineProps<{
  context: KeyEditorDialogContext
}>()

const { t } = useI18n()
const {
  closeModals,
  confirmResetQuota,
  confirmResetRateLimit,
  customKeyError,
  fetchCurrentIp,
  formData,
  groupOptions,
  handleSubmit,
  isFormDirty,
  openUseKeyAfterCreate,
  selectedKey,
  setExpirationDays,
  showCreateModal,
  showEditModal,
  statusOptions,
  submitting
} = props.context

const advancedOpen = ref(false)
const currentIpRequest = shallowRef<AbortController | null>(null)
const fetchingCurrentIp = computed(() => currentIpRequest.value !== null)
const fetchIpError = ref('')

const QUOTA_PRESETS: Array<{ labelKey?: string; label?: string; value: number | null }> = [
  { labelKey: 'keys.quotaUnlimitedChip', value: null },
  { label: '$5', value: 5 },
  { label: '$20', value: 20 },
  { label: '$50', value: 50 },
  { label: '$100', value: 100 }
]

const isDialogOpen = computed(() => showCreateModal.value || showEditModal.value)
const dirtyState = computed(() => Boolean(isFormDirty?.value))
const hasOpenUseKeyAfterCreate = computed(() => Boolean(props.context.openUseKeyAfterCreate))
const openUseKeyAfterCreateModel = computed<boolean>({
  get: () => Boolean(openUseKeyAfterCreate?.value),
  set: (value) => {
    if (openUseKeyAfterCreate) {
      openUseKeyAfterCreate.value = value
    }
  }
})

const hasAdvancedConfig = computed(() => {
  const f = formData.value
  return Boolean(
    (f.quota != null && f.quota > 0) ||
    f.concurrency_limit > 0 ||
    f.enable_rate_limit ||
    f.enable_expiration ||
    f.enable_ip_restriction ||
    (!showEditModal.value && f.use_custom_key)
  )
})

watch([showCreateModal, showEditModal, formData], ([creating, editing]) => {
  currentIpRequest.value?.abort()
  currentIpRequest.value = null
  fetchIpError.value = ''
  if (creating) {
    advancedOpen.value = false
  } else if (editing) {
    advancedOpen.value = hasAdvancedConfig.value
  }
})

onBeforeUnmount(() => currentIpRequest.value?.abort())

watch(
  () => formData.value.enable_expiration,
  (enabled) => {
    if (enabled && !formData.value.expiration_date) {
      setExpirationDays(30)
    }
  }
)

const dialogSubtitle = computed(() => {
  if (showEditModal.value && advancedOpen.value && hasAdvancedConfig.value) {
    return t('keys.editorSubtitleEditExpanded')
  }
  return t('keys.editorSubtitleCreate')
})

const summaryBadges = computed<string[]>(() => {
  const f = formData.value
  const badges: string[] = []
  if (f.quota != null && f.quota > 0) {
    badges.push(t('keys.summaryBadgeQuota', { amount: f.quota }))
  }
  if (f.concurrency_limit > 0) {
    badges.push(t('keys.summaryBadgeConcurrency', { count: f.concurrency_limit }))
  }
  if (
    f.enable_rate_limit &&
    ((f.rate_limit_5h ?? 0) > 0 || (f.rate_limit_1d ?? 0) > 0 || (f.rate_limit_7d ?? 0) > 0)
  ) {
    badges.push(t('keys.summaryBadgeRateLimit'))
  }
  if (f.enable_expiration) {
    badges.push(
      f.expiration_preset === 'custom'
        ? t('keys.summaryBadgeExpirationCustom')
        : t('keys.summaryBadgeExpirationDays', { days: f.expiration_preset })
    )
  }
  if (f.enable_ip_restriction) {
    badges.push(t('keys.summaryBadgeIpRestriction'))
  }
  if (!showEditModal.value && f.use_custom_key) {
    badges.push(t('keys.summaryBadgeCustomKey'))
  }
  return badges
})

const quotaUsedPercent = computed(() => {
  const key = selectedKey.value
  if (!key || !key.quota || key.quota <= 0) return 0
  return Math.min(((key.quota_used || 0) / key.quota) * 100, 100)
})

const minExpirationDateTime = computed(() => {
  void isDialogOpen.value
  void formData.value.enable_expiration
  const expiresAt = selectedKey.value?.expires_at
  if (showEditModal.value && expiresAt && formData.value.expiration_date === formatDateTimeLocal(expiresAt)) {
    return undefined
  }
  return formatDateTimeLocal(new Date())
})

const readableExpirationDate = computed(() => {
  if (!formData.value.expiration_date) return ''
  return formatReadableDateTime(formData.value.expiration_date)
})

const ipWhitelistInvalidLines = computed(() =>
  formData.value.enable_ip_restriction ? findInvalidIPLines(formData.value.ip_whitelist) : []
)

const ipBlacklistInvalidLines = computed(() =>
  formData.value.enable_ip_restriction ? findInvalidIPLines(formData.value.ip_blacklist) : []
)

function formatIpError(invalidLines: string[]): string {
  if (invalidLines.length === 0) return ''
  if (invalidLines.length === 1) {
    return t('keys.ipFormatInvalid', { line: invalidLines[0] })
  }
  return t('keys.ipFormatInvalidMore', { line: invalidLines[0], count: invalidLines.length })
}

const ipWhitelistError = computed(() => formatIpError(ipWhitelistInvalidLines.value))
const ipBlacklistError = computed(() => formatIpError(ipBlacklistInvalidLines.value))

function isQuotaPresetActive(val: number | null): boolean {
  const current = formData.value.quota
  if (val === null) return current == null || current === 0
  return current === val
}

function selectQuotaPreset(val: number | null) {
  formData.value.quota = val
}

function handleQuotaInput(event: Event) {
  const raw = (event.target as HTMLInputElement).value.trim()
  if (raw === '') {
    formData.value.quota = null
    return
  }
  const num = Number(raw)
  formData.value.quota = Number.isFinite(num) ? num : null
}

async function handleFillCurrentIp() {
  if (!fetchCurrentIp || fetchingCurrentIp.value) return
  const form = formData.value
  const request = new AbortController()
  currentIpRequest.value = request
  fetchIpError.value = ''
  try {
    const currentIp = (await fetchCurrentIp(request.signal)).trim()
    if (request.signal.aborted || formData.value !== form || !form.enable_ip_restriction) return
    if (!currentIp) {
      fetchIpError.value = t('keys.fillCurrentIpFailed')
      return
    }
    const existingLines = form.ip_whitelist
      .split(/\r?\n/)
      .map((line) => line.trim())
      .filter(Boolean)
    if (!existingLines.includes(currentIp)) {
      form.ip_whitelist = existingLines.length > 0
        ? `${existingLines.join('\n')}\n${currentIp}`
        : currentIp
    }
  } catch {
    if (!request.signal.aborted && formData.value === form && form.enable_ip_restriction) {
      fetchIpError.value = t('keys.fillCurrentIpFailed')
    }
  } finally {
    if (currentIpRequest.value === request) currentIpRequest.value = null
  }
}
</script>

<template>
  <BaseDialog
    :show="isDialogOpen"
    :title="showEditModal ? t('keys.editKey') : t('keys.createKey')"
    :width="showEditModal || advancedOpen ? 'medium' : 'normal'"
    :close-on-click-outside="!dirtyState"
    @close="closeModals"
  >
    <template #after-title>
      <div
        v-if="dirtyState"
        data-test="key-editor-dirty-badge"
        class="ml-auto mr-2 inline-flex items-center gap-1 rounded-full bg-amber-50 px-2.5 py-0.5 text-[11px] font-medium text-amber-700 dark:bg-amber-950/50 dark:text-amber-300"
      >
        <span class="h-1.5 w-1.5 rounded-full bg-amber-500" />
        <span>{{ t('keys.unsavedChangesBadge') }}</span>
      </div>
    </template>

    <form id="key-form" class="space-y-5" @submit.prevent="handleSubmit">
      <p class="-mt-1 text-xs text-gray-500 dark:text-dark-400">
        {{ dialogSubtitle }}
      </p>

      <!-- Section 1: Basic Configuration (Always Expanded) -->
      <div class="space-y-4">
        <div :class="showEditModal ? 'grid grid-cols-1 gap-4 sm:grid-cols-3' : 'grid grid-cols-1 gap-4'">
          <div :class="showEditModal ? 'sm:col-span-2' : ''">
            <label for="key-name-input" class="input-label">
              {{ t('keys.nameLabel') }} <span class="text-red-500">*</span>
            </label>
            <input
              id="key-name-input"
              v-model="formData.name"
              type="text"
              required
              class="input"
              :placeholder="t('keys.namePlaceholder')"
              data-tour="key-form-name"
            />
          </div>

          <div v-if="showEditModal">
            <label class="input-label">{{ t('keys.statusLabel') }}</label>
            <Select
              v-model="formData.status"
              :options="statusOptions"
              :placeholder="t('keys.selectStatus')"
            />
          </div>
        </div>

        <div>
          <label class="input-label">
            {{ t('keys.groupBindings.label') }} <span class="text-red-500">*</span>
          </label>
          <KeyGroupBindingsEditor
            v-model="formData.group_bindings"
            :group-options="groupOptions"
            :filter-by-provider="!showEditModal"
            data-tour="key-form-group"
          />
        </div>
      </div>

      <!-- Section 2: Progressive Disclosure Advanced Limits & Security Panel -->
      <div class="overflow-hidden rounded-2xl border border-gray-200/80 bg-gray-50/40 dark:border-dark-700/80 dark:bg-dark-800/30">
        <button
          type="button"
          data-test="key-advanced-toggle"
          :aria-expanded="advancedOpen"
          class="flex w-full items-center justify-between gap-3 px-4 py-3 text-left transition hover:bg-gray-100/70 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-primary-500 dark:hover:bg-dark-800/70"
          @click="advancedOpen = !advancedOpen"
        >
          <div class="min-w-0">
            <div class="flex flex-wrap items-center gap-2">
              <span class="text-xs font-semibold text-gray-800 dark:text-gray-100">
                {{ t('keys.advancedSettingsTitle') }}
              </span>
              <div class="flex flex-wrap items-center gap-1.5" data-test="key-advanced-summary">
                <span
                  v-if="summaryBadges.length === 0"
                  class="rounded-md bg-gray-100 px-1.5 py-0.5 text-[10px] font-medium text-gray-500 dark:bg-dark-700 dark:text-dark-400"
                >
                  {{ t('keys.advancedSummaryNone') }}
                </span>
                <span
                  v-for="badge in summaryBadges"
                  :key="badge"
                  class="rounded-md bg-primary-50 px-1.5 py-0.5 text-[10px] font-semibold text-primary-700 dark:bg-primary-900/40 dark:text-primary-300"
                >
                  {{ badge }}
                </span>
              </div>
            </div>
            <p class="mt-0.5 text-[11px] text-gray-400 dark:text-dark-400">
              {{ t('keys.advancedSettingsSubtitle') }}
            </p>
          </div>
          <svg
            class="h-4 w-4 shrink-0 text-gray-400 transition-transform duration-200"
            :class="{ 'rotate-180': advancedOpen }"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
            viewBox="0 0 24 24"
          >
            <path stroke-linecap="round" stroke-linejoin="round" d="M19 9l-7 7-7-7" />
          </svg>
        </button>

        <div
          v-show="advancedOpen"
          data-test="key-advanced-body"
          class="space-y-5 border-t border-gray-200/70 bg-white px-4 py-4 dark:border-dark-700/70 dark:bg-dark-900/60"
        >
          <!-- Sub-block A: Quota + Concurrency -->
          <div class="space-y-3">
            <div class="grid grid-cols-1 gap-4 sm:grid-cols-12">
              <div class="sm:col-span-7">
                <label for="key-quota-input" class="mb-1.5 block text-xs font-semibold text-gray-700 dark:text-dark-200">
                  {{ t('keys.quotaAmount') }}
                </label>
                <div class="relative">
                  <span class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-xs text-gray-400">
                    $
                  </span>
                  <input
                    id="key-quota-input"
                    :value="formData.quota ?? ''"
                    type="number"
                    step="0.01"
                    min="0"
                    data-test="key-quota-input"
                    class="h-9 w-full rounded-xl border border-gray-200 bg-white pl-7 pr-3 font-mono text-xs text-gray-900 focus:border-primary-500 focus:outline-none focus:ring-2 focus:ring-primary-500/20 dark:border-dark-700 dark:bg-dark-800 dark:text-white"
                    :placeholder="t('keys.quotaAmountPlaceholder')"
                    @input="handleQuotaInput"
                  />
                </div>
                <div class="mt-2 flex flex-wrap gap-1.5" data-test="key-quota-chips">
                  <button
                    v-for="preset in QUOTA_PRESETS"
                    :key="preset.value ?? 'unlimited'"
                    type="button"
                    :data-test="`key-quota-chip-${preset.value ?? 'unlimited'}`"
                    :class="[
                      'rounded-lg px-2 py-0.5 text-[11px] font-medium transition',
                      isQuotaPresetActive(preset.value)
                        ? 'bg-primary-100 text-primary-700 dark:bg-primary-900/40 dark:text-primary-300'
                        : 'bg-gray-100 text-gray-600 hover:bg-gray-200 dark:bg-dark-800 dark:text-dark-300 dark:hover:bg-dark-700'
                    ]"
                    @click="selectQuotaPreset(preset.value)"
                  >
                    {{ preset.labelKey ? t(preset.labelKey) : preset.label }}
                  </button>
                </div>
              </div>

              <div class="sm:col-span-5">
                <label for="key-concurrency-limit" class="mb-1.5 block text-xs font-semibold text-gray-700 dark:text-dark-200">
                  {{ t('keys.concurrencyLimit') }}
                </label>
                <input
                  id="key-concurrency-limit"
                  v-model.number="formData.concurrency_limit"
                  type="number"
                  min="0"
                  step="1"
                  class="h-9 w-full rounded-xl border border-gray-200 bg-white px-3 font-mono text-xs text-gray-900 focus:border-primary-500 focus:outline-none focus:ring-2 focus:ring-primary-500/20 dark:border-dark-700 dark:bg-dark-800 dark:text-white"
                  data-test="key-concurrency-limit"
                />
                <p class="mt-1.5 text-[11px] text-gray-400 dark:text-dark-400">
                  {{ t('keys.concurrencyLimitHint') }}
                </p>
              </div>
            </div>

            <!-- Edit Mode Quota Used Progress Bar -->
            <div
              v-if="showEditModal && selectedKey && selectedKey.quota > 0"
              class="flex items-center justify-between gap-3 rounded-xl border border-gray-200/80 bg-gray-50 px-3 py-2 text-xs dark:border-dark-700 dark:bg-dark-800/70"
            >
              <div class="flex-1">
                <div class="flex items-center justify-between">
                  <span class="text-gray-500 dark:text-dark-400">{{ t('keys.quotaUsed') }}</span>
                  <span class="font-mono font-semibold text-gray-900 dark:text-white">
                    ${{ selectedKey.quota_used?.toFixed(4) || '0.0000' }}
                    <span class="font-normal text-gray-400">
                      / ${{ selectedKey.quota?.toFixed(2) || '0.00' }}
                    </span>
                  </span>
                </div>
                <div class="mt-1.5 h-1.5 w-full overflow-hidden rounded-full bg-gray-200 dark:bg-dark-700">
                  <div
                    class="h-full rounded-full transition-all"
                    :class="quotaUsedPercent >= 100 ? 'bg-red-500' : quotaUsedPercent >= 80 ? 'bg-amber-500' : 'bg-primary-500'"
                    :style="{ width: `${quotaUsedPercent}%` }"
                  />
                </div>
              </div>
              <button
                type="button"
                class="shrink-0 rounded-lg border border-gray-200 bg-white px-2.5 py-1 text-[11px] font-medium text-gray-700 transition hover:bg-gray-100 dark:border-dark-600 dark:bg-dark-700 dark:text-dark-200 dark:hover:bg-dark-600"
                :title="t('keys.resetQuotaUsed')"
                @click="confirmResetQuota"
              >
                {{ t('keys.reset') }}
              </button>
            </div>
          </div>

          <!-- Sub-block B: 5h / 1d / 7d Rate Limits -->
          <KeyRateLimitFields
            v-model:enable-rate-limit="formData.enable_rate_limit"
            v-model:rate-limit-5h="formData.rate_limit_5h"
            v-model:rate-limit-1d="formData.rate_limit_1d"
            v-model:rate-limit-7d="formData.rate_limit_7d"
            :quota="formData.quota"
            :is-edit-mode="showEditModal"
            :selected-key="selectedKey"
            @reset-rate-limit="confirmResetRateLimit"
          />

          <!-- Sub-block C: Expiration -->
          <div class="space-y-3 border-t border-gray-100 pt-4 dark:border-dark-800">
            <div class="flex items-center justify-between gap-3">
              <div>
                <span class="text-xs font-semibold text-gray-700 dark:text-dark-200">
                  {{ t('keys.expiration') }}
                </span>
                <p class="text-[11px] text-gray-400 dark:text-dark-400">
                  {{ t('keys.expirationHintShort') }}
                </p>
              </div>
              <ToggleSwitch
                v-model="formData.enable_expiration"
                :aria-label="t('keys.expiration')"
                data-test="key-expiration-switch"
              />
            </div>

            <div v-if="formData.enable_expiration" class="space-y-2.5">
              <div class="flex flex-wrap gap-1.5">
                <button
                  v-for="days in ['7', '30', '90']"
                  :key="days"
                  type="button"
                  :data-test="`key-expiration-preset-${days}`"
                  :class="[
                    'rounded-lg px-2.5 py-1 text-xs font-medium transition-colors',
                    formData.expiration_preset === days
                      ? 'bg-primary-100 text-primary-700 dark:bg-primary-900/40 dark:text-primary-300'
                      : 'bg-gray-100 text-gray-600 hover:bg-gray-200 dark:bg-dark-800 dark:text-dark-300 dark:hover:bg-dark-700'
                  ]"
                  @click="setExpirationDays(parseInt(days, 10))"
                >
                  {{ showEditModal ? t('keys.extendDays', { days }) : t('keys.expiresInDays', { days }) }}
                </button>
                <button
                  type="button"
                  data-test="key-expiration-preset-custom"
                  :class="[
                    'rounded-lg px-2.5 py-1 text-xs font-medium transition-colors',
                    formData.expiration_preset === 'custom'
                      ? 'bg-primary-100 text-primary-700 dark:bg-primary-900/40 dark:text-primary-300'
                      : 'bg-gray-100 text-gray-600 hover:bg-gray-200 dark:bg-dark-800 dark:text-dark-300 dark:hover:bg-dark-700'
                  ]"
                  @click="formData.expiration_preset = 'custom'"
                >
                  {{ t('keys.customDate') }}
                </button>
              </div>

              <p
                v-if="formData.expiration_preset !== 'custom' && readableExpirationDate"
                data-test="key-expiration-readable"
                class="rounded-lg bg-primary-50/70 px-3 py-2 text-xs text-primary-800 dark:bg-primary-950/40 dark:text-primary-300"
              >
                {{ t('keys.expirationReadableText', { date: readableExpirationDate }) }}
              </p>

              <div v-if="formData.expiration_preset === 'custom'">
                <label for="key-expiration-custom-input" class="mb-1 block text-[11px] font-medium text-gray-600 dark:text-dark-300">
                  {{ t('keys.expirationDate') }}
                </label>
                <input
                  id="key-expiration-custom-input"
                  v-model="formData.expiration_date"
                  type="datetime-local"
                  :min="minExpirationDateTime"
                  data-test="key-expiration-custom-input"
                  class="h-9 w-full rounded-xl border border-gray-200 bg-white px-3 text-xs text-gray-900 focus:border-primary-500 focus:outline-none focus:ring-2 focus:ring-primary-500/20 dark:border-dark-700 dark:bg-dark-800 dark:text-white"
                />
                <p class="mt-1 text-[11px] text-gray-400 dark:text-dark-400">
                  {{ t('keys.expirationDateHint') }}
                </p>
              </div>

              <div v-if="showEditModal && selectedKey?.expires_at" class="text-xs">
                <span class="text-gray-500 dark:text-dark-400">{{ t('keys.currentExpiration') }}: </span>
                <span class="font-medium text-gray-900 dark:text-white">
                  {{ formatDateTime(selectedKey.expires_at) }}
                </span>
              </div>
            </div>
          </div>

          <!-- Sub-block D: IP Access Restriction -->
          <div class="space-y-3 border-t border-gray-100 pt-4 dark:border-dark-800">
            <div class="flex items-center justify-between gap-3">
              <div>
                <span class="text-xs font-semibold text-gray-700 dark:text-dark-200">
                  {{ t('keys.ipRestriction') }}
                </span>
                <p class="text-[11px] text-gray-400 dark:text-dark-400">
                  {{ t('keys.ipRestrictionHintShort') }}
                </p>
              </div>
              <ToggleSwitch
                v-model="formData.enable_ip_restriction"
                :aria-label="t('keys.ipRestriction')"
                data-test="key-ip-switch"
              />
            </div>

            <div v-if="formData.enable_ip_restriction" class="space-y-3">
              <div>
                <div class="mb-1 flex items-center justify-between gap-2">
                  <label for="key-ip-whitelist" class="text-[11px] font-medium text-gray-600 dark:text-dark-300">
                    {{ t('keys.ipWhitelist') }}
                  </label>
                  <button
                    v-if="fetchCurrentIp"
                    type="button"
                    data-test="key-fill-current-ip"
                    :disabled="fetchingCurrentIp"
                    class="text-[11px] font-medium text-primary-600 hover:underline disabled:opacity-50 dark:text-primary-400"
                    @click="handleFillCurrentIp"
                  >
                    {{ fetchingCurrentIp ? t('keys.fillingCurrentIp') : t('keys.fillCurrentIp') }}
                  </button>
                </div>
                <textarea
                  id="key-ip-whitelist"
                  v-model="formData.ip_whitelist"
                  rows="2"
                  data-test="key-ip-whitelist"
                  :placeholder="t('keys.ipWhitelistPlaceholder')"
                  :class="[
                    'w-full rounded-xl border bg-white p-2.5 font-mono text-xs text-gray-900 focus:outline-none focus:ring-2 dark:bg-dark-800 dark:text-white',
                    ipWhitelistError
                      ? 'border-red-400 focus:border-red-500 focus:ring-red-500/20 dark:border-red-500'
                      : 'border-gray-200 focus:border-primary-500 focus:ring-primary-500/20 dark:border-dark-700'
                  ]"
                />
                <p v-if="ipWhitelistError" data-test="key-ip-whitelist-error" class="mt-1 text-[11px] text-red-500">
                  {{ ipWhitelistError }}
                </p>
                <p v-else-if="fetchIpError" class="mt-1 text-[11px] text-amber-600 dark:text-amber-400">
                  {{ fetchIpError }}
                </p>
                <p v-else class="mt-1 text-[11px] text-gray-400 dark:text-dark-400">
                  {{ t('keys.ipWhitelistHint') }}
                </p>
              </div>

              <div>
                <label for="key-ip-blacklist" class="mb-1 block text-[11px] font-medium text-gray-600 dark:text-dark-300">
                  {{ t('keys.ipBlacklist') }}
                </label>
                <textarea
                  id="key-ip-blacklist"
                  v-model="formData.ip_blacklist"
                  rows="2"
                  data-test="key-ip-blacklist"
                  :placeholder="t('keys.ipBlacklistPlaceholder')"
                  :class="[
                    'w-full rounded-xl border bg-white p-2.5 font-mono text-xs text-gray-900 focus:outline-none focus:ring-2 dark:bg-dark-800 dark:text-white',
                    ipBlacklistError
                      ? 'border-red-400 focus:border-red-500 focus:ring-red-500/20 dark:border-red-500'
                      : 'border-gray-200 focus:border-primary-500 focus:ring-primary-500/20 dark:border-dark-700'
                  ]"
                />
                <p v-if="ipBlacklistError" data-test="key-ip-blacklist-error" class="mt-1 text-[11px] text-red-500">
                  {{ ipBlacklistError }}
                </p>
                <p v-else class="mt-1 text-[11px] text-gray-400 dark:text-dark-400">
                  {{ t('keys.ipBlacklistHint') }}
                </p>
              </div>
            </div>
          </div>

          <!-- Sub-block E: Custom Key (Create Mode Only) -->
          <div v-if="!showEditModal" class="space-y-2.5 border-t border-gray-100 pt-4 dark:border-dark-800">
            <div class="flex items-center justify-between gap-3">
              <div>
                <span class="text-xs font-semibold text-gray-700 dark:text-dark-200">
                  {{ t('keys.customKeyLabel') }}
                </span>
                <p class="text-[11px] text-gray-400 dark:text-dark-400">
                  {{ t('keys.customKeyHintShort') }}
                </p>
              </div>
              <ToggleSwitch
                v-model="formData.use_custom_key"
                :aria-label="t('keys.customKeyLabel')"
                data-test="key-custom-key-switch"
              />
            </div>

            <div v-if="formData.use_custom_key">
              <input
                v-model="formData.custom_key"
                type="text"
                data-test="key-custom-key-input"
                class="h-9 w-full rounded-xl border border-gray-200 bg-white px-3 font-mono text-xs text-gray-900 focus:border-primary-500 focus:outline-none focus:ring-2 focus:ring-primary-500/20 dark:border-dark-700 dark:bg-dark-800 dark:text-white"
                :placeholder="t('keys.customKeyPlaceholder')"
                :class="{ 'border-red-500 dark:border-red-500': customKeyError }"
              />
              <p v-if="customKeyError" class="mt-1 text-xs text-red-500">{{ customKeyError }}</p>
              <p v-else class="mt-1 text-[11px] text-gray-400 dark:text-dark-400">{{ t('keys.customKeyHint') }}</p>
            </div>
          </div>
        </div>
      </div>
    </form>

    <template #footer>
      <div class="flex w-full flex-wrap items-center justify-between gap-3">
        <label
          v-if="!showEditModal && hasOpenUseKeyAfterCreate"
          class="flex cursor-pointer items-center gap-2 text-xs text-gray-600 dark:text-dark-300"
        >
          <input
            v-model="openUseKeyAfterCreateModel"
            type="checkbox"
            data-test="key-open-use-after-create"
            class="h-3.5 w-3.5 rounded border-gray-300 text-primary-600 focus:ring-primary-500"
          />
          <span>{{ t('keys.openUseKeyAfterCreate') }}</span>
        </label>

        <div class="ml-auto flex items-center gap-2.5">
          <button
            type="button"
            class="btn btn-secondary"
            data-test="key-editor-cancel"
            @click="closeModals"
          >
            {{ t('common.cancel') }}
          </button>
          <button
            form="key-form"
            type="submit"
            :disabled="submitting"
            class="btn btn-primary"
            data-tour="key-form-submit"
          >
            <svg
              v-if="submitting"
              class="-ml-1 mr-2 h-4 w-4 animate-spin"
              fill="none"
              viewBox="0 0 24 24"
            >
              <circle
                class="opacity-25"
                cx="12"
                cy="12"
                r="10"
                stroke="currentColor"
                stroke-width="4"
              />
              <path
                class="opacity-75"
                fill="currentColor"
                d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"
              />
            </svg>
            {{
              submitting
                ? t('keys.saving')
                : showEditModal
                  ? t('common.update')
                  : t('common.create')
            }}
          </button>
        </div>
      </div>
    </template>
  </BaseDialog>
</template>
