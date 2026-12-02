<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/core/stores/appStore'
import BaseDialog from '@/common/widgets/feedback/BaseDialog.vue'
import Select from '@/common/widgets/forms/Select.vue'
import { keysAPI } from '@/features/keys/data/datasources/keysDatasource'
import type { ApiKey, ApiKeyGroupBinding, UpdateApiKeyRequest } from '@/types'
import type { GroupOption } from '../keysPageContext'
import KeyGroupBindingsEditor from './KeyGroupBindingsEditor.vue'

type SelectedKey = Pick<ApiKey, 'id' | 'name'>
type LimitField = 'quota' | 'rate_limit_5h' | 'rate_limit_1d' | 'rate_limit_7d'
type IPField = 'ip_whitelist' | 'ip_blacklist'
type EditableField = LimitField | IPField | 'group_bindings' | 'status' | 'concurrency_limit' | 'expires_at'

const checkboxClass = 'h-4 w-4 cursor-pointer rounded border-gray-300 text-primary-600 focus:ring-primary-500 dark:border-dark-600 dark:bg-dark-800'

const props = defineProps<{
  show: boolean
  selectedKeys: SelectedKey[]
  groupOptions: GroupOption[]
}>()
const emit = defineEmits<{
  close: []
  updated: [succeededIds: number[]]
}>()

const { t } = useI18n()
const appStore = useAppStore()
const submitting = ref(false)
const pendingKeys = ref<SelectedKey[]>([])
const failures = ref<Array<{ id: number; name: string; message: string }>>([])
const enabled = reactive<Record<EditableField, boolean>>({
  group_bindings: false,
  status: false,
  concurrency_limit: false,
  quota: false,
  rate_limit_5h: false,
  rate_limit_1d: false,
  rate_limit_7d: false,
  expires_at: false,
  ip_whitelist: false,
  ip_blacklist: false
})
const groupBindings = ref<ApiKeyGroupBinding[]>([])
const status = ref<'active' | 'inactive'>('active')
const concurrencyLimit = ref<string | number>('')
const limits = reactive<Record<LimitField, string | number>>({
  quota: '',
  rate_limit_5h: '',
  rate_limit_1d: '',
  rate_limit_7d: ''
})
const ipLists = reactive<Record<IPField, string>>({ ip_whitelist: '', ip_blacklist: '' })
const neverExpires = ref(false)
const expirationDate = ref('')
const limitFields: Array<{ key: LimitField; label: string }> = [
  { key: 'quota', label: 'keys.quotaAmount' },
  { key: 'rate_limit_5h', label: 'keys.rateLimit5h' },
  { key: 'rate_limit_1d', label: 'keys.rateLimit1d' },
  { key: 'rate_limit_7d', label: 'keys.rateLimit7d' }
]
const ipFields: Array<{ key: IPField; label: string }> = [
  { key: 'ip_whitelist', label: 'keys.ipWhitelist' },
  { key: 'ip_blacklist', label: 'keys.ipBlacklist' }
]
const statusOptions = computed(() => [
  { value: 'active', label: t('keys.enable') },
  { value: 'inactive', label: t('keys.disable') }
])

const validationError = computed(() => {
  if (enabled.group_bindings) {
    if (groupBindings.value.length === 0) return t('keys.groupRequired')
    if (groupBindings.value.some(binding => binding.max_rate_multiplier !== null && (
      !Number.isFinite(binding.max_rate_multiplier) || binding.max_rate_multiplier <= 0
    ))) {
      return t('keys.groupBindings.invalidRateProtection')
    }
  }
  if (enabled.concurrency_limit) {
    const value = String(concurrencyLimit.value).trim()
    const parsed = Number(value)
    if (!value || !Number.isInteger(parsed) || parsed < 0) {
      return t('keys.bulkEdit.invalidConcurrencyLimit')
    }
  }
  for (const { key } of limitFields) {
    if (!enabled[key]) continue
    const value = String(limits[key]).trim()
    if (!value || !Number.isFinite(Number(value)) || Number(value) < 0) {
      return t('keys.bulkEdit.invalidLimit')
    }
  }
  if (enabled.expires_at && !neverExpires.value && !Number.isFinite(Date.parse(expirationDate.value))) {
    return t('keys.bulkEdit.invalidExpiration')
  }
  return ''
})
const canSubmit = computed(() =>
  pendingKeys.value.length > 0 && Object.values(enabled).some(Boolean)
  && !validationError.value && !submitting.value
)

watch(() => props.show, (show) => {
  if (!show) return
  pendingKeys.value = props.selectedKeys.map(({ id, name }) => ({ id, name }))
  failures.value = []
  for (const field of Object.keys(enabled) as EditableField[]) enabled[field] = false
  for (const { key } of limitFields) limits[key] = ''
  for (const { key } of ipFields) ipLists[key] = ''
  groupBindings.value = []
  status.value = 'active'
  concurrencyLimit.value = ''
  neverExpires.value = false
  expirationDate.value = ''
}, { immediate: true })

const close = () => {
  if (!submitting.value) emit('close')
}

const errorMessage = (error: unknown): string => {
  const message = (error as { message?: unknown } | null)?.message
  return typeof message === 'string' && message ? message : t('keys.failedToSave')
}

const buildUpdates = (): UpdateApiKeyRequest => {
  const updates: UpdateApiKeyRequest = {}
  if (enabled.group_bindings) {
    const bindings = groupBindings.value.map(binding => ({ ...binding }))
    updates.group_id = bindings[0]?.group_id ?? null
    updates.group_bindings = bindings
  }
  if (enabled.status) updates.status = status.value
  if (enabled.concurrency_limit) updates.concurrency_limit = Number(concurrencyLimit.value)
  for (const { key } of limitFields) {
    if (enabled[key]) updates[key] = Number(limits[key])
  }
  for (const { key } of ipFields) {
    if (enabled[key]) updates[key] = ipLists[key].split('\n').map(ip => ip.trim()).filter(Boolean)
  }
  if (enabled.expires_at) {
    updates.expires_at = neverExpires.value ? '' : new Date(expirationDate.value).toISOString()
  }
  return updates
}

const submit = async () => {
  if (!canSubmit.value) return
  const updates = buildUpdates()
  submitting.value = true
  try {
    const result = await keysAPI.bulkUpdate(pendingKeys.value.map(key => key.id), () => ({
      ...updates,
      ...(updates.group_bindings ? { group_bindings: updates.group_bindings.map(binding => ({ ...binding })) } : {})
    }))
    failures.value = result.failures.map(({ id, error }) => ({
      id,
      name: pendingKeys.value.find(key => key.id === id)?.name ?? '',
      message: errorMessage(error)
    }))
    const failedIds = new Set(result.failures.map(({ id }) => id))
    pendingKeys.value = pendingKeys.value.filter(key => failedIds.has(key.id))
    if (result.succeededIds.length) emit('updated', result.succeededIds)
    if (result.failures.length) {
      appStore.showError(t('keys.bulkEdit.partialFailure', {
        success: result.succeededIds.length,
        failed: result.failures.length
      }))
    } else {
      appStore.showSuccess(t('keys.bulkEdit.success', { count: result.succeededIds.length }))
      emit('close')
    }
  } catch (error) {
    appStore.showError(errorMessage(error))
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <BaseDialog
    :show="show"
    :title="t('keys.bulkEdit.title')"
    width="wide"
    :close-on-escape="!submitting"
    :show-close-button="!submitting"
    @close="close"
  >
    <form id="bulk-edit-keys-form" class="space-y-5" data-test="bulk-edit-keys-dialog" @submit.prevent="submit">
      <div class="space-y-1 text-sm">
        <p class="font-medium text-gray-900 dark:text-white">
          {{ t('keys.bulkEdit.selectedCount', { count: pendingKeys.length }) }}
        </p>
        <p class="text-gray-500 dark:text-gray-400">{{ t('keys.bulkEdit.hint') }}</p>
      </div>

      <fieldset :disabled="submitting" class="space-y-3">
        <div class="space-y-2 rounded-lg border border-gray-200 p-3.5 dark:border-dark-700">
          <label class="flex cursor-pointer items-center gap-2 text-sm font-medium text-gray-900 dark:text-white">
            <input v-model="enabled.group_bindings" type="checkbox" :class="checkboxClass" data-test="enable-group-bindings" />
            {{ t('keys.groupBindings.label') }}
          </label>
          <div v-if="enabled.group_bindings" class="space-y-2 pt-1">
            <p class="input-hint">{{ t('keys.bulkEdit.groupBindingsHint') }}</p>
            <KeyGroupBindingsEditor v-model="groupBindings" :group-options="groupOptions" />
          </div>
        </div>

        <div class="space-y-2 rounded-lg border border-gray-200 p-3.5 dark:border-dark-700">
          <label class="flex cursor-pointer items-center gap-2 text-sm font-medium text-gray-900 dark:text-white">
            <input v-model="enabled.status" type="checkbox" :class="checkboxClass" data-test="enable-status" />
            {{ t('keys.statusLabel') }}
          </label>
          <Select
            v-if="enabled.status"
            v-model="status"
            :options="statusOptions"
            :disabled="submitting"
            :aria-label="t('keys.statusLabel')"
            data-test="status-input"
          />
        </div>

        <div class="space-y-2 rounded-lg border border-gray-200 p-3.5 dark:border-dark-700">
          <label class="flex cursor-pointer items-center gap-2 text-sm font-medium text-gray-900 dark:text-white">
            <input v-model="enabled.concurrency_limit" type="checkbox" :class="checkboxClass" data-test="enable-concurrency_limit" />
            {{ t('keys.concurrencyLimit') }}
          </label>
          <div v-if="enabled.concurrency_limit" class="pt-1">
            <input
              v-model="concurrencyLimit"
              type="number"
              min="0"
              step="1"
              required
              class="input"
              :aria-label="t('keys.concurrencyLimit')"
              data-test="concurrency_limit-input"
            />
            <p class="input-hint">{{ t('keys.concurrencyLimitHint') }}</p>
          </div>
        </div>

        <div v-for="field in limitFields" :key="field.key" class="space-y-2 rounded-lg border border-gray-200 p-3.5 dark:border-dark-700">
          <label class="flex cursor-pointer items-center gap-2 text-sm font-medium text-gray-900 dark:text-white">
            <input v-model="enabled[field.key]" type="checkbox" :class="checkboxClass" :data-test="`enable-${field.key}`" />
            {{ t(field.label) }}
          </label>
          <div v-if="enabled[field.key]" class="pt-1">
            <div class="relative">
              <span class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-gray-500 dark:text-gray-400">$</span>
              <input
                v-model="limits[field.key]"
                type="number"
                min="0"
                step="any"
                required
                class="input pl-7"
                :aria-label="t(field.label)"
                :data-test="`${field.key}-input`"
              />
            </div>
            <p class="input-hint">{{ t('keys.bulkEdit.limitHint') }}</p>
          </div>
        </div>

        <div class="space-y-2 rounded-lg border border-gray-200 p-3.5 dark:border-dark-700">
          <label class="flex cursor-pointer items-center gap-2 text-sm font-medium text-gray-900 dark:text-white">
            <input v-model="enabled.expires_at" type="checkbox" :class="checkboxClass" data-test="enable-expiration" />
            {{ t('keys.expiration') }}
          </label>
          <div v-if="enabled.expires_at" class="space-y-2 pt-1">
            <label class="flex cursor-pointer items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
              <input v-model="neverExpires" type="checkbox" :class="checkboxClass" data-test="never-expires" />
              {{ t('keys.noExpiration') }}
            </label>
            <input
              v-if="!neverExpires"
              v-model="expirationDate"
              type="datetime-local"
              required
              class="input"
              :aria-label="t('keys.expirationDate')"
              data-test="expiration-input"
            />
          </div>
        </div>

        <div v-for="field in ipFields" :key="field.key" class="space-y-2 rounded-lg border border-gray-200 p-3.5 dark:border-dark-700">
          <label class="flex cursor-pointer items-center gap-2 text-sm font-medium text-gray-900 dark:text-white">
            <input v-model="enabled[field.key]" type="checkbox" :class="checkboxClass" :data-test="`enable-${field.key}`" />
            {{ t(field.label) }}
          </label>
          <div v-if="enabled[field.key]" class="pt-1">
            <textarea
              v-model="ipLists[field.key]"
              rows="3"
              class="input font-mono text-sm"
              :aria-label="t(field.label)"
              :data-test="`${field.key}-input`"
            />
            <p class="input-hint">{{ t('keys.bulkEdit.ipHint') }}</p>
          </div>
        </div>
      </fieldset>

      <p v-if="validationError" role="alert" class="text-sm text-red-600 dark:text-red-400">
        {{ validationError }}
      </p>
      <div
        v-if="failures.length"
        role="alert"
        class="space-y-2 rounded-lg border border-red-200 bg-red-50 p-3.5 text-sm text-red-700 dark:border-red-800/50 dark:bg-red-900/20 dark:text-red-300"
      >
        <p class="font-medium">{{ t('keys.bulkEdit.failureHint') }}</p>
        <ul class="max-h-40 space-y-1 overflow-y-auto">
          <li v-for="failure in failures" :key="failure.id" class="break-words">
            #{{ failure.id }} {{ failure.name }}: {{ failure.message }}
          </li>
        </ul>
      </div>
    </form>

    <template #footer>
      <button type="button" class="btn btn-secondary" :disabled="submitting" @click="close">
        {{ t('common.cancel') }}
      </button>
      <button
        type="submit"
        form="bulk-edit-keys-form"
        class="btn btn-primary"
        :disabled="!canSubmit"
        data-test="bulk-edit-submit"
      >
        {{ submitting ? t('keys.saving') : t('keys.bulkEdit.apply', { count: pendingKeys.length }) }}
      </button>
    </template>
  </BaseDialog>
</template>
