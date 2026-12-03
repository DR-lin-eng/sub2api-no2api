<template>
  <div class="relative" ref="containerRef">
    <button
      type="button"
      class="btn btn-secondary px-2 md:px-3"
      :title="t('admin.accounts.autoRefresh')"
      @click="$emit('toggle')"
    >
      <Icon name="refresh" size="sm" :class="[enabled ? 'animate-spin' : '']" />
      <span class="hidden md:inline">
        {{
          enabled
            ? t('admin.accounts.autoRefreshCountdown', { seconds: countdown })
            : t('admin.accounts.autoRefresh')
        }}
      </span>
    </button>
    <div
      v-if="show"
      class="absolute right-0 z-50 mt-2 w-56 origin-top-right rounded-lg border border-gray-200 bg-white shadow-lg dark:border-dark-700 dark:bg-dark-800"
    >
      <div class="p-2">
        <button
          type="button"
          class="flex w-full items-center justify-between rounded-md px-3 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-200 dark:hover:bg-dark-700"
          @click="$emit('update:enabled', !enabled)"
        >
          <span>{{ t('admin.accounts.enableAutoRefresh') }}</span>
          <Icon v-if="enabled" name="check" size="sm" class="text-primary-500" />
        </button>
        <div class="my-1 border-t border-gray-100 dark:border-dark-700"></div>
        <button
          v-for="sec in intervals"
          :key="sec"
          type="button"
          class="flex w-full items-center justify-between rounded-md px-3 py-2 text-sm text-gray-700 hover:bg-gray-100 dark:text-gray-200 dark:hover:bg-dark-700"
          @click="$emit('update:interval', sec)"
        >
          <span>{{ intervalLabel(sec) }}</span>
          <Icon v-if="intervalSeconds === sec" name="check" size="sm" class="text-primary-500" />
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'

defineProps<{
  show: boolean
  enabled: boolean
  countdown: number
  intervals: readonly (5 | 10 | 15 | 30)[]
  intervalSeconds: 5 | 10 | 15 | 30
  intervalLabel: (seconds: number) => string
}>()

defineEmits<{
  toggle: []
  'update:enabled': [enabled: boolean]
  'update:interval': [seconds: 5 | 10 | 15 | 30]
}>()

const { t } = useI18n()
const containerRef = ref<HTMLElement | null>(null)
defineExpose({ containerRef })
</script>
