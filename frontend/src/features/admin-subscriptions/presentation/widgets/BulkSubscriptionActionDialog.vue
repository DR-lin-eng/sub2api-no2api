<template>
  <BaseDialog :show="show" :title="t('admin.subscriptions.bulkAction.title')" width="normal" @close="emit('close')">
    <form id="bulk-subscription-action-form" class="space-y-4" @submit.prevent="submit">
      <p class="text-sm text-gray-600 dark:text-gray-300">
        {{ t('admin.subscriptions.bulkAction.selectedCount', { count: pendingIds.length }) }}
      </p>
      <p v-if="pendingIds.length > MAX_BULK" class="text-sm text-red-600 dark:text-red-400" data-test="too-many">
        {{ t('admin.subscriptions.bulkAction.tooMany') }}
      </p>
      <fieldset>
        <legend class="input-label">{{ t('admin.subscriptions.bulkAction.action') }}</legend>
        <div class="flex flex-wrap gap-4">
          <label
            v-for="option in actions"
            :key="option"
            class="flex cursor-pointer items-center gap-2 text-sm text-gray-700 dark:text-gray-200"
          >
            <input
              v-model="action"
              type="radio"
              :value="option"
              :data-test="`action-${option}`"
              class="h-4 w-4 border-gray-300 text-primary-600 accent-primary-600 focus:ring-primary-500 dark:border-dark-600 dark:bg-dark-700"
            />
            {{ t(actionLabels[option]) }}
          </label>
        </div>
      </fieldset>
      <div v-if="action === 'extend'">
        <label class="input-label" for="bulk-subscription-days">{{ t('admin.subscriptions.bulkAction.days') }}</label>
        <input id="bulk-subscription-days" v-model.number="days" type="number" step="1" class="input" data-test="days" />
      </div>
      <div v-else-if="action === 'reset_quota'" class="flex flex-wrap gap-4">
        <label
          v-for="window in windows"
          :key="window"
          class="flex cursor-pointer items-center gap-2 text-sm text-gray-700 dark:text-gray-200"
        >
          <input
            v-model="resetWindows[window]"
            type="checkbox"
            :data-test="`window-${window}`"
            class="h-4 w-4 rounded border-gray-300 text-primary-600 accent-primary-600 focus:ring-primary-500 dark:border-dark-600 dark:bg-dark-700"
          />
          {{ t(windowLabels[window]) }}
        </label>
      </div>
      <div
        v-else-if="action === 'revoke'"
        class="rounded-lg border border-amber-200 bg-amber-50 p-3 text-sm text-amber-700 dark:border-amber-900/50 dark:bg-amber-950/30 dark:text-amber-400"
      >
        {{ t('admin.subscriptions.bulkAction.revokeWarning') }}
      </div>
      <p v-if="validationError" class="text-sm text-red-600 dark:text-red-400" data-test="validation-error">{{ validationError }}</p>
      <div
        v-if="failures.length > 0"
        class="rounded-lg border border-red-200 bg-red-50 p-3 text-sm text-red-700 dark:border-red-900/50 dark:bg-red-950/30 dark:text-red-400"
        data-test="failure-hint"
      >
        <p class="font-medium">{{ t('admin.subscriptions.bulkAction.failureHint') }}</p>
        <ul class="mt-2 max-h-32 space-y-1 overflow-y-auto text-xs text-red-600 dark:text-red-300" data-test="failure-list">
          <li v-for="item in failures" :key="item.id" class="font-mono">
            #{{ item.id }}: {{ item.error }}
          </li>
        </ul>
      </div>
    </form>
    <template #footer>
      <div class="flex justify-end gap-3">
        <button type="button" class="btn btn-secondary" :disabled="submitting" @click="emit('close')">{{ t('common.cancel') }}</button>
        <button
          type="submit"
          form="bulk-subscription-action-form"
          :class="['btn', action === 'revoke' ? 'btn-danger' : 'btn-primary']"
          data-test="apply"
          :disabled="submitting || !canSubmit"
        >
          <svg
            v-if="submitting"
            class="mr-2 h-4 w-4 animate-spin"
            fill="none"
            viewBox="0 0 24 24"
          >
            <circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4" />
            <path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z" />
          </svg>
          {{ submitting ? t('common.processing') : t('admin.subscriptions.bulkAction.apply') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/core/stores/appStore'
import { extractApiErrorMessage } from '@/core/utils/apiError'
import BaseDialog from '@/common/widgets/feedback/BaseDialog.vue'
import {
  subscriptionsAPI,
  type BulkSubscriptionAction,
  type BulkSubscriptionActionRequest
} from '@/features/admin-subscriptions/data/datasources/adminSubscriptionsDatasource'

const MAX_BULK = 100
const MAX_DAYS = 36500
type QuotaWindow = 'daily' | 'weekly' | 'monthly'

const props = defineProps<{ show: boolean; selectedIds: number[] }>()
const emit = defineEmits<{ close: []; updated: [succeededIds: number[]] }>()

const { t } = useI18n()
const appStore = useAppStore()

const actions: BulkSubscriptionAction[] = ['extend', 'reset_quota', 'revoke', 'restore']
const actionLabels: Record<BulkSubscriptionAction, string> = {
  extend: 'admin.subscriptions.bulkAction.extend',
  reset_quota: 'admin.subscriptions.bulkAction.resetQuota',
  revoke: 'admin.subscriptions.bulkAction.revoke',
  restore: 'admin.subscriptions.bulkAction.restore'
}
const windows: QuotaWindow[] = ['daily', 'weekly', 'monthly']
const windowLabels: Record<QuotaWindow, string> = {
  daily: 'admin.subscriptions.daily',
  weekly: 'admin.subscriptions.weekly',
  monthly: 'admin.subscriptions.monthly'
}

const action = ref<BulkSubscriptionAction>('extend')
const days = ref<number>(30)
const resetWindows = reactive<Record<QuotaWindow, boolean>>({ daily: true, weekly: false, monthly: false })
const pendingIds = ref<number[]>([])
const failures = ref<Array<{ id: number; error: string }>>([])
const submitting = ref(false)
// Reused only while the exact request is retried after an unanswered call.
let pendingKey: { fingerprint: string; key: string } | null = null

watch(
  () => props.show,
  (show) => {
    if (!show) return
    action.value = 'extend'
    days.value = 30
    resetWindows.daily = true
    resetWindows.weekly = false
    resetWindows.monthly = false
    pendingIds.value = [...new Set(props.selectedIds)]
    failures.value = []
    pendingKey = null
  },
  { immediate: true }
)

const validationError = computed(() => {
  if (action.value === 'extend') {
    const value = days.value
    if (!Number.isInteger(value) || value === 0 || Math.abs(value) > MAX_DAYS) {
      return t('admin.subscriptions.bulkAction.invalidDays')
    }
  }
  if (action.value === 'reset_quota' && !windows.some(window => resetWindows[window])) {
    return t('admin.subscriptions.bulkAction.windowsRequired')
  }
  return ''
})

const canSubmit = computed(
  () => pendingIds.value.length > 0 && pendingIds.value.length <= MAX_BULK && !validationError.value
)

const buildRequest = (): BulkSubscriptionActionRequest => {
  const request: BulkSubscriptionActionRequest = { subscription_ids: [...pendingIds.value], action: action.value }
  if (action.value === 'extend') request.days = days.value
  if (action.value === 'reset_quota') Object.assign(request, { ...resetWindows })
  return request
}

// crypto.randomUUID exists only in secure contexts; plain-HTTP deployments
// still expose crypto.getRandomValues.
const newIdempotencyKey = () => {
  if (typeof crypto.randomUUID === 'function') return crypto.randomUUID()
  const bytes = crypto.getRandomValues(new Uint8Array(16))
  return Array.from(bytes, byte => byte.toString(16).padStart(2, '0')).join('')
}

const idempotencyKeyFor = (request: BulkSubscriptionActionRequest) => {
  const fingerprint = JSON.stringify(request)
  if (pendingKey?.fingerprint !== fingerprint) {
    pendingKey = { fingerprint, key: newIdempotencyKey() }
  }
  return pendingKey.key
}

const submit = async () => {
  if (!canSubmit.value || submitting.value) return
  const request = buildRequest()
  submitting.value = true
  try {
    const result = await subscriptionsAPI.bulkAction(request, idempotencyKeyFor(request))
    pendingKey = null
    const succeeded = result.results.filter(item => item.success).map(item => item.subscription_id)
    const failedItems = result.results.filter(item => !item.success)
    if (succeeded.length > 0) emit('updated', succeeded)
    if (failedItems.length > 0) {
      pendingIds.value = failedItems.map(item => item.subscription_id)
      failures.value = failedItems.map(item => ({
        id: item.subscription_id,
        error: item.error || t('common.unknownError')
      }))
      appStore.showError(
        t('admin.subscriptions.bulkAction.partialFailure', { success: succeeded.length, failed: failedItems.length })
      )
      return
    }
    failures.value = []
    appStore.showSuccess(t('admin.subscriptions.bulkAction.success', { count: succeeded.length }))
    emit('close')
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('common.error')))
  } finally {
    submitting.value = false
  }
}
</script>
