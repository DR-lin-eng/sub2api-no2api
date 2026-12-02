<template>
  <div class="border-t border-gray-200 pt-4 dark:border-dark-600">
    <div class="mb-3 flex items-center justify-between gap-4">
      <div class="flex-1">
        <label
          id="bulk-edit-upstream-request-id-header-label"
          class="input-label mb-0"
          for="bulk-edit-upstream-request-id-header-enabled"
        >
          {{ t('admin.accounts.upstreamRequestIdHeader.title') }}
        </label>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          {{ t('admin.accounts.upstreamRequestIdHeader.hint') }}
        </p>
      </div>
      <input
        id="bulk-edit-upstream-request-id-header-enabled"
        v-model="enableUpdate"
        type="checkbox"
        aria-controls="bulk-edit-upstream-request-id-header-body"
        class="rounded border-gray-300 text-primary-600 focus:ring-primary-500"
      />
    </div>
    <div
      id="bulk-edit-upstream-request-id-header-body"
      :class="!enableUpdate && 'pointer-events-none opacity-50'"
    >
      <input
        id="bulk-edit-upstream-request-id-header"
        v-model="headerName"
        type="text"
        maxlength="64"
        :disabled="!enableUpdate"
        data-testid="bulk-edit-upstream-request-id-header-input"
        class="input font-mono"
        :class="[
          !enableUpdate && 'cursor-not-allowed',
          enableUpdate && isInvalid && 'border-red-500 focus:border-red-500 focus:ring-red-500 dark:border-red-500'
        ]"
        :placeholder="t('admin.accounts.upstreamRequestIdHeader.placeholder')"
        aria-labelledby="bulk-edit-upstream-request-id-header-label"
      />
      <p
        v-if="enableUpdate && isInvalid"
        role="alert"
        class="mt-1 text-xs text-red-600 dark:text-red-400"
      >
        {{ t('admin.accounts.upstreamRequestIdHeader.invalid') }}
      </p>
      <p v-else class="input-hint">
        {{ t('admin.accounts.upstreamRequestIdHeader.bulkHint') }}
      </p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { isValidUpstreamRequestIDHeader } from '../credentialsBuilder'

const { t } = useI18n()

const enableUpdate = defineModel<boolean>('enableUpdate', { required: true })
const headerName = defineModel<string>('headerName', { required: true })

const isInvalid = computed(() => !isValidUpstreamRequestIDHeader(headerName.value))
</script>
