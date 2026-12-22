<template>
  <BaseDialog :show="show" :title="t('admin.accounts.createAccount')" width="drawer"
    :close-label="t('common.close')" @close="close">
    <template #after-title>
      <div v-if="selected && !picking" class="ml-3 flex min-w-0 flex-1 flex-wrap items-center gap-2">
        <span
          :class="[
            'inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs font-semibold',
            platformBadgeClass(selected)
          ]"
        >
          <PlatformIcon :platform="selected" size="xs" />
          <span>{{ editor?.mediaProtocol === 'ark' ? 'Seedance' : modelProviderLabel(t, selected) }}</span>
        </span>
        <button
          v-if="editor?.step === 1"
          type="button"
          :disabled="editor.submitting"
          data-tour="account-change-provider"
          class="inline-flex items-center gap-1.5 rounded-full border border-gray-200 bg-white px-2.5 py-1 text-xs font-medium text-gray-600 transition-colors hover:border-primary-400 hover:bg-primary-50/60 hover:text-primary-700 disabled:cursor-not-allowed disabled:opacity-50 dark:border-dark-600 dark:bg-dark-700/80 dark:text-gray-300 dark:hover:border-primary-500 dark:hover:bg-primary-900/20 dark:hover:text-primary-300"
          @click="picking = true"
        >
          <Icon name="arrowLeft" size="xs" />
          <span>{{ t('admin.accounts.providerSetup.change') }}</span>
        </button>
      </div>
      <div v-else-if="selected && picking" class="ml-3 hidden min-w-0 flex-1 items-center gap-2 sm:flex">
        <span class="text-xs text-gray-400 dark:text-dark-400">/</span>
        <span class="inline-flex items-center gap-1.5 text-xs font-medium text-gray-500 dark:text-gray-400">
          {{ t('admin.accounts.providerSetup.change') }}
        </span>
      </div>
    </template>
    <ModelProviderPicker v-if="picking" grid-tour="account-form-platform"
      :hint="selected ? t('admin.accounts.providerSetup.switchHint') : t('admin.accounts.providerSetup.chooseHint')"
      :current="selected" :presets="presets" :current-preset="preset" @select="choose" />
    <div v-if="show && selected" v-show="!picking" :inert="picking">
      <CreateAccountDialog ref="editor" :key="preset?.id ?? selected" :show="!picking" :platform="selected"
        :seedance="preset?.id === 'seedance'" :groups="groups" :proxies="proxies"
        @created="emit('created')" @close="emit('close')" />
    </div>
    <template #footer>
      <div v-if="picking" class="flex w-full items-center justify-end gap-3">
        <button type="button" class="btn btn-secondary" @click="close">
          {{ selected ? t('admin.accounts.providerSetup.back') : t('common.cancel') }}
        </button>
      </div>
      <CreateAccountDialogFooter v-else-if="editor" :context="editor.footer" />
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { modelProviderLabel, type ModelProviderPreset } from '@/core/constants/modelProviders'
import { platformBadgeClass } from '@/core/utils/platformColors'
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/common/widgets/feedback/BaseDialog.vue'
import ModelProviderPicker from '@/common/widgets/forms/ModelProviderPicker.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import PlatformIcon from '@/common/widgets/icons/PlatformIcon.vue'
import type { AccountPlatform, AdminGroup, Proxy } from '@/types'
import CreateAccountDialog from './CreateAccountDialog.vue'
import CreateAccountDialogFooter from './create/CreateAccountDialogFooter.vue'

const props = defineProps<{ show: boolean; proxies: Proxy[]; groups: AdminGroup[] }>()
const emit = defineEmits<{ close: []; created: [] }>()
const { t } = useI18n()
const selected = ref<AccountPlatform | null>(null)
const preset = ref<ModelProviderPreset>()
const presets = computed<ModelProviderPreset[]>(() => [{
  id: 'seedance', platform: 'multimodal', label: 'Seedance', category: 'vendors',
  description: t('admin.accounts.multimodal.seedanceDescription'),
}])
const picking = ref(true)
const editor = ref<InstanceType<typeof CreateAccountDialog> | null>(null)

watch(() => props.show, show => {
  if (!show) {
    selected.value = null
    preset.value = undefined
    picking.value = true
  }
})

function choose(platform: AccountPlatform, selectedPreset?: ModelProviderPreset) {
  selected.value = platform
  preset.value = selectedPreset
  picking.value = false
  nextTick(() => document.getElementById('create-account-name')?.focus({ preventScroll: true }))
}

function close() {
  if (picking.value && selected.value) choose(selected.value, preset.value)
  else if (editor.value) editor.value.close()
  else emit('close')
}
</script>
