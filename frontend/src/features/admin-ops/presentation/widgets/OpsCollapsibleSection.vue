<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import type { IconName } from '@/common/widgets/icons/iconPaths'

interface Props {
  id: string
  title: string
  description?: string
  icon: IconName
  modelValue: boolean
  /** Highlight core sections like Error Trend */
  accent?: 'default' | 'rose'
}

const props = withDefaults(defineProps<Props>(), {
  description: '',
  accent: 'default',
})

const emit = defineEmits<{
  (e: 'update:modelValue', value: boolean): void
}>()

const { t } = useI18n()

const toggle = () => emit('update:modelValue', !props.modelValue)
</script>

<template>
  <section :id="props.id" class="scroll-mt-32 space-y-3">
    <button
      type="button"
      class="flex w-full items-center justify-between gap-3 rounded-2xl border border-gray-200/80 bg-white px-4 py-3 text-left shadow-sm transition-colors hover:border-gray-300 dark:border-dark-700 dark:bg-dark-800 dark:hover:border-dark-600"
      :aria-expanded="modelValue"
      @click="toggle"
    >
      <div class="flex min-w-0 items-center gap-3">
        <span
          class="flex h-8 w-8 shrink-0 items-center justify-center rounded-xl"
          :class="accent === 'rose'
            ? 'bg-rose-50 text-rose-600 dark:bg-rose-900/30 dark:text-rose-400'
            : 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300'"
        >
          <Icon :name="icon" size="sm" />
        </span>
        <div class="min-w-0">
          <div class="flex items-center gap-2">
            <h2 class="truncate text-sm font-bold text-gray-900 dark:text-white">{{ title }}</h2>
            <slot name="badge" />
          </div>
          <p v-if="description" class="mt-0.5 truncate text-xs text-gray-500 dark:text-gray-400">
            {{ description }}
          </p>
        </div>
      </div>

      <span class="inline-flex shrink-0 items-center gap-1 rounded-lg bg-gray-100 px-2.5 py-1 text-xs font-medium text-gray-600 dark:bg-dark-700 dark:text-gray-300">
        <span>{{ modelValue ? t('admin.ops.sections.collapse') : t('admin.ops.sections.expand') }}</span>
        <Icon
          name="chevronDown"
          size="xs"
          class="transition-transform duration-150"
          :class="modelValue ? 'rotate-180' : ''"
        />
      </span>
    </button>

    <div v-if="modelValue">
      <slot />
    </div>
  </section>
</template>
