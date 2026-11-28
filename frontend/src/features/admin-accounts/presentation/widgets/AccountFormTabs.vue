<template>
  <div role="group" :aria-label="t('admin.accounts.providerSetup.settings')" class="sticky -top-3 z-10 mb-5 overflow-x-auto border-b border-gray-200 bg-white py-2.5 dark:border-dark-700 dark:bg-dark-800 sm:-top-4">
    <div class="flex w-max max-w-full items-center gap-1 rounded-xl bg-gray-100 p-1 dark:bg-dark-900">
      <button
        v-for="tab in tabs"
        :key="tab"
        type="button"
        :data-tour="`account-tab-${tab}`"
        :aria-pressed="model === tab"
        class="inline-flex items-center gap-1.5 whitespace-nowrap rounded-lg px-3 py-1.5 text-sm font-medium transition-all focus-visible:outline-primary-500 sm:px-3.5"
        :class="model === tab
          ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-white'
          : 'text-gray-500 hover:text-gray-800 dark:text-gray-400 dark:hover:text-white'"
        @click="model = tab"
      >
        <Icon :name="icons[tab]" size="sm" class="hidden sm:block" />
        <span>{{ t(labels[tab]) }}</span>
        <span
          v-if="(badges?.[tab]?.count ?? 0) > 0"
          class="inline-flex h-5 min-w-[1.25rem] items-center justify-center rounded-full px-1.5 text-[11px] font-semibold"
          :class="model === tab
            ? 'bg-primary-100 text-primary-700 dark:bg-primary-900/50 dark:text-primary-300'
            : 'bg-gray-200 text-gray-600 dark:bg-dark-700 dark:text-gray-300'"
        >
          {{ badges?.[tab]?.count }}
        </span>
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import type { AccountFormTab } from '../composables/useAccountFormTab'

const props = defineProps<{
  openai: boolean
  badges?: Partial<Record<AccountFormTab, { count?: number }>>
}>()

const { t } = useI18n()
const tabs = computed<AccountFormTab[]>(() => props.openai ? ['connection', 'openai', 'scheduling'] : ['connection', 'scheduling'])
const labels = {
  connection: 'admin.accounts.providerSetup.connection',
  openai: 'admin.accounts.providerSetup.openai',
  scheduling: 'admin.accounts.providerSetup.scheduling',
} satisfies Record<AccountFormTab, string>
const icons = { connection: 'key', openai: 'cog', scheduling: 'shield' } as const
const model = defineModel<AccountFormTab>({ required: true })
</script>
