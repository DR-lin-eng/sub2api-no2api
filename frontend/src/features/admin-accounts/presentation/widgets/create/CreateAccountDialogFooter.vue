<template>
  <div v-if="step === 1" class="flex w-full flex-wrap items-center justify-between gap-3">
    <div class="hidden flex-wrap items-center gap-2 text-xs text-gray-500 dark:text-gray-400 sm:flex">
      <span
        v-if="!isSimpleMode"
        class="inline-flex items-center gap-1 rounded-full bg-gray-100 px-2.5 py-1 font-medium text-gray-600 dark:bg-dark-700 dark:text-gray-300"
      >
        <Icon name="folder" size="xs" />
        {{
          form.group_ids.length > 0
            ? t('admin.accounts.providerSetup.footerGroupsSelected', { count: form.group_ids.length })
            : t('admin.accounts.providerSetup.footerNoGroup')
        }}
      </span>
      <span class="inline-flex items-center gap-1 rounded-full bg-gray-100 px-2.5 py-1 font-medium text-gray-600 dark:bg-dark-700 dark:text-gray-300">
        <Icon name="globe" size="xs" />
        {{ selectedProxyName || t('admin.accounts.providerSetup.footerDirectProxy') }}
      </span>
      <span class="inline-flex items-center gap-1 rounded-full bg-gray-100 px-2.5 py-1 font-medium text-gray-600 dark:bg-dark-700 dark:text-gray-300">
        <Icon name="bolt" size="xs" />
        {{ t('admin.accounts.providerSetup.footerConcurrency', { count: resolvePositiveIntInput(form.concurrency) }) }}
      </span>
    </div>
    <div class="ml-auto flex items-center justify-end gap-3">
      <button @click="handleClose" type="button" class="btn btn-secondary">
        {{ t('common.cancel') }}
      </button>
      <button
        type="submit"
        form="create-account-form"
        :disabled="submitting"
        class="btn btn-primary"
        data-tour="account-form-submit"
      >
        <svg
          v-if="submitting"
          class="-ml-1 mr-2 h-4 w-4 animate-spin"
          fill="none"
          viewBox="0 0 24 24"
        >
          <circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4" />
          <path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z" />
        </svg>
        {{
          isOAuthFlow
            ? t('common.next')
            : submitting
              ? t('admin.accounts.creating')
              : t('common.create')
        }}
      </button>
    </div>
  </div>
  <div v-else class="flex w-full justify-between gap-3">
    <button type="button" class="btn btn-secondary" @click="goBackToBasicInfo">
      {{ t('common.back') }}
    </button>
    <button
      v-if="isManualInputMethod"
      type="button"
      :disabled="!canExchangeCode"
      class="btn btn-primary"
      @click="handleExchangeCode"
    >
      <svg
        v-if="currentOAuthLoading"
        class="-ml-1 mr-2 h-4 w-4 animate-spin"
        fill="none"
        viewBox="0 0 24 24"
      >
        <circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4" />
        <path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z" />
      </svg>
      {{
        currentOAuthLoading
          ? t('admin.accounts.oauth.verifying')
          : t('admin.accounts.oauth.completeAuth')
      }}
    </button>
  </div>
</template>

<script setup lang="ts">
import { resolvePositiveIntInput } from '@/core/utils/numberInput'
import { computed } from 'vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import type { CreateAccountFooterContext } from '../../accountEditorContext'

const props = defineProps<{ context: CreateAccountFooterContext }>()
const {
  canExchangeCode, currentOAuthLoading, form, goBackToBasicInfo, handleClose,
  handleExchangeCode, isManualInputMethod, isOAuthFlow, isSimpleMode,
  proxies, step, submitting, t,
} = props.context

const selectedProxyName = computed(() => {
  if (form.proxy_id == null) return ''
  return proxies.value.find(p => p.id === form.proxy_id)?.name || ''
})
</script>
