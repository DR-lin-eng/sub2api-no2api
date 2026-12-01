<template>
  <span
    v-if="snapshot"
    data-testid="openai-codex-credits"
    class="inline-flex max-w-full items-center gap-1 rounded px-1.5 py-0.5 text-[10px] font-medium text-emerald-700 dark:text-emerald-400"
    :title="title"
  >
    {{ t('admin.accounts.openaiQuotaReset.points') }}
    <span class="truncate tabular-nums">{{ display }}</span>
  </span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Account } from '@/types'
import type { OpenAIQuotaUsage } from '@/features/admin-accounts/data/dtos/openAIQuotaDtos'
import { formatDateTime } from '@/core/utils/format'
import { readOpenAICredits, type OpenAICreditsSnapshot } from '../openAICredits'

const props = defineProps<{
  account: Account
  // Result of an explicit query in this view; takes precedence over the cache.
  usage?: OpenAIQuotaUsage | null
}>()

const { t } = useI18n()

const snapshot = computed<OpenAICreditsSnapshot | null>(() => {
  if (props.usage?.source === 'active') {
    const credits = readOpenAICredits(props.usage.credits)
    return credits ? { credits, fetched_at: props.usage.fetched_at } : null
  }
  const cached = (props.account.extra as Record<string, unknown> | undefined)?.codex_credits_snapshot as
    | { credits?: unknown; fetched_at?: unknown }
    | undefined
  const credits = readOpenAICredits(cached?.credits)
  if (!credits) return null
  return { credits, fetched_at: typeof cached?.fetched_at === 'number' ? cached.fetched_at : 0 }
})

const display = computed(() => {
  const credits = snapshot.value?.credits
  if (!credits) return ''
  if (credits.unlimited) return t('admin.accounts.openaiQuotaReset.pointsUnlimited')
  if (!credits.has_credits) return '0'
  // Keep the upstream decimal string intact, including fractional points.
  const balance = credits.balance?.trim()
  if (balance && Number.isFinite(Number(balance)) && Number(balance) >= 0) return balance
  return t('admin.accounts.openaiQuotaReset.pointsAvailable')
})

const title = computed(() => {
  const hint = t('admin.accounts.openaiQuotaReset.pointsTooltip')
  const fetchedAt = snapshot.value?.fetched_at
  if (!fetchedAt) return hint
  return `${hint}\n${t('admin.accounts.openaiQuotaReset.pointsUpdatedAt', {
    time: formatDateTime(new Date(fetchedAt * 1000)),
  })}`
})
</script>
