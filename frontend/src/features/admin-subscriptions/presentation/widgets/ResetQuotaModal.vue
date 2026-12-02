<template>
  <BaseDialog
    :show="show"
    :title="t('admin.subscriptions.resetQuotaTitle')"
    width="narrow"
    @close="handleClose"
  >
    <div v-if="subscription" class="space-y-4">
      <p class="text-sm text-gray-600 dark:text-gray-400">
        {{
          t('admin.subscriptions.resetQuotaSelectDesc', {
            user: subscription.user?.email || `#${subscription.user_id}`
          })
        }}
      </p>

      <div class="space-y-2.5">
        <label
          v-for="item in windowItems"
          :key="item.key"
          class="flex cursor-pointer items-center justify-between gap-3 rounded-lg border border-gray-200 px-3 py-2.5 transition-colors hover:bg-gray-50 dark:border-dark-600 dark:hover:bg-dark-700/60"
        >
          <div class="flex items-center gap-2.5">
            <input
              v-model="windows[item.key]"
              :data-test="`reset-window-${item.key}`"
              type="checkbox"
              class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500 dark:border-dark-500 dark:bg-dark-700"
            />
            <span class="text-sm font-medium text-gray-800 dark:text-gray-200">
              {{ item.label }}
            </span>
          </div>
          <span class="text-xs tabular-nums text-gray-500 dark:text-gray-400">
            <template v-if="item.limit">
              ${{ item.used.toFixed(2) }} / ${{ item.limit.toFixed(2) }}
            </template>
            <template v-else>
              {{ t('admin.subscriptions.noLimits') }}
            </template>
          </span>
        </label>
      </div>
    </div>

    <template #footer>
      <div class="flex justify-end gap-3">
        <button type="button" class="btn btn-secondary" :disabled="submitting" @click="handleClose">
          {{ t('common.cancel') }}
        </button>
        <button
          type="button"
          data-test="reset-quota-submit-btn"
          :disabled="submitting || !hasSelectedWindow"
          class="btn btn-primary"
          @click="handleSubmit"
        >
          {{ t('admin.subscriptions.resetQuota') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/core/stores/appStore'
import adminSubscriptionsAPI from '@/features/admin-subscriptions/data/datasources/adminSubscriptionsDatasource'
import type { UserSubscription } from '@/types'
import BaseDialog from '@/common/widgets/feedback/BaseDialog.vue'

interface Props {
  show: boolean
  subscription: UserSubscription | null
}

interface Emits {
  (e: 'close'): void
  (e: 'reset'): void
}

const props = defineProps<Props>()
const emit = defineEmits<Emits>()

const { t } = useI18n()
const appStore = useAppStore()

const submitting = ref(false)
const windows = reactive({
  daily: true,
  weekly: true,
  monthly: true
})

const windowItems = computed(() => {
  const sub = props.subscription
  return [
    {
      key: 'daily' as const,
      label: t('admin.subscriptions.daily'),
      used: sub?.daily_usage_usd ?? 0,
      limit: sub?.group?.daily_limit_usd ?? null
    },
    {
      key: 'weekly' as const,
      label: t('admin.subscriptions.weekly'),
      used: sub?.weekly_usage_usd ?? 0,
      limit: sub?.group?.weekly_limit_usd ?? null
    },
    {
      key: 'monthly' as const,
      label: t('admin.subscriptions.monthly'),
      used: sub?.monthly_usage_usd ?? 0,
      limit: sub?.group?.monthly_limit_usd ?? null
    }
  ]
})

const hasSelectedWindow = computed(() => windows.daily || windows.weekly || windows.monthly)

watch(
  () => [props.show, props.subscription?.id] as const,
  ([visible]) => {
    if (!visible || !props.subscription) return
    const group = props.subscription.group
    const hasDaily = Boolean(group?.daily_limit_usd && group.daily_limit_usd > 0)
    const hasWeekly = Boolean(group?.weekly_limit_usd && group.weekly_limit_usd > 0)
    const hasMonthly = Boolean(group?.monthly_limit_usd && group.monthly_limit_usd > 0)

    if (hasDaily || hasWeekly || hasMonthly) {
      windows.daily = hasDaily
      windows.weekly = hasWeekly
      windows.monthly = hasMonthly
    } else {
      windows.daily = true
      windows.weekly = true
      windows.monthly = true
    }
  },
  { immediate: true }
)

function handleClose() {
  if (submitting.value) return
  emit('close')
}

async function handleSubmit() {
  if (submitting.value) return
  if (!props.subscription || submitting.value) return
  if (!hasSelectedWindow.value) {
    appStore.showError(t('admin.subscriptions.bulkAction.windowsRequired'))
    return
  }

  submitting.value = true
  try {
    await adminSubscriptionsAPI.resetQuota(props.subscription.id, {
      daily: windows.daily,
      weekly: windows.weekly,
      monthly: windows.monthly
    })
    appStore.showSuccess(t('admin.subscriptions.quotaResetSuccess'))
    emit('reset')
    emit('close')
  } catch (error: any) {
    appStore.showError(error.response?.data?.detail || t('admin.subscriptions.failedToResetQuota'))
    console.error('Error resetting quota:', error)
  } finally {
    submitting.value = false
  }
}
</script>
