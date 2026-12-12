<template>
  <div class="border-t border-gray-200 pt-4 dark:border-dark-600">
    <label for="bulk-edit-tier-override" class="input-label mb-1">
      {{ t('admin.accounts.openai.ignoreDefaultServiceTierDowngrade') }}
    </label>
    <p class="mb-3 text-xs text-gray-500 dark:text-gray-400">
      {{ t('admin.accounts.openai.ignoreDefaultServiceTierDowngradeDesc') }}
    </p>
    <select id="bulk-edit-tier-override" v-model="mode" class="input">
      <option :value="null">{{ t('admin.accounts.bulkEdit.serviceTierUnchanged') }}</option>
      <option :value="true" :disabled="baseUrl !== undefined && !isCustomOpenAIBaseUrl(baseUrl)">
        {{ t('admin.accounts.bulkEdit.serviceTierEnable') }}
      </option>
      <option :value="false">{{ t('admin.accounts.bulkEdit.serviceTierDisable') }}</option>
    </select>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { isCustomOpenAIBaseUrl } from '../openAIServiceTierBilling'

defineProps<{ baseUrl?: string }>()
const { t } = useI18n()
const mode = defineModel<boolean | null>({ required: true })
</script>
