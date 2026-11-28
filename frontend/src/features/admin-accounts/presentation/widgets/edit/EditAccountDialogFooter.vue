<template>
  <div class="flex w-full flex-wrap items-center justify-between gap-3">
    <div class="hidden flex-wrap items-center gap-2 text-xs text-gray-500 dark:text-gray-400 sm:flex">
      <span
        v-if="!isSimpleMode"
        class="inline-flex items-center gap-1 rounded-full bg-gray-100 px-2.5 py-1 font-medium text-gray-600 dark:bg-dark-700 dark:text-gray-300"
      >
        <Icon name="folder" size="xs" />
        {{
          groupCount > 0
            ? t('admin.accounts.providerSetup.footerGroupsSelected', { count: groupCount })
            : t('admin.accounts.providerSetup.footerNoGroup')
        }}
      </span>
      <span
        v-if="!isSparkShadow"
        class="inline-flex items-center gap-1 rounded-full bg-gray-100 px-2.5 py-1 font-medium text-gray-600 dark:bg-dark-700 dark:text-gray-300"
      >
        <Icon name="globe" size="xs" />
        {{ selectedProxyName || t('admin.accounts.providerSetup.footerDirectProxy') }}
      </span>
      <span class="inline-flex items-center gap-1 rounded-full bg-gray-100 px-2.5 py-1 font-medium text-gray-600 dark:bg-dark-700 dark:text-gray-300">
        <Icon name="bolt" size="xs" />
        {{ t('admin.accounts.providerSetup.footerConcurrency', { count: concurrency }) }}
      </span>
    </div>
    <div class="ml-auto flex items-center justify-end gap-3">
      <button @click="emit('close')" type="button" class="btn btn-secondary">
        {{ t('common.cancel') }}
      </button>
      <button
        type="submit"
        form="edit-account-form"
        :disabled="submitting"
        class="btn btn-primary"
        data-tour="account-form-submit"
      >
        <LoadingSpinner v-if="submitting" size="sm" color="white" />
        {{ submitting ? t('admin.accounts.updating') : t('common.update') }}
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import LoadingSpinner from '@/common/widgets/feedback/LoadingSpinner.vue'
import type { Proxy } from '@/types'

const props = defineProps<{
  submitting: boolean
  isSimpleMode: boolean
  isSparkShadow: boolean
  groupCount: number
  proxyId: number | null
  proxies: Proxy[]
  concurrency: number
}>()

const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()

const selectedProxyName = computed(() => {
  if (props.proxyId == null) return ''
  return props.proxies.find(p => p.id === props.proxyId)?.name || ''
})
</script>
