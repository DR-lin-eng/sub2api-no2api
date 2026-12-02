<template>
  <div v-if="rows.length > 0" class="space-y-2">
    <div
      v-for="(row, index) in rows"
      :key="getHeaderOverrideRowKey(row)"
      class="flex items-center gap-2"
    >
      <input
        v-model="row.name"
        type="text"
        class="input flex-1"
        :placeholder="t('admin.accounts.headerOverride.namePlaceholder')"
      />
      <input
        v-model="row.value"
        type="text"
        class="input flex-1"
        :placeholder="t('admin.accounts.headerOverride.valuePlaceholder')"
      />
      <button
        type="button"
        class="rounded-lg p-2 text-red-500 transition-colors hover:bg-red-50 hover:text-red-600 dark:hover:bg-red-900/20"
        :aria-label="t('common.delete')"
        @click="removeRow(index)"
      >
        <Icon name="trash" size="sm" />
      </button>
    </div>
  </div>

  <button
    type="button"
    class="w-full rounded-lg border-2 border-dashed border-gray-300 px-4 py-2 text-sm text-gray-600 transition-colors hover:border-gray-400 hover:text-gray-700 dark:border-dark-500 dark:text-gray-400 dark:hover:border-dark-400 dark:hover:text-gray-300"
    @click="addRow"
  >
    <Icon name="plus" size="sm" class="mr-1 inline" />
    {{ t('admin.accounts.headerOverride.addRow') }}
  </button>

  <div class="flex flex-wrap gap-2">
    <HeaderOverrideJsonTools :rows="rows" @update:rows="emit('update:rows', $event)" />
  </div>

  <p class="text-xs text-gray-500 dark:text-gray-400">
    {{ t('admin.accounts.headerOverride.emptyValueHint') }}
  </p>
  <p
    v-if="allowVariables"
    class="flex flex-wrap items-center gap-1 text-xs text-gray-500 dark:text-gray-400"
    data-testid="header-override-variables"
  >
    <span>{{ t('admin.accounts.headerOverride.variablesHint') }}</span>
    <button
      v-for="name in HEADER_OVERRIDE_VARIABLES"
      :key="name"
      type="button"
      class="inline-flex items-center rounded bg-gray-100 px-1.5 py-0.5 font-mono text-[11px] text-gray-700 transition-colors hover:bg-gray-200 dark:bg-dark-700 dark:text-gray-200 dark:hover:bg-dark-600"
      :title="`${t('common.copy')} ${headerOverrideVariableToken(name)}`"
      @click="copyVariable(name)"
    >
      <code>{{ headerOverrideVariableToken(name) }}</code>
    </button>
  </p>
  <p
    v-else
    class="text-xs text-gray-500 dark:text-gray-400"
    data-testid="header-override-variables-disabled"
  >
    {{ t('admin.accounts.headerOverride.variablesDisabledHint') }}
  </p>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useClipboard } from '@/common/composables/useClipboard'
import Icon from '@/common/widgets/icons/Icon.vue'
import { createStableObjectKeyResolver } from '@/core/utils/stableObjectKey'
import HeaderOverrideJsonTools from './HeaderOverrideJsonTools.vue'
import {
  HEADER_OVERRIDE_VARIABLES,
  headerOverrideVariableToken,
  type HeaderOverrideRow
} from '../credentialsBuilder'

const props = withDefaults(
  defineProps<{
    rows: HeaderOverrideRow[]
    allowVariables?: boolean
  }>(),
  { allowVariables: true }
)

const emit = defineEmits<{
  (e: 'update:rows', rows: HeaderOverrideRow[]): void
}>()

const { t } = useI18n()
const { copyToClipboard } = useClipboard()

const getHeaderOverrideRowKey = createStableObjectKeyResolver<HeaderOverrideRow>(
  'header-override-row'
)

const addRow = () => {
  emit('update:rows', [...props.rows, { name: '', value: '' }])
}

const removeRow = (index: number) => {
  emit('update:rows', props.rows.filter((_, i) => i !== index))
}

const copyVariable = async (name: string) => {
  const token = headerOverrideVariableToken(name)
  await copyToClipboard(token, t('admin.accounts.headerOverride.variableCopied', { token }))
}
</script>
