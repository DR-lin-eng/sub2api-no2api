<template>
  <div role="radiogroup" :aria-label="ariaLabel" class="grid grid-cols-1 gap-2" :class="columnsClass">
    <button
      v-for="option in options"
      :key="option.value"
      type="button"
      role="radio"
      :aria-checked="modelValue === option.value"
      class="rounded-lg border p-3 text-left transition-colors focus:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40"
      :class="modelValue === option.value
        ? 'border-primary-300 bg-primary-50 text-primary-900 shadow-sm dark:border-primary-700 dark:bg-primary-900/20 dark:text-primary-100'
        : 'border-gray-100 hover:bg-gray-50 dark:border-dark-700 dark:hover:bg-dark-700/60'"
      @click="emit('update:modelValue', option.value)"
    >
      <div class="flex items-center justify-between gap-2">
        <span class="text-sm font-semibold">{{ option.label }}</span>
        <span
          class="flex h-4 w-4 flex-shrink-0 items-center justify-center rounded-full border"
          :class="modelValue === option.value
            ? 'border-primary-500 bg-primary-500 text-white'
            : 'border-gray-300 text-transparent dark:border-dark-500'"
        >
          <Icon name="check" size="xs" :stroke-width="2" />
        </span>
      </div>
      <p class="mt-1 text-xs leading-5 text-gray-500 dark:text-gray-400">{{ option.description }}</p>
    </button>
  </div>
</template>

<script setup lang="ts">
import Icon from '@/common/widgets/icons/Icon.vue'

export interface OptionCardItem {
  value: string
  label: string
  description: string
}

withDefaults(
  defineProps<{
    modelValue: string
    options: OptionCardItem[]
    columnsClass?: string
    ariaLabel?: string
  }>(),
  {
    columnsClass: 'md:grid-cols-3',
    ariaLabel: undefined,
  },
)

const emit = defineEmits<{
  (e: 'update:modelValue', value: string): void
}>()
</script>
