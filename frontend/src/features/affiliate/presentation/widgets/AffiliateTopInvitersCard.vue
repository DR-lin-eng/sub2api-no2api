<template>
  <div class="card p-5">
    <div class="mb-4 flex flex-wrap items-center justify-between gap-2">
      <h3 class="text-sm font-semibold text-gray-900 dark:text-white">
        {{ t('admin.affiliates.dashboard.leaderboard.title') }}
      </h3>
      <div class="inline-flex rounded-lg border border-gray-200 p-0.5 dark:border-dark-600">
        <button
          type="button"
          class="rounded-md px-2.5 py-1 text-xs font-medium transition-colors"
          :class="mode === 'rebate'
            ? 'bg-primary-600 text-white'
            : 'text-gray-600 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700'"
          @click="mode = 'rebate'"
        >
          {{ t('admin.affiliates.dashboard.leaderboard.byRebate') }}
        </button>
        <button
          type="button"
          class="rounded-md px-2.5 py-1 text-xs font-medium transition-colors"
          :class="mode === 'invites'
            ? 'bg-primary-600 text-white'
            : 'text-gray-600 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700'"
          @click="mode = 'invites'"
        >
          {{ t('admin.affiliates.dashboard.leaderboard.byInvites') }}
        </button>
      </div>
    </div>

    <div v-if="items.length === 0" class="flex h-52 items-center justify-center text-sm text-gray-500 dark:text-gray-400">
      {{ t('admin.affiliates.dashboard.noData') }}
    </div>

    <div v-else class="space-y-2">
      <button
        v-for="(item, idx) in items"
        :key="item.user_id"
        type="button"
        class="flex w-full items-center justify-between gap-3 rounded-xl border border-transparent px-3 py-2.5 text-left transition-colors hover:border-gray-200 hover:bg-gray-50 dark:hover:border-dark-600 dark:hover:bg-dark-700/60"
        @click="$emit('select-user', item.user_id)"
      >
        <div class="flex min-w-0 items-center gap-3">
          <span
            class="flex h-6 w-6 shrink-0 items-center justify-center rounded-full text-xs font-bold"
            :class="rankClass(idx)"
          >
            {{ idx + 1 }}
          </span>
          <div class="min-w-0">
            <div class="flex items-center gap-1.5">
              <span class="truncate text-sm font-medium text-gray-900 dark:text-white">
                {{ item.email || item.username || `#${item.user_id}` }}
              </span>
              <span
                v-if="item.custom_rebate_rate != null"
                class="shrink-0 rounded bg-amber-100 px-1.5 py-0.5 text-[10px] font-medium text-amber-700 dark:bg-amber-900/30 dark:text-amber-300"
              >
                {{ formatPercent(item.effective_rebate_rate) }}
              </span>
            </div>
            <div class="mt-0.5 flex flex-wrap items-center gap-2 text-xs text-gray-500 dark:text-gray-400">
              <span class="font-mono">{{ item.aff_code }}</span>
              <span>·</span>
              <span>{{ t('admin.affiliates.dashboard.leaderboard.invitedStat', { count: item.invited_count, rebated: item.rebated_invitee_count }) }}</span>
            </div>
          </div>
        </div>

        <div class="shrink-0 text-right">
          <p class="text-sm font-semibold text-gray-900 dark:text-white">
            <template v-if="mode === 'rebate'">
              ${{ formatUsd(item.history_quota) }}
            </template>
            <template v-else>
              {{ t('admin.affiliates.dashboard.leaderboard.inviteCountValue', { count: item.invited_count }) }}
            </template>
          </p>
          <p class="text-xs text-gray-500 dark:text-gray-400">
            <template v-if="mode === 'rebate'">
              {{ t('admin.affiliates.dashboard.leaderboard.periodRebate', { amount: formatUsd(item.period_rebate_amount) }) }}
            </template>
            <template v-else>
              {{ t('admin.affiliates.dashboard.leaderboard.totalRebate', { amount: formatUsd(item.history_quota) }) }}
            </template>
          </p>
        </div>
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AffiliateDashboardTopInviter } from '@/features/affiliate/data/datasources/adminAffiliatesDatasource'

const { t } = useI18n()

const props = defineProps<{
  byRebate: AffiliateDashboardTopInviter[]
  byInvites: AffiliateDashboardTopInviter[]
}>()

defineEmits<{
  (e: 'select-user', userId: number): void
}>()

const mode = ref<'rebate' | 'invites'>('rebate')

const items = computed(() =>
  mode.value === 'rebate' ? props.byRebate || [] : props.byInvites || [],
)

function rankClass(idx: number): string {
  if (idx === 0) return 'bg-yellow-100 text-yellow-700 dark:bg-yellow-900/30 dark:text-yellow-400'
  if (idx === 1) return 'bg-gray-200 text-gray-600 dark:bg-gray-700 dark:text-gray-300'
  if (idx === 2) return 'bg-amber-100 text-amber-700 dark:bg-amber-900/30 dark:text-amber-400'
  return 'bg-gray-100 text-gray-500 dark:bg-dark-700 dark:text-gray-400'
}

function formatUsd(v: number): string {
  return Number(v || 0).toFixed(2)
}

function formatPercent(v: number): string {
  return `${Number(v || 0).toFixed(2).replace(/\.00$/, '')}%`
}
</script>
