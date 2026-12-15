<template>
  <div v-if="hasAnyControls" :class="selectedModeId === 'chat' ? 'sm:relative' : 'relative'">
    <button
      ref="triggerRef"
      type="button"
      class="inline-flex h-9 items-center gap-1.5 rounded-xl border px-2.5 text-xs font-medium shadow-sm transition-colors"
      :class="open || activeCount > 0
        ? 'border-primary-300 bg-primary-50/70 text-primary-700 dark:border-primary-500/40 dark:bg-primary-500/15 dark:text-primary-300'
        : 'border-gray-200 bg-white text-gray-700 hover:bg-gray-50 dark:border-dark-700 dark:bg-dark-900 dark:text-gray-200 dark:hover:bg-dark-800'"
      :aria-expanded="open"
      data-testid="advanced-params-trigger"
      @click="open = !open"
    >
      <Icon name="sliders" size="xs" />
      <span :class="{ 'max-sm:sr-only': selectedModeId === 'chat' }">{{ t('mediaStudio.composer.advancedParams') }}</span>
      <span
        v-if="activeCount > 0"
        class="inline-flex h-4 min-w-4 items-center justify-center rounded-full bg-primary-500 px-1 text-[10px] font-semibold text-white"
      >
        {{ activeCount }}
      </span>
    </button>

    <div
      v-if="open"
      ref="panelRef"
      :class="{ 'max-sm:max-w-full': selectedModeId === 'chat' }"
      class="absolute bottom-12 left-0 z-30 w-[min(21rem,calc(100vw-2rem))] max-h-[26rem] overflow-y-auto rounded-2xl border border-gray-200 bg-white p-3.5 shadow-xl shadow-gray-900/15 dark:border-dark-700 dark:bg-dark-900 dark:shadow-black/40"
      data-testid="advanced-params-popover"
    >
      <div class="mb-3 flex items-center justify-between">
        <span class="text-xs font-semibold text-gray-900 dark:text-white">
          {{ t('mediaStudio.composer.advancedParams') }}
        </span>
        <button
          type="button"
          class="rounded-lg p-1 text-gray-400 transition hover:bg-gray-100 hover:text-gray-600 dark:hover:bg-dark-800 dark:hover:text-gray-200"
          :aria-label="t('common.close')"
          @click="open = false"
        >
          <Icon name="x" size="xs" />
        </button>
      </div>

      <div class="space-y-3.5">
        <!-- Image low-frequency parameters -->
        <template v-if="selectedModeId === 'image'">
          <div v-if="qualityVisible" class="space-y-1.5">
            <label class="block text-xs font-medium text-gray-600 dark:text-gray-300">
              {{ t('mediaStudio.composer.quality') }}
            </label>
            <div class="flex flex-wrap gap-1.5">
              <button
                v-for="option in imageQualityOptions"
                :key="option.value"
                type="button"
                class="rounded-lg border px-2.5 py-1 text-xs font-medium transition-colors"
                :class="option.value === quality
                  ? 'border-primary-500 bg-primary-50 text-primary-700 dark:border-primary-400 dark:bg-primary-500/15 dark:text-primary-300'
                  : 'border-gray-200 text-gray-600 hover:bg-gray-50 dark:border-dark-700 dark:text-gray-300 dark:hover:bg-dark-800'"
                @click="emit('update:quality', option.value)"
              >
                {{ option.label }}
              </button>
            </div>
          </div>

          <div v-if="complexityVisible" class="space-y-1.5">
            <label class="block text-xs font-medium text-gray-600 dark:text-gray-300">
              {{ t('mediaStudio.composer.complexity') }}
            </label>
            <div class="flex flex-wrap gap-1.5">
              <button
                v-for="option in imageComplexityOptions || []"
                :key="option"
                type="button"
                class="rounded-lg border px-2.5 py-1 text-xs font-medium transition-colors"
                :class="option === complexity
                  ? 'border-primary-500 bg-primary-50 text-primary-700 dark:border-primary-400 dark:bg-primary-500/15 dark:text-primary-300'
                  : 'border-gray-200 text-gray-600 hover:bg-gray-50 dark:border-dark-700 dark:text-gray-300 dark:hover:bg-dark-800'"
                @click="emit('update:complexity', option)"
              >
                {{ complexityLabel(option) }}
              </button>
            </div>
          </div>

          <div v-if="outputFieldsVisible" class="border-t border-gray-100 pt-3 dark:border-dark-800">
            <GPTImageOutputFields
              :model-value="imageOutput"
              :allow-svg="imageAttachmentsCount === 0"
              :hidden-fields="hiddenParameterControls.map(control => MEDIA_STUDIO_PARAMETER_BINDINGS[control])"
              @update:model-value="emit('update:imageOutput', $event)"
            />
          </div>
        </template>

        <!-- Chat parameters -->
        <template v-if="selectedModeId === 'chat'">
          <div class="flex items-center justify-between gap-2">
            <div>
              <p class="text-xs font-medium text-gray-700 dark:text-gray-200">
                {{ t('mediaStudio.chat.includeHistory') }}
              </p>
              <p class="text-[11px] text-gray-400 dark:text-gray-500">
                {{ t('mediaStudio.chat.includeHistoryHint') }}
              </p>
            </div>
            <button
              type="button"
              role="switch"
              :aria-checked="chatIncludeHistory"
              class="relative inline-flex h-5 w-9 shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors"
              :class="chatIncludeHistory ? 'bg-primary-500' : 'bg-gray-200 dark:bg-dark-700'"
              @click="emit('update:chatIncludeHistory', !chatIncludeHistory)"
            >
              <span
                class="pointer-events-none inline-block h-4 w-4 transform rounded-full bg-white shadow transition"
                :class="chatIncludeHistory ? 'translate-x-4' : 'translate-x-0'"
              />
            </button>
          </div>

          <div class="space-y-1.5">
            <label class="block text-xs font-medium text-gray-600 dark:text-gray-300">
              {{ t('mediaStudio.chat.systemPrompt') }}
            </label>
            <textarea
              :value="chatSystemPrompt"
              rows="3"
              class="w-full resize-none rounded-xl border border-gray-200 bg-gray-50 px-2.5 py-2 text-xs text-gray-800 outline-none focus:border-primary-400 focus:bg-white dark:border-dark-700 dark:bg-dark-800 dark:text-gray-100 dark:focus:bg-dark-900"
              :placeholder="t('mediaStudio.chat.systemPromptPlaceholder')"
              @input="emit('update:chatSystemPrompt', ($event.target as HTMLTextAreaElement).value)"
            />
          </div>

          <div class="space-y-1.5">
            <div class="flex items-center justify-between text-xs">
              <span class="font-medium text-gray-600 dark:text-gray-300">{{ t('mediaStudio.chat.temperature') }}</span>
              <div class="flex items-center gap-2">
                <span class="font-mono text-primary-600 dark:text-primary-400">
                  {{ chatTemperature === null ? t('mediaStudio.chat.defaultValue') : chatTemperature.toFixed(1) }}
                </span>
                <button
                  v-if="chatTemperature !== null"
                  type="button"
                  class="text-[11px] text-gray-400 underline hover:text-gray-600 dark:hover:text-gray-200"
                  @click="emit('update:chatTemperature', null)"
                >
                  {{ t('common.reset') }}
                </button>
              </div>
            </div>
            <input
              type="range"
              min="0"
              max="2"
              step="0.1"
              :value="chatTemperature ?? 0.7"
              class="w-full accent-primary-500"
              @input="emit('update:chatTemperature', Number(($event.target as HTMLInputElement).value))"
            />
          </div>

          <div class="space-y-1.5">
            <label class="block text-xs font-medium text-gray-600 dark:text-gray-300">
              {{ t('mediaStudio.chat.maxTokens') }}
            </label>
            <input
              type="number"
              min="1"
              max="128000"
              step="64"
              :value="chatMaxTokens ?? ''"
              :placeholder="t('mediaStudio.chat.defaultValue')"
              class="h-8 w-full rounded-lg border border-gray-200 bg-gray-50 px-2.5 text-xs text-gray-800 outline-none focus:border-primary-400 focus:bg-white dark:border-dark-700 dark:bg-dark-800 dark:text-gray-100"
              @input="onMaxTokensInput"
            />
          </div>
        </template>

        <!-- Dynamic model attributeFields -->
        <div
          v-if="attributeFields.length > 0"
          class="space-y-2.5 border-t border-gray-100 pt-3 dark:border-dark-800"
        >
          <p class="text-[11px] font-semibold uppercase tracking-wider text-gray-400 dark:text-gray-500">
            {{ t('mediaStudio.composer.modelAttributes') }}
          </p>
          <div v-for="field in attributeFields" :key="`attr:${field.key}`" class="space-y-1">
            <div class="flex items-center justify-between text-xs">
              <span class="font-medium text-gray-600 dark:text-gray-300">{{ field.label ?? field.key }}</span>
              <span v-if="field.required" class="text-[10px] text-primary-600 dark:text-primary-400">*</span>
            </div>

            <div v-if="field.type === 'enum'" class="flex flex-wrap gap-1.5">
              <button
                type="button"
                class="rounded-lg border px-2 py-1 text-xs transition-colors"
                :class="attributeValues[field.key] === undefined || attributeValues[field.key] === ''
                  ? 'border-primary-500 bg-primary-50 text-primary-700 dark:border-primary-400 dark:bg-primary-500/15 dark:text-primary-300'
                  : 'border-gray-200 text-gray-600 hover:bg-gray-50 dark:border-dark-700 dark:text-gray-300 dark:hover:bg-dark-800'"
                @click="emit('update:attribute', { key: field.key, value: undefined })"
              >
                —
              </button>
              <button
                v-for="option in field.values ?? []"
                :key="option"
                type="button"
                class="rounded-lg border px-2 py-1 text-xs transition-colors"
                :class="String(attributeValues[field.key]) === option
                  ? 'border-primary-500 bg-primary-50 text-primary-700 dark:border-primary-400 dark:bg-primary-500/15 dark:text-primary-300'
                  : 'border-gray-200 text-gray-600 hover:bg-gray-50 dark:border-dark-700 dark:text-gray-300 dark:hover:bg-dark-800'"
                @click="emit('update:attribute', { key: field.key, value: option })"
              >
                {{ option }}
              </button>
            </div>

            <button
              v-else-if="field.type === 'boolean'"
              type="button"
              role="switch"
              :aria-checked="attributeValues[field.key] === true"
              class="inline-flex items-center gap-2 rounded-lg border px-2.5 py-1 text-xs font-medium transition-colors"
              :class="attributeValues[field.key] === true
                ? 'border-primary-500 bg-primary-50 text-primary-700 dark:border-primary-400 dark:bg-primary-500/15 dark:text-primary-300'
                : 'border-gray-200 text-gray-600 hover:bg-gray-50 dark:border-dark-700 dark:text-gray-300 dark:hover:bg-dark-800'"
              @click="emit('update:attribute', { key: field.key, value: attributeValues[field.key] !== true })"
            >
              <span>{{ attributeValues[field.key] === true ? t('common.on') : t('common.off') }}</span>
            </button>

            <input
              v-else
              class="h-8 w-full rounded-lg border border-gray-200 bg-gray-50 px-2.5 text-xs text-gray-800 outline-none focus:border-primary-400 focus:bg-white dark:border-dark-700 dark:bg-dark-800 dark:text-gray-100"
              :type="field.type === 'string' ? 'text' : 'number'"
              :value="attributeValues[field.key] ?? ''"
              :min="field.min"
              :max="field.max"
              :step="field.type === 'integer' ? 1 : 'any'"
              :placeholder="t('common.selectOption')"
              @input="onAttributeInput(field, $event)"
            />
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import GPTImageOutputFields from '@/common/widgets/forms/GPTImageOutputFields.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import type { GPTImageOutputOptions } from '@/core/utils/gptImageOutput'
import {
  MEDIA_STUDIO_PARAMETER_BINDINGS,
  type MediaStudioParameterControl,
  type ModelAttributeField,
  type ModelAttributeValues,
} from '@/features/media-studio/data/datasources/mediaStudioDatasource'
import type { MediaStudioParameterOption } from '@/features/media-studio/presentation/composables/useMediaStudioController'
import type { MediaStudioModeId } from '@/features/media-studio/presentation/composables/useMediaStudioPreview'

const props = defineProps<{
  selectedModeId: MediaStudioModeId
  quality: string
  complexity?: 'low' | 'medium' | 'high'
  imageOutput?: GPTImageOutputOptions
  imageOutputSupported?: boolean
  imageAttachmentsCount: number
  imageQualityOptions: MediaStudioParameterOption[]
  imageComplexityOptions?: readonly ('low' | 'medium' | 'high')[]
  attributeFields: ModelAttributeField[]
  attributeValues: ModelAttributeValues
  hiddenParameterControls: MediaStudioParameterControl[]
  chatSystemPrompt: string
  chatTemperature: number | null
  chatMaxTokens: number | null
  chatIncludeHistory: boolean
}>()

const emit = defineEmits<{
  'update:quality': [value: string]
  'update:complexity': [value: 'low' | 'medium' | 'high']
  'update:imageOutput': [value: GPTImageOutputOptions]
  'update:attribute': [payload: { key: string; value: string | number | boolean | undefined }]
  'update:chatSystemPrompt': [value: string]
  'update:chatTemperature': [value: number | null]
  'update:chatMaxTokens': [value: number | null]
  'update:chatIncludeHistory': [value: boolean]
}>()

const { t } = useI18n()
const open = ref(false)
const triggerRef = ref<HTMLButtonElement | null>(null)
const panelRef = ref<HTMLElement | null>(null)

const qualityVisible = computed(() => (
  props.selectedModeId === 'image' &&
  !props.hiddenParameterControls.includes('image.quality') &&
  props.imageQualityOptions.length > 0
))

const complexityVisible = computed(() => (
  props.selectedModeId === 'image' &&
  Boolean(props.imageComplexityOptions?.length) &&
  !props.hiddenParameterControls.includes('image.complexity')
))

const outputFieldsVisible = computed(() => (
  props.selectedModeId === 'image' &&
  Boolean(props.imageOutputSupported) &&
  !props.hiddenParameterControls.includes('image.outputFormat')
))

const hasAnyControls = computed(() => (
  props.selectedModeId === 'chat' ||
  qualityVisible.value ||
  complexityVisible.value ||
  outputFieldsVisible.value ||
  props.attributeFields.length > 0
))

const activeCount = computed(() => {
  let count = 0
  if (props.selectedModeId === 'image') {
    if (qualityVisible.value && props.quality && props.quality !== 'auto') count += 1
    if (complexityVisible.value && props.complexity && props.complexity !== 'high') count += 1
    if (outputFieldsVisible.value && props.imageOutput?.output_format) count += 1
  } else if (props.selectedModeId === 'chat') {
    if (props.chatSystemPrompt.trim()) count += 1
    if (props.chatTemperature !== null) count += 1
    if (props.chatMaxTokens !== null) count += 1
    if (!props.chatIncludeHistory) count += 1
  }
  for (const field of props.attributeFields) {
    const val = props.attributeValues[field.key]
    if (val !== undefined && val !== '' && val !== field.default) count += 1
  }
  return count
})

function complexityLabel(value: string): string {
  switch (value) {
    case 'low': return t('mediaStudio.composer.complexityLevels.low')
    case 'medium': return t('mediaStudio.composer.complexityLevels.medium')
    default: return t('mediaStudio.composer.complexityLevels.high')
  }
}

function onAttributeInput(field: ModelAttributeField, event: Event) {
  const raw = (event.target as HTMLInputElement).value
  if (field.type === 'integer' || field.type === 'number') {
    const parsed = Number(raw)
    emit('update:attribute', {
      key: field.key,
      value: raw.trim() && Number.isFinite(parsed) ? parsed : undefined,
    })
    return
  }
  emit('update:attribute', { key: field.key, value: raw })
}

function onMaxTokensInput(event: Event) {
  const raw = (event.target as HTMLInputElement).value.trim()
  if (!raw) {
    emit('update:chatMaxTokens', null)
    return
  }
  const parsed = Math.trunc(Number(raw))
  emit('update:chatMaxTokens', Number.isFinite(parsed) && parsed > 0 ? parsed : null)
}

function closeOnOutsidePointer(event: PointerEvent) {
  const target = event.target
  if (!(target instanceof Node)) return
  if (panelRef.value?.contains(target) || triggerRef.value?.contains(target)) return
  open.value = false
}

function closeOnEscape(event: KeyboardEvent) {
  if (event.key === 'Escape') open.value = false
}

onMounted(() => {
  document.addEventListener('pointerdown', closeOnOutsidePointer)
  document.addEventListener('keydown', closeOnEscape)
})

onBeforeUnmount(() => {
  document.removeEventListener('pointerdown', closeOnOutsidePointer)
  document.removeEventListener('keydown', closeOnEscape)
})
</script>
