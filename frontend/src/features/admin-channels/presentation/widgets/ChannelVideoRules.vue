<template>
  <section class="min-w-0 space-y-3 rounded-xl border border-gray-200 p-4 dark:border-dark-600 sm:p-5" data-testid="channel-video-rules">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h4 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('admin.channels.videoRules.title') }} ({{ rules.length }})</h4>
      <div class="flex flex-wrap gap-3 text-xs font-medium text-primary-700 dark:text-primary-400">
        <button v-if="groupIds.length" type="button" :disabled="loading" @click="loadCandidates">
          {{ loading ? t('common.loading') : t('admin.channels.videoRules.load') }}
        </button>
        <button type="button" data-testid="add-video-rule" @click="add()">+ {{ t('admin.channels.videoRules.add') }}</button>
      </div>
    </div>
    <p class="text-xs leading-5 text-gray-500 dark:text-gray-400">{{ t('admin.channels.videoRules.hint') }}</p>
    <p v-if="loadError" role="alert" class="text-xs text-amber-700 dark:text-amber-400">{{ t('admin.channels.videoRules.loadFailed') }}</p>
    <div v-if="candidates.length" class="flex min-w-0 flex-wrap items-center gap-2">
      <select v-model="choice" class="input min-w-0 flex-1 text-sm" :aria-label="t('admin.channels.videoRules.choose')" data-testid="candidate-video-model">
        <option value="">{{ t('admin.channels.videoRules.choose') }}</option>
        <option v-for="name in candidates" :key="name" :value="name">{{ name }}</option>
      </select>
      <button type="button" class="btn btn-secondary text-xs" :disabled="!choice" @click="add(choice)">{{ t('admin.channels.videoRules.configure') }}</button>
    </div>
    <article v-for="(rule, index) in rules" :key="index" class="rounded-xl border border-gray-200 dark:border-dark-600">
      <div class="flex flex-wrap items-center gap-2 rounded-xl bg-gray-50 px-3 py-2 dark:bg-dark-800">
        <button
          class="min-w-0 flex-1 text-left text-sm"
          type="button"
          :aria-expanded="active === index"
          :data-video-invalid="issues[index] ? '' : undefined"
          @focus="onInvalidFocus(index)"
          @click="active = active === index ? -1 : index"
        >
          <span class="block break-all font-medium" :class="issues[index] ? 'text-red-600' : ''">
            {{ rule.model.trim() || t('admin.channels.videoRules.newRule') }}
          </span>
          <span v-if="rule.note" class="block truncate text-xs text-gray-500">{{ rule.note }}</span>
        </button>
        <button type="button" class="text-xs text-primary-700 dark:text-primary-400" @click="copy(rule)">{{ t('admin.channels.videoRules.copy') }}</button>
        <button type="button" class="text-xs text-red-600 dark:text-red-400" @click="remove(index)">{{ t('common.delete') }}</button>
        <button type="button" :aria-label="t('common.edit')" @click="active = active === index ? -1 : index">
          <Icon name="chevronDown" size="sm" :class="{ 'rotate-180': active === index }" />
        </button>
      </div>
      <div v-if="active === index" class="space-y-4 p-3 text-sm sm:p-4">
        <div class="grid gap-3 md:grid-cols-2">
          <label class="min-w-0">
            <span class="input-label">{{ t('admin.channels.videoRules.model') }}</span>
            <input v-model="rule.model" class="input w-full" type="text" required maxlength="256" data-testid="video-model-name"
              :placeholder="t('admin.channels.videoRules.modelHint')" :list="listID" />
          </label>
          <label class="min-w-0">
            <span class="input-label">{{ t('admin.channels.videoRules.template') }}</span>
            <select class="input w-full" data-testid="video-preset" @change="applyPreset(rule, $event)">
              <option value="">{{ t('admin.channels.videoRules.templateHint') }}</option>
              <option v-for="(preset, i) in videoPresets" :key="preset.label" :value="i">{{ preset.label }}</option>
            </select>
          </label>
        </div>
        <div class="flex flex-wrap items-center justify-between gap-2">
          <label class="inline-flex items-center gap-2 font-medium">
            <input v-model="rule.allow" type="checkbox" data-testid="allow-video-refs" />{{ t('admin.channels.videoRules.allow') }}
          </label>
          <select v-if="rule.allow" v-model="rule.source" class="input w-full text-sm sm:w-auto" :aria-label="t('admin.channels.videoRules.source')">
            <option value="auto">{{ t('admin.channels.videoRules.auto') }}</option>
            <option value="url">{{ t('admin.channels.videoRules.url') }}</option>
            <option value="inline">{{ t('admin.channels.videoRules.inline') }}</option>
          </select>
        </div>
        <template v-if="rule.allow">
          <div class="grid gap-3 lg:grid-cols-3">
            <fieldset v-for="kind in videoKinds" :key="kind" class="min-w-0 space-y-2 rounded-lg border border-gray-200 p-3 dark:border-dark-600">
              <label class="flex items-center gap-2 font-medium">
                <input v-model="rule.types" type="checkbox" :value="kind" /> {{ labels[kind] }}
              </label>
              <template v-if="rule.types.includes(kind)">
                <div class="grid grid-cols-2 gap-2">
                  <label>{{ t('admin.channels.videoRules.min') }}
                    <input v-model.number="rule.min[kind]" class="input mt-1 w-full" type="number" min="0" :max="kind === 'image' ? 50 : 10" placeholder="0" />
                  </label>
                  <label>{{ t('admin.channels.videoRules.max') }}
                    <input v-model.number="rule.max[kind]" class="input mt-1 w-full" type="number" min="0" :max="kind === 'image' ? 50 : 10" :placeholder="t('admin.channels.videoRules.default')" />
                  </label>
                </div>
                <label v-if="rule.source !== 'url'" class="block">{{ t('admin.channels.videoRules.size') }}
                  <input v-model.number="rule.sizes[kind]" class="input mt-1 w-full" type="number" min="1" max="20" placeholder="20" />
                </label>
                <details>
                  <summary class="cursor-pointer text-xs text-primary-700 dark:text-primary-400">{{ t('admin.channels.videoRules.formats') }} · {{ rule.formats[kind].length || t('admin.channels.videoRules.default') }}</summary>
                  <div class="mt-2 flex flex-wrap gap-2">
                    <label v-for="type in formats[kind]" :key="type" class="inline-flex items-center gap-1 text-xs">
                      <input v-model="rule.formats[kind]" type="checkbox" :value="type" />{{ type }}
                    </label>
                  </div>
                </details>
              </template>
            </fieldset>
          </div>
          <div class="grid gap-3 sm:grid-cols-2">
            <label>{{ t('admin.channels.videoRules.total') }}
              <input v-model.number="rule.total" type="number" min="1" max="70" class="input mt-1 w-full" :placeholder="t('admin.channels.videoRules.default')" />
            </label>
            <label v-if="rule.source !== 'url'">{{ t('admin.channels.videoRules.totalMB') }}
              <input v-model.number="rule.totalMB" type="number" min="1" max="32" class="input mt-1 w-full" placeholder="32" />
            </label>
          </div>
          <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.channels.videoRules.fileHint') }}</p>
        </template>
        <div class="grid grid-cols-2 gap-3 sm:grid-cols-3">
          <label>{{ t('admin.channels.videoRules.from') }}
            <input v-model.number="rule.minDuration" type="number" min="1" max="45" class="input mt-1 w-full" :placeholder="t('admin.channels.videoRules.default')" />
          </label>
          <label>{{ t('admin.channels.videoRules.to') }}
            <input v-model.number="rule.maxDuration" type="number" min="1" max="45" class="input mt-1 w-full" :placeholder="t('admin.channels.videoRules.default')" />
          </label>
          <label class="col-span-2 sm:col-span-1">{{ t('admin.channels.videoRules.prompt') }}
            <input v-model.number="rule.prompt" type="number" min="1" max="18000" class="input mt-1 w-full" :placeholder="t('admin.channels.videoRules.default')" />
          </label>
        </div>
        <fieldset v-for="set in options" :key="set.field" class="flex flex-wrap gap-x-4 gap-y-2">
          <legend class="mb-1 text-xs font-medium">{{ set.label }}</legend>
          <label v-for="value in set.values" :key="value" class="inline-flex items-center gap-1.5">
            <input v-model="rule[set.field]" type="checkbox" :value="value" />{{ value }}
          </label>
        </fieldset>
        <label class="block">
          <span class="input-label">{{ t('admin.channels.videoRules.note') }}</span>
          <textarea v-model="rule.note" rows="2" maxlength="1000" class="input w-full" :placeholder="t('admin.channels.videoRules.noteHint')" data-testid="video-rule-note"></textarea>
        </label>
        <label class="flex items-center gap-2 text-xs">
          <input v-model="rule.showNote" type="checkbox" :disabled="!rule.note.trim()" data-testid="show-video-note" />
          {{ t('admin.channels.videoRules.show') }}
        </label>
        <p v-if="issues[index]" class="text-xs text-red-600 dark:text-red-400" role="alert">{{ errors[issues[index]] }}</p>
      </div>
    </article>
    <datalist :id="listID"><option v-for="name in candidates" :key="name" :value="name" /></datalist>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import { videoReferenceFormats as formats } from '@/core/utils/videoReferenceFormats'
import { getModelsListCandidates } from '@/features/admin-groups/data/datasources/adminGroupQueries'
import { serializeVideoRule, videoKinds, videoPresets, videoRatios, videoRuleDraft, videoRuleIssue, videoTiers, type VideoRuleDraft } from '../channelVideoRules'
import type { ChannelPlatform } from '../channelProviders'

const { t } = useI18n()
const props = defineProps<{ platform: ChannelPlatform; models: string[]; groupIds: number[] }>()
const rules = defineModel<VideoRuleDraft[]>({ required: true })
const listID = useId()
const active = ref(-1)
function onInvalidFocus(index: number) {
  if (issues.value[index] && document.activeElement?.matches(':focus-visible')) active.value = index
}
const choice = ref('')
const fetched = ref<string[]>([])
const loading = ref(false)
const loadError = ref(false)
const labels = computed(() => ({
  image: t('admin.channels.videoRules.image'),
  video: t('admin.channels.videoRules.video'),
  audio: t('admin.channels.videoRules.audio'),
}))
const options = computed(() => [
  { field: 'resolutions', label: t('admin.channels.videoRules.resolutions'), values: videoTiers },
  { field: 'ratios', label: t('admin.channels.videoRules.ratios'), values: videoRatios },
] as const)
const errors = computed(() => ({
  model: t('admin.channels.videoRules.modelError'),
  duplicate: t('admin.channels.videoRules.duplicate'),
  bounds: t('admin.channels.videoRules.bounds'),
  duration: t('admin.channels.videoRules.durationError'),
  '': '',
}))
const issues = computed(() => rules.value.map(rule => videoRuleIssue(rule, rules.value)))
const candidates = computed(() => {
  const used = new Set(rules.value.map(rule => rule.model.trim().toLowerCase()))
  const ids = [...props.models, ...fetched.value].filter(id => id && !id.includes('*') && !used.has(id.toLowerCase()))
  return [...new Set(ids)].sort()
})
let sequence = 0
watch(() => props.groupIds.join(','), () => {
  ++sequence
  loading.value = false
  loadError.value = false
  fetched.value = []
  choice.value = ''
})
async function loadCandidates() {
  const current = ++sequence
  loading.value = true
  loadError.value = false
  const ids: string[] = []
  for (const group of new Set(props.groupIds)) {
    try { ids.push(...await getModelsListCandidates(group, props.platform)) }
    catch { if (current === sequence) loadError.value = true }
    if (current !== sequence) return
  }
  fetched.value = ids
  loading.value = false
}
function add(model = '') {
  active.value = rules.value.length
  rules.value.push(videoRuleDraft(model))
  choice.value = ''
}
function copy(rule: VideoRuleDraft) {
  active.value = rules.value.length
  rules.value.push(videoRuleDraft('', { limits: serializeVideoRule(rule).limits, note: rule.note }))
}
function remove(index: number) {
  rules.value.splice(index, 1)
  if (active.value === index) active.value = -1
  else if (active.value > index) active.value--
}
function applyPreset(rule: VideoRuleDraft, event: Event) {
  const select = event.target as HTMLSelectElement
  if (select.value === '') return
  const preset = videoPresets[Number(select.value)]
  Object.assign(rule, videoRuleDraft(rule.model, { limits: preset.limits, note: rule.note, show_note: rule.showNote }))
  select.value = ''
}
</script>
