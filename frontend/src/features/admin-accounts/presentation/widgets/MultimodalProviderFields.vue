<template>
  <div class="space-y-1.5">
    <label :for="id" class="input-label">{{ t('admin.accounts.multimodal.provider') }}</label>
    <select :id="id" :value="selected" class="input" data-testid="media-provider" @change="select">
      <option value="relay">{{ t('admin.accounts.multimodal.relay') }}</option>
      <option value="third_party_video">{{ t('admin.accounts.multimodal.thirdPartyVideo') }}</option>
      <option value="volcengine">{{ t('admin.accounts.multimodal.volcengine') }}</option>
      <option value="byteplus">{{ t('admin.accounts.multimodal.byteplus') }}</option>
      <option value="custom">{{ t('admin.accounts.multimodal.custom') }}</option>
    </select>
    <p v-if="protocol === 'third_party_video'" class="input-hint">{{ t('admin.accounts.multimodal.thirdPartyVideoHint') }}</p>
    <p v-if="protocol === 'ark'" class="input-hint">
      {{ t('admin.accounts.multimodal.arkHint') }}
      <a href="/admin/settings?tab=gateway&amp;section=gateway-cny-pricing" target="_blank" rel="noopener noreferrer"
        class="font-medium text-primary-600 hover:underline dark:text-primary-400">
        {{ t('admin.accounts.multimodal.pricingSettings') }}
      </a>
    </p>
  </div>
</template>

<script setup lang="ts">
import { computed, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { getModelsByPlatform } from '../composables/useModelWhitelist'
import {
  SEEDANCE_BYTEPLUS_URL, SEEDANCE_VOLCENGINE_URL, changedMediaOrigin,
  seedanceModels, seedanceRegion, type MediaProtocol,
} from '../seedance'

const props = defineProps<{ hasMappings: boolean }>()
const protocol = defineModel<MediaProtocol>('protocol', { required: true })
const base = defineModel<string>('base', { required: true })
const apiKey = defineModel<string>('apiKey', { required: true })
const models = defineModel<string[]>('models', { required: true })
const id = useId()
const { t } = useI18n()
const selected = computed(() => protocol.value === 'ark' ? seedanceRegion(base.value) : protocol.value)

function select(event: Event) {
  const next = (event.target as HTMLSelectElement).value
  const previousModels = protocol.value === 'ark' ? seedanceModels(base.value)
    : protocol.value === 'third_party_video' ? [] : getModelsByPlatform('multimodal')
  const untouched = !props.hasMappings && previousModels.length === models.value.length &&
    previousModels.every(id => models.value.includes(id))
  const url = next === 'volcengine' ? SEEDANCE_VOLCENGINE_URL
    : next === 'byteplus' ? SEEDANCE_BYTEPLUS_URL
    : seedanceRegion(base.value) === 'custom' ? base.value : ''
  if (changedMediaOrigin(base.value, url)) apiKey.value = ''
  protocol.value = next === 'relay' || next === 'third_party_video' ? next : 'ark'
  base.value = url
  // Replace only a complete preset. Preserve deliberate subsets, aliases,
  // empty unrestricted accounts and manually added model IDs.
  if (untouched) {
    models.value = next === 'third_party_video' ? [] : [...(next === 'relay' ? getModelsByPlatform('multimodal') : seedanceModels(url))]
  }
}
</script>
