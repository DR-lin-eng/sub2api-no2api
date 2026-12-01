<template>
  <form class="space-y-3 rounded-lg border border-gray-100 p-4 dark:border-dark-700" @submit.prevent="submit">
    <div>
      <div class="text-sm font-medium text-gray-900 dark:text-white">{{ t('admin.affiliates.withdraw.title') }}</div>
      <p class="mt-1 text-xs text-gray-500 dark:text-dark-400">{{ t('admin.affiliates.withdraw.hint') }}</p>
    </div>
    <div class="flex flex-col gap-2 sm:flex-row">
      <input
        v-model.number="amount"
        type="number"
        min="0"
        step="0.01"
        :max="props.availableQuota"
        class="input flex-1"
        :aria-label="t('admin.affiliates.withdraw.amount')"
        :placeholder="t('admin.affiliates.withdraw.amount')"
        data-testid="affiliate-withdraw-amount"
        @input="pendingKey = ''"
      />
      <button type="submit" class="btn btn-primary" :disabled="!canSubmit" data-testid="affiliate-withdraw-submit">
        {{ t('admin.affiliates.withdraw.submit') }}
      </button>
    </div>
  </form>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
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
const amount = ref<number | null>(null)
const submitting = ref(false)
// Kept across a failed submit so retrying the same amount replays instead of deducting twice.
const pendingKey = ref('')

const canSubmit = computed(() => {
  const value = Number(amount.value)
  return !submitting.value && Number.isFinite(value) && value > 0 && value <= Number(props.availableQuota || 0)
})

function newIdempotencyKey(): string {
  return globalThis.crypto?.randomUUID?.() ?? `${Date.now()}-${Math.random().toString(36).slice(2)}`
}

async function submit() {
  if (!canSubmit.value) return
  if (!pendingKey.value) pendingKey.value = newIdempotencyKey()
  submitting.value = true
  try {
    await affiliatesAPI.withdrawUserQuota(props.userId, Number(amount.value), pendingKey.value)
    pendingKey.value = ''
    amount.value = null
    appStore.showSuccess(t('admin.affiliates.withdraw.success'))
    emit('withdrawn', props.userId)
  } catch (error) {
    appStore.showError(extractI18nErrorMessage(error, t, 'admin.affiliates.errors', t('common.error')))
  } finally {
    submitting.value = false
  }
}
</script>
