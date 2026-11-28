<template>
  <section class="min-w-0 rounded-xl border border-gray-200 bg-white dark:border-dark-600 dark:bg-dark-800/70">
    <header
      v-if="title || $slots.header"
      class="flex items-center justify-between gap-3 border-b border-gray-100 px-4 py-3 dark:border-dark-700 sm:px-5"
    >
      <div class="flex min-w-0 items-center gap-2.5">
        <span
          v-if="icon"
          class="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-primary-50 text-primary-600 dark:bg-primary-900/30 dark:text-primary-400"
        >
          <Icon :name="icon" size="sm" />
        </span>
        <div class="min-w-0">
          <h4 class="text-sm font-semibold text-gray-900 dark:text-white">{{ title }}</h4>
          <p v-if="subtitle" class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">{{ subtitle }}</p>
        </div>
      </div>
      <slot name="header" />
    </header>
    <div class="space-y-4 p-4 sm:p-5">
      <slot />
    </div>
  </section>
</template>

<script setup lang="ts">
import Icon from '@/common/widgets/icons/Icon.vue'
import type { IconName } from '@/common/widgets/icons/iconPaths'

defineProps<{
  title?: string
  subtitle?: string
  icon?: IconName
}>()
</script>
