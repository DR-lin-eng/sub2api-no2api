<template>
  <div v-if="hasAnyGroups || user.restrict_public_groups" class="flex flex-col gap-1">
    <span
      v-if="user.restrict_public_groups"
      data-test="restricted-public-groups-badge"
      :title="t('admin.users.restrictPublicGroupsHint')"
      class="inline-flex items-center gap-1 self-start rounded-full border border-amber-200 bg-amber-50 px-2 py-0.5 text-[11px] font-medium text-amber-700 dark:border-amber-500/30 dark:bg-amber-500/10 dark:text-amber-300"
    >
      <Icon name="lock" size="xs" class="h-3 w-3" />
      <span>{{ t('common.restricted') }}</span>
    </span>

    <span
      v-if="groups.exclusive.length > 0"
      class="user-groups-dropdown group/ex relative inline-flex cursor-pointer items-center gap-1 whitespace-nowrap text-xs"
    >
      <button
        type="button"
        class="inline-flex items-center gap-1 whitespace-nowrap text-xs"
        :aria-expanded="expanded"
        aria-haspopup="menu"
        @click.stop="emit('toggle-expand', user.id)"
      >
        <Icon name="shield" size="xs" class="h-3.5 w-3.5 text-purple-500 dark:text-purple-400" />
        <span class="font-medium text-purple-600 dark:text-purple-400">{{ groups.exclusive.length }}</span>
        <span class="text-gray-500 dark:text-dark-400">{{ t('admin.users.exclusiveLabel') }}</span>
      </button>

      <div
        v-if="!expanded"
        class="pointer-events-none absolute left-0 top-full z-50 mt-1.5 rounded bg-gray-900 px-2.5 py-1.5 text-xs text-white opacity-0 shadow-lg transition-opacity duration-75 group-hover/ex:opacity-100 dark:bg-dark-600"
      >
        <div class="absolute bottom-full left-4 border-4 border-transparent border-b-gray-900 dark:border-b-dark-600"></div>
        <div class="flex flex-col gap-0.5 whitespace-nowrap">
          <span v-for="g in groups.exclusive" :key="g.id">{{ g.name }}</span>
        </div>
      </div>

      <div
        v-if="expanded"
        role="menu"
        class="absolute left-0 top-full z-50 mt-1.5 min-w-[160px] overflow-hidden rounded-lg border border-gray-200 bg-white py-1 text-xs shadow-xl dark:border-dark-600 dark:bg-dark-700"
      >
        <div class="border-b border-gray-100 px-3 py-1.5 text-[10px] font-medium uppercase tracking-wider text-gray-400 dark:border-dark-600 dark:text-dark-400">
          {{ t('admin.users.clickToReplace') }}
        </div>
        <button
          v-for="g in groups.exclusive"
          :key="g.id"
          type="button"
          role="menuitem"
          class="flex w-full cursor-pointer items-center gap-2 px-3 py-2 text-left text-gray-700 transition-colors hover:bg-primary-50 hover:text-primary-600 dark:text-dark-200 dark:hover:bg-primary-900/30 dark:hover:text-primary-400"
          @click.stop="emit('replace-group', user, g)"
        >
          <Icon name="swap" size="xs" class="h-3.5 w-3.5 flex-shrink-0 opacity-50" />
          <span class="flex-1">{{ g.name }}</span>
        </button>
      </div>
    </span>

    <span
      v-if="groups.publicGroups.length > 0"
      class="group/pub relative inline-flex cursor-default items-center gap-1 whitespace-nowrap text-xs"
    >
      <Icon name="globe" size="xs" class="h-3.5 w-3.5 text-gray-400 dark:text-dark-500" />
      <span class="font-medium text-gray-600 dark:text-dark-300">{{ groups.publicGroups.length }}</span>
      <span class="text-gray-400 dark:text-dark-500">{{ t('admin.users.publicLabel') }}</span>
      <div class="pointer-events-none absolute left-0 top-full z-50 mt-1.5 rounded bg-gray-900 px-2.5 py-1.5 text-xs text-white opacity-0 shadow-lg transition-opacity duration-75 group-hover/pub:opacity-100 dark:bg-dark-600">
        <div class="absolute bottom-full left-4 border-4 border-transparent border-b-gray-900 dark:border-b-dark-600"></div>
        <div class="flex flex-col gap-0.5 whitespace-nowrap">
          <span v-for="g in groups.publicGroups" :key="g.id">{{ g.name }}</span>
        </div>
      </div>
    </span>

    <span
      v-if="!user.restrict_public_groups && groups.exclusive.length === 0 && groups.publicGroups.length === 0"
      class="text-xs text-gray-400 dark:text-dark-500"
    >-</span>
  </div>
  <span v-else class="text-xs text-gray-400 dark:text-dark-500">-</span>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import type { AdminGroup, AdminUser } from '@/types'

export interface ResolvedUserGroups {
  exclusive: AdminGroup[]
  publicGroups: AdminGroup[]
}

defineProps<{
  user: AdminUser
  groups: ResolvedUserGroups
  hasAnyGroups: boolean
  expanded: boolean
}>()

const emit = defineEmits<{
  'toggle-expand': [userId: number]
  'replace-group': [user: AdminUser, group: { id: number; name: string }]
}>()

const { t } = useI18n()
</script>
