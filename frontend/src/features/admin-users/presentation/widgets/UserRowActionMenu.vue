<template>
  <Teleport to="body">
    <div
      v-if="user && position"
      role="menu"
      class="action-menu-content fixed z-[9999] w-48 overflow-hidden rounded-xl bg-white shadow-lg ring-1 ring-black/5 dark:bg-dark-800 dark:ring-white/10"
      :style="{ top: position.top + 'px', left: position.left + 'px' }"
    >
      <div class="py-1">
        <button
          type="button"
          role="menuitem"
          class="flex w-full items-center gap-2 px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700"
          @click="handleAction('view-api-keys')"
        >
          <Icon name="key" size="sm" class="text-gray-400" :stroke-width="2" />
          {{ t('admin.users.apiKeys') }}
        </button>

        <button
          type="button"
          role="menuitem"
          class="flex w-full items-center gap-2 px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700"
          @click="handleAction('allowed-groups')"
        >
          <Icon name="users" size="sm" class="text-gray-400" :stroke-width="2" />
          {{ t('admin.users.groups') }}
        </button>

        <div class="my-1 border-t border-gray-100 dark:border-dark-700"></div>

        <button
          type="button"
          role="menuitem"
          class="flex w-full items-center gap-2 px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700"
          @click="handleAction('deposit')"
        >
          <Icon name="plus" size="sm" class="text-emerald-500" :stroke-width="2" />
          {{ t('admin.users.deposit') }}
        </button>

        <button
          type="button"
          role="menuitem"
          class="flex w-full items-center gap-2 px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700"
          @click="handleAction('withdraw')"
        >
          <svg class="h-4 w-4 text-amber-500" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M20 12H4" />
          </svg>
          {{ t('admin.users.withdraw') }}
        </button>

        <button
          type="button"
          role="menuitem"
          class="flex w-full items-center gap-2 px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700"
          @click="handleAction('platform-quota')"
        >
          <Icon name="chartBar" size="sm" class="text-gray-400" :stroke-width="2" />
          {{ t('admin.users.platformQuota.menuItem') }}
        </button>

        <button
          type="button"
          role="menuitem"
          class="flex w-full items-center gap-2 px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700"
          @click="handleAction('balance-history')"
        >
          <Icon name="dollar" size="sm" class="text-gray-400" :stroke-width="2" />
          {{ t('admin.users.balanceHistory') }}
        </button>

        <div class="my-1 border-t border-gray-100 dark:border-dark-700"></div>

        <button
          v-if="user.role !== 'admin'"
          type="button"
          role="menuitem"
          class="flex w-full items-center gap-2 px-4 py-2 text-sm text-red-600 hover:bg-red-50 dark:text-red-400 dark:hover:bg-red-900/20"
          @click="handleAction('delete')"
        >
          <Icon name="trash" size="sm" :stroke-width="2" />
          {{ t('common.delete') }}
        </button>
      </div>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import type { AdminUser } from '@/types'

const props = defineProps<{
  user: AdminUser | null
  position: { top: number; left: number } | null
}>()

const emit = defineEmits<{
  close: []
  'view-api-keys': [user: AdminUser]
  'allowed-groups': [user: AdminUser]
  deposit: [user: AdminUser]
  withdraw: [user: AdminUser]
  'platform-quota': [user: AdminUser]
  'balance-history': [user: AdminUser]
  delete: [user: AdminUser]
}>()

const { t } = useI18n()

type MenuAction =
  | 'view-api-keys'
  | 'allowed-groups'
  | 'deposit'
  | 'withdraw'
  | 'platform-quota'
  | 'balance-history'
  | 'delete'

const handleAction = (action: MenuAction) => {
  if (!props.user) return
  if (action === 'view-api-keys') emit('view-api-keys', props.user)
  else if (action === 'allowed-groups') emit('allowed-groups', props.user)
  else if (action === 'deposit') emit('deposit', props.user)
  else if (action === 'withdraw') emit('withdraw', props.user)
  else if (action === 'platform-quota') emit('platform-quota', props.user)
  else if (action === 'balance-history') emit('balance-history', props.user)
  else if (action === 'delete') emit('delete', props.user)
  emit('close')
}
</script>
