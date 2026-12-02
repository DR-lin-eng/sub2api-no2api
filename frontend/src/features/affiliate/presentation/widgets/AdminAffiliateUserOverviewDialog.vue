<template>
  <BaseDialog
    :show="show"
    :title="t('admin.affiliates.overview.title')"
    width="normal"
    @close="emit('close')"
  >
    <div v-if="loading && !overview" class="flex justify-center py-8" data-testid="affiliate-overview-loading">
      <LoadingSpinner size="md" />
    </div>
    <div v-else-if="overview" class="space-y-4">
      <div class="rounded-lg border border-gray-100 bg-gray-50 p-4 dark:border-dark-700 dark:bg-dark-800">
        <div class="font-mono text-sm text-gray-900 dark:text-white">#{{ overview.user_id }}</div>
        <div class="mt-1 truncate text-sm font-medium text-gray-900 dark:text-white">{{ overview.email || '-' }}</div>
        <div class="mt-0.5 truncate text-sm text-gray-500 dark:text-dark-400">{{ overview.username || '-' }}</div>
      </div>

      <div class="grid gap-3 sm:grid-cols-2">
        <div class="rounded-lg border border-gray-100 bg-white p-3 dark:border-dark-700 dark:bg-dark-900">
          <div class="text-xs text-gray-500 dark:text-dark-400">{{ t('admin.affiliates.overview.affCode') }}</div>
          <div class="mt-1 font-mono text-base font-semibold text-gray-900 dark:text-white">
            {{ overview.aff_code || '-' }}
          </div>
        </div>
        <div class="rounded-lg border border-gray-100 bg-white p-3 dark:border-dark-700 dark:bg-dark-900">
          <div class="text-xs text-gray-500 dark:text-dark-400">{{ t('admin.affiliates.overview.rebateRate') }}</div>
          <div class="mt-1 text-base font-semibold text-gray-900 dark:text-white">
            {{ formatPercent(overview.rebate_rate_percent) }}
          </div>
        </div>
        <div class="rounded-lg border border-gray-100 bg-white p-3 dark:border-dark-700 dark:bg-dark-900">
          <div class="text-xs text-gray-500 dark:text-dark-400">{{ t('admin.affiliates.overview.invitedCount') }}</div>
          <div class="mt-1 text-base font-semibold text-gray-900 dark:text-white">
            {{ overview.invited_count }}
          </div>
        </div>
        <div class="rounded-lg border border-gray-100 bg-white p-3 dark:border-dark-700 dark:bg-dark-900">
          <div class="text-xs text-gray-500 dark:text-dark-400">{{ t('admin.affiliates.overview.rebatedInviteeCount') }}</div>
          <div class="mt-1 text-base font-semibold text-gray-900 dark:text-white">
            {{ overview.rebated_invitee_count }}
          </div>
        </div>
        <div class="rounded-lg border border-gray-100 bg-white p-3 dark:border-dark-700 dark:bg-dark-900">
          <div class="text-xs text-gray-500 dark:text-dark-400">{{ t('admin.affiliates.overview.availableQuota') }}</div>
          <div class="mt-1 text-base font-semibold text-emerald-600 dark:text-emerald-400">
            ${{ formatAmount(overview.available_quota) }}
          </div>
        </div>
        <div
          v-if="(overview.debt ?? 0) > 0"
          class="rounded-lg border border-rose-200 bg-rose-50/50 p-3 dark:border-rose-900/50 dark:bg-rose-950/20"
          data-testid="affiliate-overview-debt"
        >
          <div class="text-xs text-rose-600 dark:text-rose-400">{{ t('admin.affiliates.overview.debt') }}</div>
          <div class="mt-1 text-base font-semibold text-rose-600 dark:text-rose-400">
            ${{ formatAmount(overview.debt ?? 0) }}
          </div>
        </div>
        <div class="rounded-lg border border-gray-100 bg-white p-3 dark:border-dark-700 dark:bg-dark-900">
          <div class="text-xs text-gray-500 dark:text-dark-400">{{ t('admin.affiliates.overview.historyQuota') }}</div>
          <div class="mt-1 text-base font-semibold text-gray-900 dark:text-white">
            ${{ formatAmount(overview.history_quota) }}
          </div>
        </div>
      </div>

      <AdminAffiliateWithdrawForm
        :key="overview.user_id"
        :user-id="overview.user_id"
        :available-quota="overview.available_quota"
        @withdrawn="handleWithdrawn"
      />
    </div>

    <template #footer>
      <div class="flex justify-end">
        <button type="button" class="btn btn-secondary" @click="emit('close')">
          {{ t('common.close') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/common/widgets/feedback/BaseDialog.vue'
import LoadingSpinner from '@/common/widgets/feedback/LoadingSpinner.vue'
import AdminAffiliateWithdrawForm from './AdminAffiliateWithdrawForm.vue'
import { useAppStore } from '@/core/stores/appStore'
import { extractI18nErrorMessage } from '@/core/utils/apiError'
import {
  affiliatesAPI,
  type AffiliateUserOverview,
} from '@/features/affiliate/data/datasources/adminAffiliatesDatasource'

const props = defineProps<{
  show: boolean
  userId: number | null
}>()

const emit = defineEmits<{
  close: []
  withdrawn: [userId: number]
}>()

const { t } = useI18n()
const appStore = useAppStore()
const loading = ref(false)
const overview = ref<AffiliateUserOverview | null>(null)
let requestVersion = 0

function formatAmount(value: number | null | undefined): string {
  return Number(value || 0).toFixed(2)
}

function formatPercent(value: number | null | undefined): string {
  const rounded = Math.round(Number(value || 0) * 100) / 100
  return `${rounded}%`
}

async function fetchOverview(userId: number, options: { clearBeforeLoad: boolean; closeOnError: boolean }) {
  const version = ++requestVersion
  loading.value = true
  if (options.clearBeforeLoad) {
    overview.value = null
  }
  try {
    const res = await affiliatesAPI.getUserOverview(userId)
    if (version !== requestVersion) return
    overview.value = res
  } catch (error) {
    if (version !== requestVersion) return
    if (options.closeOnError) emit('close')
    appStore.showError(extractI18nErrorMessage(error, t, 'admin.affiliates.errors', t('common.error')))
  } finally {
    if (version === requestVersion) {
      loading.value = false
    }
  }
}

async function handleWithdrawn(userId: number) {
  emit('withdrawn', userId)
  if (props.show && props.userId === userId) {
    await fetchOverview(userId, { clearBeforeLoad: false, closeOnError: false })
  }
}

watch(
  () => [props.show, props.userId] as const,
  ([show, userId]) => {
    if (!show || !userId) {
      requestVersion += 1
      loading.value = false
      overview.value = null
      return
    }
    void fetchOverview(userId, { clearBeforeLoad: true, closeOnError: true })
  },
  { immediate: true },
)

onBeforeUnmount(() => {
  requestVersion += 1
})
</script>
