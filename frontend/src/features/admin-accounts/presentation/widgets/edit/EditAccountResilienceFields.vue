<template>
  <!-- Resilience & Routing Card (Pool Mode, CPA, Custom Error Codes, Header Override) -->
  <AccountSectionCard
    v-if="showResilienceCard"
    icon="layers"
    :title="t('admin.accounts.providerSetup.resilienceRoutingGroup')"
  >
    <!-- Pool Mode (API Key & Bedrock) -->
    <div v-if="account.type === 'apikey' || account.type === 'bedrock'" class="space-y-3">
      <div class="flex items-center justify-between gap-4">
        <div class="min-w-0">
          <label class="input-label mb-0">{{ t('admin.accounts.poolMode') }}</label>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.accounts.poolModeHint') }}
          </p>
        </div>
        <Toggle v-model="poolModeEnabled" :aria-label="t('admin.accounts.poolMode')" />
      </div>
      <div v-if="poolModeEnabled" class="space-y-3 rounded-lg border border-gray-200 bg-gray-50/50 p-3.5 dark:border-dark-600 dark:bg-dark-900/30">
        <div class="rounded-lg bg-blue-50 p-3 dark:bg-blue-900/20">
          <p class="text-xs text-blue-700 dark:text-blue-400">
            <Icon name="exclamationCircle" size="sm" class="mr-1 inline" :stroke-width="2" />
            {{ t('admin.accounts.poolModeInfo') }}
          </p>
        </div>
        <div class="grid gap-3 sm:grid-cols-2">
          <div>
            <label class="input-label">{{ t('admin.accounts.poolModeRetryCount') }}</label>
            <input
              v-model.number="poolModeRetryCount"
              type="number"
              min="0"
              :max="MAX_POOL_MODE_RETRY_COUNT"
              step="1"
              class="input"
            />
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.accounts.poolModeRetryCountHint', { default: DEFAULT_POOL_MODE_RETRY_COUNT, max: MAX_POOL_MODE_RETRY_COUNT }) }}
            </p>
          </div>
          <div>
            <label class="input-label">{{ t('admin.accounts.poolModeRetryStatusCodes') }}</label>
            <input
              v-model="poolModeRetryStatusCodesInput"
              type="text"
              class="input"
              :placeholder="DEFAULT_POOL_MODE_RETRY_STATUS_CODES.join(', ')"
            />
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.accounts.poolModeRetryStatusCodesHint', { default: DEFAULT_POOL_MODE_RETRY_STATUS_CODES.join(', ') }) }}
            </p>
          </div>
        </div>
      </div>
    </div>

    <!-- CPA Concurrency Sync (API Key) -->
    <EditAccountCPAFields v-if="account.type === 'apikey'" :context="context" />

    <!-- Custom Error Codes (API Key) -->
    <div
      v-if="account.type === 'apikey'"
      class="space-y-3 border-t border-gray-100 pt-4 dark:border-dark-700"
    >
      <div class="flex items-center justify-between gap-4">
        <div class="min-w-0">
          <label class="input-label mb-0">{{ t('admin.accounts.customErrorCodes') }}</label>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.accounts.customErrorCodesHint') }}
          </p>
        </div>
        <Toggle v-model="customErrorCodesEnabled" :aria-label="t('admin.accounts.customErrorCodes')" />
      </div>

      <div v-if="customErrorCodesEnabled" class="space-y-3">
        <div class="rounded-lg bg-amber-50 p-3 dark:bg-amber-900/20">
          <p class="text-xs text-amber-700 dark:text-amber-400">
            <Icon name="exclamationTriangle" size="sm" class="mr-1 inline" :stroke-width="2" />
            {{ t('admin.accounts.customErrorCodesWarning') }}
          </p>
        </div>
        <div class="flex flex-wrap gap-2">
          <button
            v-for="code in commonErrorCodes"
            :key="code.value"
            type="button"
            @click="toggleErrorCode(code.value)"
            :class="[
              'rounded-lg px-3 py-1.5 text-sm font-medium transition-colors',
              selectedErrorCodes.includes(code.value)
                ? 'bg-red-100 text-red-700 ring-1 ring-red-500 dark:bg-red-900/30 dark:text-red-400'
                : 'bg-gray-100 text-gray-600 hover:bg-gray-200 dark:bg-dark-600 dark:text-gray-400 dark:hover:bg-dark-500'
            ]"
          >
            {{ code.value }} {{ code.label }}
          </button>
        </div>
        <div class="flex items-center gap-2">
          <input
            v-model.number="customErrorCodeInput"
            type="number"
            min="100"
            max="599"
            class="input flex-1"
            :placeholder="t('admin.accounts.enterErrorCode')"
            @keyup.enter="addCustomErrorCode"
          />
          <button type="button" @click="addCustomErrorCode" class="btn btn-secondary px-3">
            <Icon name="plus" size="sm" />
          </button>
        </div>
        <div class="flex flex-wrap gap-1.5">
          <span
            v-for="code in sortedErrorCodes"
            :key="code"
            class="inline-flex items-center gap-1 rounded-full bg-red-100 px-2.5 py-0.5 text-sm font-medium text-red-700 dark:bg-red-900/30 dark:text-red-400"
          >
            {{ code }}
            <button type="button" @click="removeErrorCode(code)" class="hover:text-red-900 dark:hover:text-red-300">
              <Icon name="x" size="sm" :stroke-width="2" />
            </button>
          </span>
          <span v-if="selectedErrorCodes.length === 0" class="text-xs text-gray-400">
            {{ t('admin.accounts.noneSelectedUsesDefault') }}
          </span>
        </div>
      </div>
    </div>

    <!-- Header Override -->
    <div
      v-if="headerOverrideCapable"
      class="space-y-3"
      :class="(account.type === 'apikey' || account.type === 'bedrock') ? 'border-t border-gray-100 pt-4 dark:border-dark-700' : ''"
    >
      <div class="flex items-center justify-between gap-4">
        <div class="min-w-0">
          <label class="input-label mb-0">{{ t('admin.accounts.headerOverride.title') }}</label>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.accounts.headerOverride.hint') }}
          </p>
        </div>
        <Toggle v-model="headerOverrideEnabled" :aria-label="t('admin.accounts.headerOverride.title')" />
      </div>

      <div v-if="headerOverrideEnabled" class="space-y-3">
        <div class="rounded-lg bg-blue-50 p-3 dark:bg-blue-900/20">
          <p class="text-xs text-blue-700 dark:text-blue-400">
            <Icon name="exclamationCircle" size="sm" class="mr-1 inline" :stroke-width="2" />
            {{ t('admin.accounts.headerOverride.info') }}
          </p>
        </div>
        <HeaderOverrideEditor
          :rows="headerOverrideRows"
          :allow-variables="account.type === 'apikey'"
          @update:rows="headerOverrideRows = $event"
        />
      </div>
    </div>
  </AccountSectionCard>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import Toggle from '@/common/widgets/forms/Toggle.vue'
import AccountSectionCard from '../AccountSectionCard.vue'
import HeaderOverrideEditor from '../HeaderOverrideEditor.vue'
import EditAccountCPAFields from './EditAccountCPAFields.vue'
import type { EditAccountCredentialContext } from '../../accountEditorContext'

const props = defineProps<{ context: EditAccountCredentialContext }>()
const {
  DEFAULT_POOL_MODE_RETRY_COUNT, DEFAULT_POOL_MODE_RETRY_STATUS_CODES, MAX_POOL_MODE_RETRY_COUNT,
  account, addCustomErrorCode, commonErrorCodes, customErrorCodeInput, customErrorCodesEnabled,
  headerOverrideCapable, headerOverrideEnabled, headerOverrideRows, poolModeEnabled,
  poolModeRetryCount, poolModeRetryStatusCodesInput, removeErrorCode, selectedErrorCodes,
  t, toggleErrorCode,
} = props.context

const showResilienceCard = computed(() =>
  account.value.type === 'apikey' ||
  account.value.type === 'bedrock' ||
  headerOverrideCapable.value
)

const sortedErrorCodes = computed(() => [...selectedErrorCodes.value].sort((a, b) => a - b))
</script>
