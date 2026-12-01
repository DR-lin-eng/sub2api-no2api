<template>
  <BaseDialog :show="show" :title="t('admin.subscriptions.bulkAction.title')" width="normal" @close="emit('close')">
    <form id="bulk-subscription-action-form" class="space-y-4" @submit.prevent="submit">
      <p class="text-sm text-gray-600 dark:text-gray-300">
        {{ t('admin.subscriptions.bulkAction.selectedCount', { count: pendingIds.length }) }}
      </p>
      <p v-if="pendingIds.length > MAX_BULK" class="text-sm text-red-600" data-test="too-many">
        {{ t('admin.subscriptions.bulkAction.tooMany') }}
      </p>
      <fieldset>
        <legend class="input-label">{{ t('admin.subscriptions.bulkAction.action') }}</legend>
        <div class="flex flex-wrap gap-4">
          <label v-for="option in actions" :key="option" class="flex items-center gap-2 text-sm">
            <input v-model="action" type="radio" :value="option" :data-test="`action-${option}`" />
            {{ t(actionLabels[option]) }}
          </label>
        </div>
      </fieldset>
      <div v-if="action === 'extend'">
        <label class="input-label" for="bulk-subscription-days">{{ t('admin.subscriptions.bulkAction.days') }}</label>
        <input id="bulk-subscription-days" v-model.number="days" type="number" step="1" class="input" data-test="days" />
      </div>
      <div v-else-if="action === 'reset_quota'" class="flex gap-4">
        <label v-for="window in windows" :key="window" class="flex items-center gap-2 text-sm">
          <input v-model="resetWindows[window]" type="checkbox" :data-test="`window-${window}`" />
          {{ t(windowLabels[window]) }}
        </label>
      </div>
      <p v-else-if="action === 'revoke'" class="text-sm text-amber-600">
        {{ t('admin.subscriptions.bulkAction.revokeWarning') }}
      </p>
      <p v-if="validationError" class="text-sm text-red-600" data-test="validation-error">{{ validationError }}</p>
      <p v-if="failedCount > 0" class="text-sm text-red-600" data-test="failure-hint">
        {{ t('admin.subscriptions.bulkAction.failureHint') }}
      </p>
    </form>
    <template #footer>
      <div class="flex justify-end gap-3">
        <button type="button" class="btn btn-secondary" @click="emit('close')">{{ t('common.cancel') }}</button>
        <button
          type="submit"
          form="bulk-subscription-action-form"
          class="btn btn-primary"
          data-test="apply"
          :disabled="submitting || !canSubmit"
        >
          {{ t('admin.subscriptions.bulkAction.apply') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/core/stores/appStore'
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
const failedCount = ref(0)
const submitting = ref(false)
// Reused only while the exact request is retried after an unanswered call.
let pendingKey: { fingerprint: string; key: string } | null = null

watch(
  () => [props.show, props.selectedIds] as const,
  ([show]) => {
    if (!show) return
    pendingIds.value = [...new Set(props.selectedIds)]
    failedCount.value = 0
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
    const failed = result.results.filter(item => !item.success).map(item => item.subscription_id)
    if (succeeded.length > 0) emit('updated', succeeded)
    if (failed.length > 0) {
      pendingIds.value = failed
      failedCount.value = failed.length
      appStore.showError(
        t('admin.subscriptions.bulkAction.partialFailure', { success: succeeded.length, failed: failed.length })
      )
      return
    }
    appStore.showSuccess(t('admin.subscriptions.bulkAction.success', { count: succeeded.length }))
    emit('close')
  } catch (error) {
    appStore.showError((error as { message?: string })?.message || t('common.error'))
  } finally {
    submitting.value = false
  }
}
</script>
