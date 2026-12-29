<template>
  <BaseDialog :show="true" width="wide" :z-index="60" initial-focus="dialog"
    :title="target ? t('admin.channels.pricingSync.pick') : t('admin.channels.pricingSync.title')"
    :close-label="t('common.close')" @close="emit('close')">
    <div class="min-w-0 space-y-3" data-testid="pricing-sync-dialog">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <p class="text-sm font-medium text-gray-800 dark:text-gray-100">
          {{ t('admin.channels.pricingSync.summary', { groups: groupCount, total: rows.length, missing: missing.length }) }}
        </p>
        <button type="button" class="inline-flex items-center gap-1 text-xs font-medium text-primary-700 disabled:opacity-50 dark:text-primary-400"
          :disabled="loading" @click="load">
          <Icon name="refresh" size="xs" :class="loading ? 'animate-spin' : ''" />
          {{ t('admin.channels.pricingSync.reload') }}
        </button>
      </div>
      <p class="text-xs leading-5 text-gray-500 dark:text-gray-400">
        {{ basisLabel }} · {{ t('admin.channels.pricingSync.scope') }}
        <template v-if="source === 'response_model'">{{ t('admin.channels.pricingSync.responseHint') }}</template>
      </p>
      <p v-if="restrictModels" class="rounded-lg bg-amber-50 px-3 py-2 text-xs text-amber-800 dark:bg-amber-950/40 dark:text-amber-200">
        {{ t('admin.channels.pricingSync.restrictHint') }}
      </p>
      <p v-if="loading" role="status" class="py-8 text-center text-sm text-gray-500">{{ t('admin.channels.form.syncingModels') }}</p>
      <div v-else-if="error" role="alert" class="rounded-lg border border-red-200 p-3 text-sm text-red-600">
        {{ error }}
        <button type="button" class="ml-2 font-semibold underline" @click="load">{{ t('common.retry') }}</button>
      </div>
      <p v-else-if="!rows.length" class="rounded-lg border border-dashed border-gray-300 px-3 py-8 text-center text-sm text-gray-500 dark:border-dark-500 dark:text-gray-400">
        {{ t('admin.channels.pricingSync.empty') }}
      </p>
      <template v-else>
        <div class="flex flex-wrap items-center gap-2">
          <input v-model="query" type="search" data-testid="pricing-sync-search" class="input min-w-0 flex-[1_1_14rem] text-sm"
            :placeholder="t('admin.channels.pricingSync.search')" :aria-label="t('admin.channels.pricingSync.search')" />
          <select v-if="platforms.length > 1" v-model="platform" class="input w-auto max-w-full text-sm"
            :aria-label="t('admin.channels.pricingSync.providers')">
            <option value="">{{ t('admin.channels.pricingSync.providers') }}</option>
            <option v-for="p in platforms" :key="p" :value="p">{{ modelProviderLabel(t, p) }}</option>
          </select>
          <label class="inline-flex items-center gap-1.5 text-xs text-gray-600 dark:text-gray-300">
            <input v-model="onlyMissing" type="checkbox" class="rounded text-primary-600" />
            {{ t('admin.channels.pricingSync.onlyMissing') }}
          </label>
        </div>
        <div class="flex flex-wrap items-center justify-between gap-2 text-xs">
          <label class="inline-flex items-center gap-2 font-medium">
            <input type="checkbox" class="rounded text-primary-600" data-testid="pricing-sync-select"
              :checked="selectable.length > 0 && selectedInFilter === selectable.length"
              :indeterminate="selectedInFilter > 0 && selectedInFilter < selectable.length"
              :disabled="!selectable.length" @change="selectFiltered(($event.target as HTMLInputElement).checked)" />
            {{ t('admin.channels.pricingSync.selectFiltered', { count: selectable.length }) }}
          </label>
          <button type="button" :disabled="!selection.length" class="text-primary-700 disabled:opacity-50 dark:text-primary-400" @click="selected = new Set()">
            {{ t('admin.channels.pricingSync.clear') }}
          </button>
        </div>
        <div ref="list" class="max-h-[36vh] divide-y divide-gray-100 overflow-y-auto rounded-xl border border-gray-200 dark:divide-dark-600 dark:border-dark-600">
          <p v-if="!filtered.length" class="px-3 py-6 text-center text-sm text-gray-500">{{ t('admin.channels.pricingSync.noMatch') }}</p>
          <label v-for="row in visible" :key="row.key" class="flex min-w-0 items-start gap-2.5 px-3 py-2.5"
            :class="row.coveredBy ? 'bg-gray-50 dark:bg-dark-800' : 'cursor-pointer hover:bg-primary-50/60 dark:hover:bg-dark-700'"
            data-testid="pricing-sync-row">
            <input type="checkbox" :checked="!!row.coveredBy || selected.has(row.key)" :disabled="!!row.coveredBy"
              class="mt-1 shrink-0 rounded text-primary-600 disabled:opacity-40"
              @change="toggle(row.key, ($event.target as HTMLInputElement).checked)" />
            <span class="min-w-0 flex-1 space-y-1">
              <span class="block break-all font-mono text-sm font-semibold text-gray-900 dark:text-white">{{ row.model }}</span>
              <span v-if="row.aliases?.length" class="block break-all text-xs text-gray-500 dark:text-gray-400">
                {{ t('admin.channels.pricingSync.aliases', { names: row.aliases.join(' · ') }) }}
              </span>
              <span class="flex flex-wrap items-center gap-1.5 text-xs text-gray-500 dark:text-gray-400">
                <span class="rounded px-1.5 py-0.5" :class="getPlatformTagClass(row.platform)">{{ modelProviderLabel(t, row.platform) }}</span>
                <span class="break-all">{{ groupLabels(row) }}</span>
              </span>
            </span>
            <span v-if="row.coveredBy" class="max-w-[35%] break-all text-right text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.channels.pricingSync.covered') }}
              <span v-if="row.coveredBy !== row.model" class="block font-mono">{{ row.coveredBy }}</span>
            </span>
            <span v-else class="text-xs font-medium text-primary-700 dark:text-primary-400">{{ t('admin.channels.pricingSync.missing') }}</span>
          </label>
        </div>
        <div v-if="pages > 1" class="flex items-center justify-end gap-3 text-xs">
          <button type="button" class="page-button" :disabled="page <= 1" @click="page--">{{ t('admin.channels.pricingSync.prev') }}</button>
          <span>{{ page }} / {{ pages }}</span>
          <button type="button" class="page-button" :disabled="page >= pages" @click="page++">{{ t('admin.channels.pricingSync.next') }}</button>
        </div>
        <p v-if="!missing.length" class="text-sm text-emerald-700 dark:text-emerald-400">{{ t('admin.channels.pricingSync.done') }}</p>
        <template v-else-if="!target">
          <div class="grid gap-2 text-xs sm:grid-cols-2">
            <label>
              <span class="input-label">{{ t('admin.channels.pricingSync.grouping') }}</span>
              <select v-model="grouping" class="input text-sm" data-testid="pricing-sync-grouping">
                <option value="separate">{{ t('admin.channels.pricingSync.separate') }}</option>
                <option value="shared">{{ t('admin.channels.pricingSync.shared') }}</option>
              </select>
            </label>
            <label>
              <span class="input-label">{{ t('admin.channels.form.billingMode') }}</span>
              <select v-model="mode" class="input text-sm" data-testid="pricing-sync-mode">
                <option value="token">{{ t('admin.channels.billingMode.token') }}</option>
                <option value="per_request">{{ t('admin.channels.billingMode.perRequest') }}</option>
                <option value="image">{{ t('admin.channels.billingMode.image') }}</option>
                <option value="video">{{ t('admin.channels.billingMode.video') }}</option>
              </select>
            </label>
          </div>
          <p class="text-xs leading-5 text-gray-500 dark:text-gray-400">{{ t('admin.channels.pricingSync.draftHint') }}</p>
        </template>
        <p v-else class="text-xs" :class="overLimit ? 'text-red-600' : 'text-gray-500 dark:text-gray-400'" role="status">
          {{ t('admin.channels.pricingSync.capacity', { count: remaining }) }}
        </p>
      </template>
    </div>
    <template #footer>
      <div class="flex w-full flex-wrap items-center justify-end gap-2">
        <span class="mr-auto text-xs text-gray-500 dark:text-gray-400" role="status">
          {{ t('admin.channels.pricingSync.selected', { count: selection.length }) }}
        </span>
        <button type="button" class="btn btn-secondary" @click="emit('close')">{{ t('common.cancel') }}</button>
        <button type="button" class="btn btn-primary" data-testid="pricing-sync-add"
          :disabled="!selection.length || overLimit || loading || !!error"
          @click="emit('apply', selection, grouping === 'shared', mode)">
          {{ target ? t('admin.channels.pricingSync.append') : t('admin.channels.pricingSync.add') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/common/widgets/feedback/BaseDialog.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import { modelProviderLabel } from '@/core/constants/modelProviders'
import type { BillingMode, BillingModelSource } from '@/core/constants/channel'
import type { AdminGroup } from '@/types'
import { extractApiErrorMessage } from '@/core/utils/apiError'
import channelsAPI, { type PricingCandidate } from '../../data/datasources/adminChannelsDatasource'
import { getPlatformTagClass } from '../adminChannelSignals'
import { MAX_RULE_MODELS, pricingRequest, pricingRows, type PricingSelectionTarget } from '../channelPricingSync'
import type { PlatformSection } from '../channelFormCodec'

const props = defineProps<{
  sections: PlatformSection[]
  target?: PricingSelectionTarget
  groups: AdminGroup[]
  source: BillingModelSource
  channelId?: number
  restrictModels: boolean
}>()
const emit = defineEmits<{ close: []; apply: [rows: PricingCandidate[], shared: boolean, mode: BillingMode] }>()
const { t } = useI18n()
const draft = computed(() => pricingRequest(props.target ? [props.target.section] : props.sections, props.source, props.channelId))
const groupCount = computed(() => new Set(draft.value.sections.flatMap(s => s.group_ids)).size)
const groupNames = computed(() => new Map(props.groups.map(g => [g.id, g.name])))
const groupLabels = (row: PricingCandidate) => row.group_ids.map(id => groupNames.value.get(id) ?? '#' + id).join(' · ')
const basisLabel = computed(() => ({
  requested: t('admin.channels.form.billingModelSourceRequested'),
  channel_mapped: t('admin.channels.form.billingModelSourceChannelMapped'),
  upstream: t('admin.channels.form.billingModelSourceUpstream'),
  response_model: t('admin.channels.form.billingModelSourceResponse'),
})[props.source])

const models = shallowRef<PricingCandidate[]>([])
const loading = ref(false)
const error = ref('')
const query = ref('')
const platform = ref('')
const onlyMissing = ref(false)
const selected = ref(new Set<string>())
const grouping = ref<'separate' | 'shared'>('separate')
const mode = ref<BillingMode>('token')
const list = ref<HTMLElement>()
const page = ref(1)
const pageSize = 50
const rows = computed(() => pricingRows(props.sections, models.value))
const missing = computed(() => rows.value.filter(row => !row.coveredBy))
const platforms = computed(() => [...new Set(rows.value.map(row => row.platform))])
const selection = computed(() => missing.value.filter(row => selected.value.has(row.key)))
const remaining = computed(() => props.target
  ? Math.max(0, MAX_RULE_MODELS - props.target.section.model_pricing[props.target.index].models.length)
  : Infinity)
const overLimit = computed(() => selection.value.length > remaining.value)
const filtered = computed(() => {
  const term = query.value.trim().toLowerCase()
  return (onlyMissing.value ? missing.value : rows.value).filter(row =>
    (!platform.value || row.platform === platform.value) &&
    (!term || [row.model, ...row.aliases ?? [], groupLabels(row)].some(s => s.toLowerCase().includes(term)))
  )
})
const selectable = computed(() => filtered.value.filter(row => !row.coveredBy))
const selectedInFilter = computed(() => selectable.value.filter(row => selected.value.has(row.key)).length)
const pages = computed(() => Math.max(1, Math.ceil(filtered.value.length / pageSize)))
const visible = computed(() => filtered.value.slice((page.value - 1) * pageSize, page.value * pageSize))

function toggle(key: string, checked: boolean) {
  if (checked) selected.value.add(key)
  else selected.value.delete(key)
}
function selectFiltered(checked: boolean) {
  for (const row of selectable.value) toggle(row.key, checked)
}

let request: AbortController | undefined
async function load() {
  request?.abort()
  const controller = new AbortController()
  request = controller
  error.value = ''
  query.value = ''
  platform.value = ''
  onlyMissing.value = false
  models.value = []
  selected.value.clear()
  if (!groupCount.value) {
    error.value = t('admin.channels.form.noGroupsInChannel')
    loading.value = false
    return
  }
  loading.value = true
  try {
    const result = await channelsAPI.getPricingCandidates(draft.value, controller.signal)
    if (controller.signal.aborted) return
    models.value = result
    if (!props.target) selected.value = new Set(missing.value.map(row => row.key))
  } catch (e) {
    if (!controller.signal.aborted) error.value = extractApiErrorMessage(e, t('admin.channels.form.syncModelsError'))
  } finally {
    if (!controller.signal.aborted) loading.value = false
  }
}
watch(draft, load, { immediate: true })
watch([filtered, pages], () => { page.value = 1 })
watch(page, () => { if (list.value) list.value.scrollTop = 0 })
onBeforeUnmount(() => request?.abort())
</script>

<style scoped>
.page-button {
  @apply rounded-lg border border-gray-200 px-2.5 py-1.5 text-gray-600 disabled:opacity-40 dark:border-dark-600 dark:text-gray-300;
}
</style>
