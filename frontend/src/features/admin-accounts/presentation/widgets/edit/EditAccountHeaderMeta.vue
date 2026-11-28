<template>
  <div class="ml-3 flex min-w-0 flex-1 flex-wrap items-center gap-2">
    <span
      :class="[
        'inline-flex shrink-0 items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-xs font-semibold',
        platformBadgeClass(account.platform)
      ]"
    >
      <PlatformIcon :platform="account.platform" size="xs" />
      <span>{{ modelProviderLabel(t, account.platform) }}</span>
    </span>

    <span class="truncate text-sm font-semibold text-gray-900 dark:text-white" :title="displayName">
      {{ displayName }}
    </span>

    <span class="shrink-0 font-mono text-xs text-gray-400 dark:text-dark-400">
      #{{ account.id }}
    </span>

    <span class="hidden shrink-0 rounded-md bg-gray-100 px-2 py-0.5 text-[11px] font-medium text-gray-600 dark:bg-dark-700 dark:text-gray-300 sm:inline-flex">
      {{ typeLabel }}
    </span>

    <span
      :class="[
        'hidden shrink-0 items-center gap-1.5 rounded-full px-2 py-0.5 text-[11px] font-medium sm:inline-flex',
        statusBadgeClass
      ]"
    >
      <span :class="['h-1.5 w-1.5 rounded-full', statusDotClass]" />
      <span>{{ statusLabel }}</span>
    </span>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import PlatformIcon from '@/common/widgets/icons/PlatformIcon.vue'
import { modelProviderLabel } from '@/core/constants/modelProviders'
import { platformBadgeClass } from '@/core/utils/platformColors'
import type { Account } from '@/types'

const props = defineProps<{
  account: Account
  name: string
  status: Account['status']
}>()

const { t } = useI18n()

const displayName = computed(() => props.name.trim() || props.account.name)

const typeLabelMap: Record<string, string> = {
  oauth: 'admin.accounts.types.oauth',
  'setup-token': 'admin.accounts.providerSetup.typeSetupToken',
  apikey: 'admin.accounts.types.api_key',
  bedrock: 'admin.accounts.bedrockLabel',
  service_account: 'admin.accounts.providerSetup.typeServiceAccount',
  upstream: 'admin.accounts.types.upstream',
}

const typeLabel = computed(() => {
  const key = typeLabelMap[props.account.type]
  return key ? t(key) : props.account.type
})

const statusLabel = computed(() => {
  if (props.status === 'active') return t('common.active')
  if (props.status === 'error') return t('admin.accounts.status.error')
  return t('common.inactive')
})

const statusBadgeClass = computed(() => {
  if (props.status === 'active') {
    return 'bg-emerald-50 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300'
  }
  if (props.status === 'error') {
    return 'bg-red-50 text-red-700 dark:bg-red-900/30 dark:text-red-300'
  }
  return 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-400'
})

const statusDotClass = computed(() => {
  if (props.status === 'active') return 'bg-emerald-500'
  if (props.status === 'error') return 'bg-red-500'
  return 'bg-gray-400'
})
</script>
