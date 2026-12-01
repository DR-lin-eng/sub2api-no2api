<template>
  <div>
    <label class="input-label">{{ t('admin.riskControl.engine') }}</label>
    <Select v-model="model" :options="options" data-testid="moderation-engine" />
    <p class="mt-2 text-xs leading-5 text-gray-500 dark:text-gray-400">{{ t('admin.riskControl.engineHint') }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Select from '@/common/widgets/forms/Select.vue'
import type { ModerationEngine } from '@/features/admin-risk-control/data/datasources/adminRiskControlDatasource'

const model = defineModel<ModerationEngine>({ required: true })
const { t } = useI18n()
const options = computed(() => [
  { value: 'openai', label: t('admin.riskControl.engineOpenAI') },
  { value: 'typesafe', label: t('admin.riskControl.engineTypeSafe') },
])
</script>
