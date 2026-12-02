<template>
  <form class="space-y-3 rounded-lg border border-gray-200 p-4 dark:border-dark-700" @submit.prevent="requestConfirm">
    <div>
      <div class="text-sm font-medium text-gray-900 dark:text-white">{{ t('admin.affiliates.withdraw.title') }}</div>
      <p class="mt-1 text-xs text-gray-500 dark:text-dark-400">{{ t('admin.affiliates.withdraw.hint') }}</p>
    </div>

    <div class="flex flex-col gap-2 sm:flex-row sm:items-center">
      <div class="relative flex flex-1 items-center">
        <span class="pointer-events-none absolute left-3 text-sm text-gray-500 dark:text-dark-400">$</span>
        <input
          v-model="amountInput"
          type="number"
          min="0"
          step="any"
          :max="availableQuotaNum"
          :disabled="submitting || availableQuotaNum <= 0"
          class="input flex-1 pl-7 pr-16"
          :aria-label="t('admin.affiliates.withdraw.amount')"
          :placeholder="t('admin.affiliates.withdraw.amount')"
          data-testid="affiliate-withdraw-amount"
          @input="pendingKey = ''"
        />
        <button
          type="button"
          class="absolute right-1.5 whitespace-nowrap shrink-0 rounded-md px-2 py-1 text-xs font-medium text-primary-600 transition-colors hover:bg-primary-50 disabled:cursor-not-allowed disabled:opacity-50 dark:text-primary-400 dark:hover:bg-primary-900/30"
          :disabled="submitting || availableQuotaNum <= 0"
          data-testid="affiliate-withdraw-fill-max"
          @click="fillMaxAmount"
        >
          {{ t('admin.affiliates.withdraw.fillMax') }}
        </button>
      </div>
      <button
        type="submit"
        class="btn btn-primary whitespace-nowrap shrink-0 inline-flex items-center justify-center gap-1.5"
        :disabled="!canSubmit"
        data-testid="affiliate-withdraw-submit"
      >
        <span
          v-if="submitting"
          class="h-3.5 w-3.5 animate-spin rounded-full border-2 border-current border-t-transparent"
          aria-hidden="true"
        />
        <span>{{ submitting ? t('common.processing') : t('admin.affiliates.withdraw.submit') }}</span>
      </button>
    </div>

    <p
      v-if="availableQuotaNum <= 0"
      class="text-xs text-amber-600 dark:text-amber-400"
      data-testid="affiliate-withdraw-no-quota"
    >
      {{ t('admin.affiliates.withdraw.noAvailableQuota') }}
    </p>
    <p
      v-else-if="validationHint"
      role="alert"
      class="text-xs text-red-600 dark:text-red-400"
      data-testid="affiliate-withdraw-validation"
    >
      {{ validationHint }}
    </p>

    <ConfirmDialog
      :show="showConfirm"
      :title="t('admin.affiliates.withdraw.confirmTitle')"
      :message="t('admin.affiliates.withdraw.confirmMessage', { amount: formattedPendingAmount })"
      :confirm-text="t('admin.affiliates.withdraw.confirmAction')"
      :cancel-text="t('common.cancel')"
      :danger="true"
      @confirm="confirmWithdraw"
      @cancel="showConfirm = false"
    />
  </form>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import ConfirmDialog from '@/common/widgets/feedback/ConfirmDialog.vue'
import { useAppStore } from '@/core/stores/appStore'
import { extractI18nErrorMessage } from '@/core/utils/apiError'
import { affiliatesAPI } from '@/features/affiliate/data/datasources/adminAffiliatesDatasource'

const props = defineProps<{
  userId: number
  availableQuota: number
}>()

const emit = defineEmits<{
  withdrawn: [userId: number]
}>()

const { t } = useI18n()
const appStore = useAppStore()
const amountInput = ref<string | number>('')
const submitting = ref(false)
const showConfirm = ref(false)
// Kept across a failed submit so retrying the same amount replays instead of deducting twice.
const pendingKey = ref('')

const availableQuotaNum = computed(() => {
  const num = Number(props.availableQuota || 0)
  return Number.isFinite(num) && num > 0 ? num : 0
})

const parsedAmount = computed<number | null>(() => {
  const raw = String(amountInput.value ?? '').trim()
  if (!raw) return null
  const num = Number(raw)
  return Number.isFinite(num) ? num : Number.NaN
})

const validationHint = computed(() => {
  if (parsedAmount.value === null) return ''
  if (!Number.isFinite(parsedAmount.value) || parsedAmount.value <= 0) {
    return t('admin.affiliates.withdraw.invalidAmount')
  }
  if (parsedAmount.value > availableQuotaNum.value) {
    return t('admin.affiliates.withdraw.exceedsQuota', { max: availableQuotaNum.value.toFixed(2) })
  }
  return ''
})

const canSubmit = computed(() => {
  const value = parsedAmount.value
  return !submitting.value && availableQuotaNum.value > 0 && value !== null && Number.isFinite(value) && value > 0 && value <= availableQuotaNum.value
})

const formattedPendingAmount = computed(() => {
  const value = parsedAmount.value
  return value !== null && Number.isFinite(value) ? value.toFixed(2) : '0.00'
})

function fillMaxAmount() {
  if (submitting.value || availableQuotaNum.value <= 0) return
  amountInput.value = String(availableQuotaNum.value)
  pendingKey.value = ''
}

function newIdempotencyKey(): string {
  return globalThis.crypto?.randomUUID?.() ?? `${Date.now()}-${Math.random().toString(36).slice(2)}`
}

function requestConfirm() {
  if (!canSubmit.value) return
  showConfirm.value = true
}

async function confirmWithdraw() {
  showConfirm.value = false
  if (!canSubmit.value || parsedAmount.value === null) return
  if (!pendingKey.value) pendingKey.value = newIdempotencyKey()
  submitting.value = true
  try {
    await affiliatesAPI.withdrawUserQuota(props.userId, parsedAmount.value, pendingKey.value)
    pendingKey.value = ''
    amountInput.value = ''
    appStore.showSuccess(t('admin.affiliates.withdraw.success'))
    emit('withdrawn', props.userId)
  } catch (error) {
    appStore.showError(extractI18nErrorMessage(error, t, 'admin.affiliates.errors', t('common.error')))
  } finally {
    submitting.value = false
  }
}
</script>
