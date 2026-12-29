<template>
  <div class="space-y-4">
    <ChannelVideoRules
      v-if="section.videoRules && (['multimodal', 'grok', 'openai'].includes(section.platform) || section.videoRules.length)"
      v-model="section.videoRules"
      :platform="section.platform"
      :group-ids="section.group_ids"
      :models="[...Object.keys(section.model_mapping), ...section.model_pricing.flatMap(entry => entry.models)]"
    />

    <section class="model-panel">
      <div class="mb-1 flex items-center justify-between">
        <label class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('admin.channels.form.modelMapping', 'Model Mapping') }}</label>
        <button type="button" @click="addMappingEntry()" class="text-xs text-primary-600 hover:text-primary-700">
          + {{ t('common.add', 'Add') }}
        </button>
      </div>
      <p class="mb-3 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.channels.form.modelMappingHint') }}</p>
      <div
        v-if="Object.keys(section.model_mapping).length === 0"
        class="rounded-lg border border-dashed border-gray-300 px-3 py-5 text-center text-sm text-gray-500 dark:border-dark-500 dark:text-gray-400"
      >
        {{ t('admin.channels.form.noMappingRules', 'No mapping rules. Click "Add" to create one.') }}
      </div>
      <div v-else class="space-y-1">
        <div
          v-for="(_, srcModel) in section.model_mapping"
          :key="srcModel"
          class="flex items-center gap-2"
        >
          <input
            :value="srcModel"
            type="text"
            class="input min-w-0 flex-1 text-sm"
            :class="platformTextClass(section.platform)"
            :placeholder="t('admin.channels.form.mappingSource', 'Source model')"
            @change="renameMappingKey(srcModel, $event)"
          />
          <span class="text-gray-400 text-xs">→</span>
          <input
            :value="section.model_mapping[srcModel]"
            type="text"
            class="input min-w-0 flex-1 text-sm"
            :class="platformTextClass(section.platform)"
            :placeholder="t('admin.channels.form.mappingTarget', 'Target model')"
            @input="section.model_mapping[srcModel] = ($event.target as HTMLInputElement).value"
          />
          <button
            type="button"
            :aria-label="t('common.delete')"
            @click="delete section.model_mapping[srcModel]"
            class="rounded p-0.5 text-gray-400 hover:text-red-500"
          >
            <Icon name="trash" size="sm" />
          </button>
        </div>
      </div>
    </section>

    <section class="model-panel">
      <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
        <h4 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('admin.channels.form.modelPricing') }} ({{ section.model_pricing.length }})</h4>
        <div class="flex flex-wrap items-center gap-3">
          <button type="button" data-testid="sync-channel-pricing" :disabled="!canPreview"
            class="inline-flex items-center gap-1.5 rounded-lg bg-primary-50 px-3 py-2 text-xs font-semibold text-primary-700 hover:bg-primary-100 disabled:opacity-50 dark:bg-primary-900/30 dark:text-primary-300"
            @click="emit('preview')">
            <Icon name="refresh" size="xs" />{{ t('admin.channels.pricingSync.title') }}
          </button>
          <button
            type="button"
            v-if="channelProviders[section.platform].catalogSync"
            @click="emit('sync')"
            :disabled="syncing"
            class="text-xs text-gray-500 hover:text-primary-600 disabled:opacity-50"
          >
            {{ syncing ? t('admin.channels.form.syncingModels') : t('admin.channels.form.syncLatestModels') }}
          </button>
          <button type="button" @click="addPricingEntry" class="text-xs text-primary-600 hover:text-primary-700">
            + {{ t('common.add', 'Add') }}
          </button>
        </div>
      </div>
      <p v-if="!section.group_ids.length" class="mb-3 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.channels.form.noGroupsInChannel') }}</p>
      <input v-if="section.model_pricing.length > 8 || search" v-model="search" type="search"
        :placeholder="t('admin.channels.pricingSync.searchRules')" :aria-label="t('admin.channels.pricingSync.searchRules')"
        @keydown.enter.prevent class="input mb-3 w-full text-sm" />
      <div
        v-if="section.model_pricing.length === 0"
        class="rounded-lg border border-dashed border-gray-300 px-3 py-5 text-center text-sm text-gray-500 dark:border-dark-500 dark:text-gray-400"
      >
        {{ t('admin.channels.form.noPricingRules', 'No pricing rules yet. Click "Add" to create one.') }}
      </div>
      <p v-else-if="!visibleRules.length" class="text-sm text-gray-500">{{ t('admin.channels.pricingSync.noMatch') }}</p>
      <div v-else class="space-y-2">
        <PricingEntryCard
          v-for="{ entry, idx } in visibleRules"
          :key="idx"
          :entry="entry"
          :platform="section.platform"
          :allow-pick="canPreview && !!section.group_ids.length"
          :defer-fields="true"
          :enable-time-pricing="true"
          @pick="emit('preview', idx)"
          @update="section.model_pricing.splice(idx, 1, $event)"
          @remove="section.model_pricing.splice(idx, 1)"
        />
        <div v-if="pages > 1" class="flex items-center justify-end gap-3 pt-2 text-xs">
          <button type="button" class="btn btn-secondary text-xs" :disabled="page <= 1" @click="page--">{{ t('admin.channels.pricingSync.prev') }}</button>
          <span>{{ page }} / {{ pages }}</span>
          <button type="button" class="btn btn-secondary text-xs" :disabled="page >= pages" @click="page++">{{ t('admin.channels.pricingSync.next') }}</button>
        </div>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import { platformTextClass } from '@/core/utils/platformColors'
import { channelProviders } from '../channelProviders'
import { newPricingEntry } from '../adminChannelSignals'
import type { PlatformSection } from '../channelFormCodec'
import ChannelVideoRules from './ChannelVideoRules.vue'
import PricingEntryCard from './PricingEntryCard.vue'

defineProps<{ syncing: boolean; canPreview: boolean }>()
const emit = defineEmits<{ sync: []; preview: [index?: number] }>()
const section = defineModel<PlatformSection>({ required: true })
const { t } = useI18n()
const search = ref('')
const page = ref(1)
const pageSize = 50
const filteredRules = computed(() => {
  const term = search.value.trim().toLowerCase()
  return section.value.model_pricing.map((entry, idx) => ({ entry, idx }))
    .filter(({ entry }) => !term || entry.models.some(model => model.toLowerCase().includes(term)))
})
const pages = computed(() => Math.max(1, Math.ceil(filteredRules.value.length / pageSize)))
const visibleRules = computed(() => filteredRules.value.slice((page.value - 1) * pageSize, page.value * pageSize))
watch(search, () => { page.value = 1 }, { flush: 'sync' })
watch(pages, n => { page.value = Math.min(page.value, n) })
watch(() => section.value.model_pricing.length, (size, previous) => {
  if (size > previous) {
    search.value = ''
    page.value = Math.floor(previous / pageSize) + 1
  }
})

function addPricingEntry() {
  section.value.model_pricing.push(newPricingEntry())
}

function addMappingEntry() {
  const mapping = section.value.model_mapping
  let key = ''
  let i = 1
  while (key === '' || key in mapping) {
    key = `model-${i}`
    i++
  }
  mapping[key] = ''
}

function renameMappingKey(oldKey: string, event: Event) {
  const input = event.target as HTMLInputElement
  const newKey = input.value.trim()
  const mapping = section.value.model_mapping
  if (!newKey || newKey in mapping) {
    input.value = oldKey
    return
  }
  const value = mapping[oldKey]
  delete mapping[oldKey]
  mapping[newKey] = value
}
</script>

<style scoped>
.model-panel {
  @apply min-w-0 rounded-xl border border-gray-200 p-4 dark:border-dark-600 sm:p-5;
}
</style>
