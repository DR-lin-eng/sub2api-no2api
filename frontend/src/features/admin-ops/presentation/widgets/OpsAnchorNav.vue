<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import type { IconName } from '@/common/widgets/icons/iconPaths'

export interface OpsAnchorItem {
  id: string
  label: string
  icon: IconName
  collapsible?: boolean
  expanded?: boolean
}

interface Props {
  items: OpsAnchorItem[]
  activeId: string
  allSecondaryExpanded: boolean
}

defineProps<Props>()

const emit = defineEmits<{
  (e: 'navigate', id: string): void
  (e: 'expandAll'): void
  (e: 'focusCore'): void
}>()

const { t } = useI18n()
</script>

<template>
  <nav
    aria-label="Ops sections"
    class="sticky top-[72px] z-20 rounded-2xl border border-gray-200/80 bg-white/95 px-3 py-2 shadow-sm backdrop-blur-md dark:border-dark-700/80 dark:bg-dark-800/95"
  >
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="flex flex-wrap items-center gap-1.5">
        <button
          v-for="item in items"
          :key="item.id"
          type="button"
          class="inline-flex items-center gap-1.5 rounded-xl px-2.5 py-1.5 text-xs font-semibold transition-colors"
          :class="activeId === item.id
            ? 'bg-primary-50 text-primary-700 ring-1 ring-inset ring-primary-200 dark:bg-primary-900/30 dark:text-primary-300 dark:ring-primary-700/60'
            : 'text-gray-600 hover:bg-gray-100 hover:text-gray-900 dark:text-gray-300 dark:hover:bg-dark-700 dark:hover:text-white'"
          @click="emit('navigate', item.id)"
        >
          <Icon :name="item.icon" size="xs" />
          <span>{{ item.label }}</span>
          <span
            v-if="item.collapsible"
            class="h-1.5 w-1.5 rounded-full transition-colors"
            :class="item.expanded ? 'bg-emerald-500' : 'bg-gray-300 dark:bg-dark-500'"
            :title="item.expanded ? t('admin.ops.sections.collapse') : t('admin.ops.sections.expand')"
          />
        </button>
      </div>

      <div class="ml-auto flex items-center gap-1.5">
        <button
          v-if="!allSecondaryExpanded"
          type="button"
          class="inline-flex items-center gap-1 rounded-lg px-2.5 py-1 text-xs font-medium text-gray-500 transition-colors hover:bg-gray-100 hover:text-gray-800 dark:text-gray-400 dark:hover:bg-dark-700 dark:hover:text-gray-100"
          @click="emit('expandAll')"
        >
          <Icon name="chevronDown" size="xs" />
          <span>{{ t('admin.ops.sections.expandAll') }}</span>
        </button>
        <button
          v-else
          type="button"
          class="inline-flex items-center gap-1 rounded-lg px-2.5 py-1 text-xs font-medium text-gray-500 transition-colors hover:bg-gray-100 hover:text-gray-800 dark:text-gray-400 dark:hover:bg-dark-700 dark:hover:text-gray-100"
          @click="emit('focusCore')"
        >
          <Icon name="chevronUp" size="xs" />
          <span>{{ t('admin.ops.sections.focusCore') }}</span>
        </button>
      </div>
    </div>
  </nav>
</template>
