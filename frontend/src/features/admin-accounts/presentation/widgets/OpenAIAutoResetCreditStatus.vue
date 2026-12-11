<template>
  <div v-if="account.extra?.auto_reset_credit_enabled === true && state?.status" class="flex max-w-full flex-wrap items-center gap-1 text-[10px]" data-testid="auto-reset-credit-state">
    <span class="rounded bg-gray-100 px-1.5 py-0.5 text-gray-600 dark:bg-dark-800 dark:text-gray-300">{{ t(statusLabels[state.status] || 'admin.accounts.autoResetCredit.status.failed') }} <span v-if="state.trigger_window">{{ state.trigger_window }}</span></span>
    <span v-if="state.checked_at" class="text-gray-500" :title="state.checked_at">{{ formatDateTime(state.checked_at) }}</span>
    <span v-if="state.error_code" class="max-w-full break-all text-amber-600 dark:text-amber-400">{{ state.error_code }}</span>
  </div>
</template>
<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Account } from '@/types'
import { formatDateTime } from '@/core/utils/format'
const props = defineProps<{ account: Account }>()
const { t } = useI18n()
const state = computed(() => props.account.extra?.codex_auto_reset_credit_state)
const statusLabels: Record<string, string> = {
  checking: 'admin.accounts.autoResetCredit.status.checking', available: 'admin.accounts.autoResetCredit.status.available',
  resetting: 'admin.accounts.autoResetCredit.status.resetting', success: 'admin.accounts.autoResetCredit.status.success',
  no_credit: 'admin.accounts.autoResetCredit.status.no_credit', failed: 'admin.accounts.autoResetCredit.status.failed',
}
</script>
