<template>
  <BaseDialog
    :show="show"
    :title="t('admin.subscriptions.adjustSubscription')"
    width="narrow"
    @close="handleClose"
  >
    <form
      v-if="subscription"
      id="extend-subscription-form"
      class="space-y-5"
      @submit.prevent="handleSubmit"
    >
      <div class="rounded-lg bg-gray-50 p-4 dark:bg-dark-700">
        <p class="text-sm text-gray-600 dark:text-gray-400">
          {{ t('admin.subscriptions.adjustingFor') }}
          <span class="font-medium text-gray-900 dark:text-white">{{
            subscription.user?.email
          }}</span>
        </p>
        <p class="mt-1 text-sm text-gray-600 dark:text-gray-400">
          {{ t('admin.subscriptions.currentExpiration') }}:
          <span class="font-medium tabular-nums text-gray-900 dark:text-white">
            {{
              subscription.expires_at
                ? formatDateTimeToMinute(subscription.expires_at)
                : t('admin.subscriptions.noExpiration')
            }}
          </span>
        </p>
        <p v-if="subscription.expires_at" class="mt-1 text-sm text-gray-600 dark:text-gray-400">
          {{ t('admin.subscriptions.remainingDays') }}:
          <span class="font-medium tabular-nums text-gray-900 dark:text-white">
            {{ getDaysRemaining(subscription.expires_at) ?? 0 }}
          </span>
        </p>
      </div>

      <div>
        <label class="input-label">{{ t('admin.subscriptions.form.adjustDays') }}</label>
        <div class="mb-2 flex flex-wrap gap-2">
          <button
            v-for="preset in QUICK_DAY_PRESETS"
            :key="preset"
            type="button"
            :data-test="`quick-days-${preset}`"
            :class="[
              'rounded-md border px-2.5 py-1 text-xs font-medium tabular-nums transition-colors',
              days === preset
                ? 'border-primary-500 bg-primary-50 text-primary-700 dark:border-primary-400 dark:bg-primary-900/30 dark:text-primary-300'
                : 'border-gray-200 bg-white text-gray-700 hover:bg-gray-50 dark:border-dark-600 dark:bg-dark-700 dark:text-gray-300 dark:hover:bg-dark-600'
            ]"
            @click="days = preset"
          >
            {{ preset > 0 ? `+${preset}` : preset }}
          </button>
        </div>
        <input
          v-model.number="days"
          data-test="adjust-days-input"
          type="number"
          required
          class="input text-center tabular-nums"
          :placeholder="t('admin.subscriptions.adjustDaysPlaceholder')"
        />
        <p class="input-hint">{{ t('admin.subscriptions.adjustHint') }}</p>
      </div>

      <!-- Real-time New Expiration Preview -->
      <div
        v-if="previewExpiresAt"
        data-test="adjust-expiration-preview"
        :class="[
          'rounded-lg border px-3 py-2.5 text-sm',
          previewWouldExpire
            ? 'border-red-200 bg-red-50 text-red-700 dark:border-red-800/60 dark:bg-red-900/20 dark:text-red-300'
            : 'border-blue-200 bg-blue-50 text-blue-700 dark:border-blue-800/60 dark:bg-blue-900/20 dark:text-blue-300'
        ]"
      >
        <div class="flex items-center justify-between gap-2">
          <span>{{ t('admin.subscriptions.newExpirationPreview') }}</span>
          <span class="font-medium tabular-nums">{{ formatDateTimeToMinute(previewExpiresAt) }}</span>
        </div>
        <p v-if="previewWouldExpire" class="mt-1 text-xs">
          {{ t('admin.subscriptions.adjustWouldExpire') }}
        </p>
      </div>
    </form>

    <template #footer>
      <div v-if="subscription" class="flex justify-end gap-3">
        <button type="button" class="btn btn-secondary" :disabled="submitting" @click="handleClose">
          {{ t('common.cancel') }}
        </button>
        <button
          type="submit"
          form="extend-subscription-form"
          data-test="adjust-submit-btn"
          :disabled="submitting || !canSubmit"
          class="btn btn-primary"
        >
          {{ submitting ? t('admin.subscriptions.adjusting') : t('admin.subscriptions.adjust') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/core/stores/appStore'
import adminSubscriptionsAPI from '@/features/admin-subscriptions/data/datasources/adminSubscriptionsDatasource'
import type { UserSubscription } from '@/types'
import { formatDateTimeToMinute } from '@/core/utils/format'
import { getDaysRemaining } from '@/core/utils/subscriptionQuota'
import BaseDialog from '@/common/widgets/feedback/BaseDialog.vue'

const QUICK_DAY_PRESETS = [-7, 7, 30, 90] as const
const ONE_DAY_MS = 24 * 60 * 60 * 1000

interface Props {
  show: boolean
  subscription: UserSubscription | null
}

interface Emits {
  (e: 'close'): void
  (e: 'adjusted'): void
}

const props = defineProps<Props>()
const emit = defineEmits<Emits>()

const { t } = useI18n()
const appStore = useAppStore()

const days = ref<number>(30)
const submitting = ref(false)

watch(
  () => [props.show, props.subscription?.id],
  ([visible]) => {
    if (visible) {
      days.value = 30
    }
  }
)

const isValidDays = computed(
  () =>
    typeof days.value === 'number' &&
    Number.isInteger(days.value) &&
    days.value !== 0 &&
    days.value >= -36500 &&
    days.value <= 36500
)

const previewExpiresAt = computed<Date | null>(() => {
  if (!props.subscription?.expires_at || !isValidDays.value) return null
  const currentExp = new Date(props.subscription.expires_at)
  if (!Number.isFinite(currentExp.getTime())) return null
  const nowMs = Date.now()
  const baseMs = currentExp.getTime() <= nowMs ? nowMs : currentExp.getTime()
  return new Date(baseMs + days.value * ONE_DAY_MS)
})

const previewWouldExpire = computed(() => {
  if (!previewExpiresAt.value) return false
  return previewExpiresAt.value.getTime() <= Date.now()
})

const canSubmit = computed(() => isValidDays.value && !previewWouldExpire.value)

function handleClose() {
  if (submitting.value) return
  emit('close')
}

async function handleSubmit() {
  if (!props.subscription || submitting.value) return

  if (!isValidDays.value) {
    appStore.showError(
      days.value === 0
        ? t('admin.subscriptions.adjustDaysZero')
        : t('admin.subscriptions.adjustOutOfRange')
    )
    return
  }

  if (previewWouldExpire.value) {
    appStore.showError(t('admin.subscriptions.adjustWouldExpire'))
    return
  }

  submitting.value = true
  try {
    await adminSubscriptionsAPI.extend(props.subscription.id, { days: days.value })
    appStore.showSuccess(t('admin.subscriptions.subscriptionAdjusted'))
    emit('adjusted')
    emit('close')
  } catch (error: any) {
    appStore.showError(error.response?.data?.detail || t('admin.subscriptions.failedToAdjust'))
    console.error('Error adjusting subscription:', error)
  } finally {
    submitting.value = false
  }
}
</script>
