<template>
  <div>
    <!-- Multi-select Dropdown -->
    <div class="relative mb-3">
      <div
        @click="toggleDropdown"
        class="cursor-pointer rounded-lg border border-gray-300 bg-white px-3 py-2 dark:border-dark-500 dark:bg-dark-700"
      >
        <div
          v-if="modelValue.length > 0"
          class="grid max-h-40 grid-cols-2 gap-1.5 overflow-y-auto pr-1"
        >
          <span
            v-for="model in modelValue"
            :key="model"
            class="inline-flex items-center justify-between gap-1 rounded bg-gray-100 px-2 py-1 text-xs text-gray-700 dark:bg-dark-600 dark:text-gray-300"
          >
            <span class="flex items-center gap-1 truncate">
              <ModelIcon :model="model" size="14px" />
              <span class="truncate">{{ model }}</span>
            </span>
            <button
              type="button"
              @click.stop="removeModel(model)"
              class="shrink-0 rounded-full hover:bg-gray-200 dark:hover:bg-dark-500"
            >
              <Icon name="x" size="xs" class="h-3.5 w-3.5" :stroke-width="2" />
            </button>
          </span>
        </div>
        <p v-else class="py-1 text-xs text-gray-400 dark:text-gray-500">
          {{ t('admin.accounts.selectAllowedModels') }}
        </p>
        <div
          class="flex items-center justify-between border-t border-gray-200 pt-2 dark:border-dark-600"
          :class="modelValue.length > 0 ? 'mt-2' : 'mt-1'"
        >
          <span class="text-xs text-gray-400">{{ t('admin.accounts.modelCount', { count: modelValue.length }) }}</span>
          <svg class="h-5 w-5 text-gray-400" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 9l-7 7-7-7" />
          </svg>
        </div>
      </div>
      <!-- Dropdown List -->
      <div
        v-if="showDropdown"
        class="absolute left-0 right-0 top-full z-50 mt-1 rounded-lg border border-gray-200 bg-white shadow-lg dark:border-dark-600 dark:bg-dark-700"
      >
        <div class="sticky top-0 border-b border-gray-200 bg-white p-2 dark:border-dark-600 dark:bg-dark-700">
          <input
            v-model="searchQuery"
            type="text"
            class="input w-full text-sm"
            :placeholder="t('admin.accounts.searchModels')"
            @click.stop
          />
        </div>
        <div class="max-h-52 overflow-auto">
          <div
            v-for="model in filteredModels"
            :key="model.value"
            data-testid="model-option"
            class="group flex items-center hover:bg-gray-100 dark:hover:bg-dark-600"
          >
            <button
              type="button"
              data-testid="select-model"
              class="flex min-w-0 flex-1 items-center gap-2 px-3 py-2 text-left text-sm"
              @click="toggleModel(model.value)"
            >
              <span
                :class="[
                  'flex h-4 w-4 shrink-0 items-center justify-center rounded border',
                  modelValue.includes(model.value)
                    ? 'border-primary-500 bg-primary-500 text-white'
                    : 'border-gray-300 dark:border-dark-500'
                ]"
              >
                <svg v-if="modelValue.includes(model.value)" class="h-3 w-3" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                  <path stroke-linecap="round" stroke-linejoin="round" stroke-width="3" d="M5 13l4 4L19 7" />
                </svg>
              </span>
              <ModelIcon :model="model.value" size="18px" />
              <span class="truncate text-gray-900 dark:text-white">{{ model.value }}</span>
            </button>
            <button
              type="button"
              data-testid="copy-model-id"
              class="mr-2 rounded p-1.5 text-gray-400 opacity-70 transition-colors hover:bg-gray-200 hover:text-primary-600 focus-visible:opacity-100 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500 group-hover:opacity-100 dark:text-gray-500 dark:hover:bg-dark-500 dark:hover:text-primary-400"
              :title="`${t('common.copy')} ${model.value}`"
              :aria-label="`${t('common.copy')} ${model.value}`"
              @click="copyModelId(model.value)"
            >
              <Icon name="copy" size="sm" />
            </button>
          </div>
          <div v-if="filteredModels.length === 0" class="px-3 py-4 text-center text-sm text-gray-500">
            {{ t('admin.accounts.noMatchingModels') }}
          </div>
        </div>
      </div>
    </div>

    <!-- Quick Actions -->
    <div class="mb-4 flex flex-wrap gap-2">
      <button
        type="button"
        v-if="!videoProvider && (!isMultimodal || suggestedModels)"
        @click="fillRelated"
        class="rounded-lg border border-blue-200 px-3 py-1.5 text-sm text-blue-600 hover:bg-blue-50 dark:border-blue-800 dark:text-blue-400 dark:hover:bg-blue-900/30"
      >
        {{ t('admin.accounts.fillRelatedModels') }}
      </button>
      <button
        v-if="canSyncUpstream"
        type="button"
        @click="syncUpstreamModels"
        :disabled="isSyncingUpstream"
        class="rounded-lg border border-emerald-200 px-3 py-1.5 text-sm text-emerald-600 hover:bg-emerald-50 disabled:cursor-not-allowed disabled:opacity-60 dark:border-emerald-800 dark:text-emerald-400 dark:hover:bg-emerald-900/30"
      >
        {{ isSyncingUpstream ? t('admin.accounts.syncUpstreamModelsLoading') : t('admin.accounts.syncUpstreamModels') }}
      </button>
      <button
        type="button"
        @click="clearAll"
        class="rounded-lg border border-red-200 px-3 py-1.5 text-sm text-red-600 hover:bg-red-50 dark:border-red-800 dark:text-red-400 dark:hover:bg-red-900/30"
      >
        {{ t('admin.accounts.clearAllModels') }}
      </button>
    </div>

    <div v-if="pendingMappings.length > 0" class="mb-4 rounded-lg border border-purple-200 p-3 dark:border-purple-800">
      <p class="mb-2 text-sm font-medium">{{ t('admin.accounts.recommendedMappings') }}</p>
      <p class="mb-2 text-xs text-gray-500">{{ t('admin.accounts.recommendedMappingsHint') }}</p>
      <div class="mb-3 max-h-40 space-y-1 overflow-y-auto text-xs">
        <div v-for="mapping in pendingMappings" :key="mapping.from" class="break-all">
          {{ mapping.from }} → {{ mapping.to }}
        </div>
      </div>
      <button type="button" data-testid="apply-recommended-mappings" class="btn btn-sm btn-secondary" @click="applyRecommendedMappings">
        {{ t('admin.accounts.applyRecommendedMappings') }}
      </button>
    </div>

    <!-- Custom Model Input -->
    <div class="mb-3">
      <label class="mb-1.5 block text-sm font-medium text-gray-700 dark:text-gray-300">{{ t('admin.accounts.customModelName') }}</label>
      <div class="flex gap-2">
        <input
          v-model="customModel"
          type="text"
          class="input flex-1"
          :class="customModelError ? 'border-red-500 dark:border-red-500' : ''"
          :placeholder="t('admin.accounts.enterCustomModelName')"
          @input="customModelError = ''"
          @keydown.enter.prevent="handleEnter"
          @compositionstart="isComposing = true"
          @compositionend="isComposing = false"
        />
        <button
          type="button"
          @click="addCustom"
          class="rounded-lg bg-primary-50 px-4 py-2 text-sm font-medium text-primary-600 hover:bg-primary-100 dark:bg-primary-900/30 dark:text-primary-400 dark:hover:bg-primary-900/50"
        >
          {{ t('admin.accounts.addModel') }}
        </button>
      </div>
      <p
        v-if="customModelError"
        role="alert"
        data-testid="custom-model-error"
        class="mt-1.5 text-xs text-red-500 dark:text-red-400"
      >
        {{ customModelError }}
      </p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/core/stores/appStore'
import {
  syncUpstreamModels as syncSavedAccountUpstreamModels,
  syncUpstreamModelsPreview,
  type SyncUpstreamPreviewParams
} from '@/features/admin-accounts/data/datasources/adminAccountActions'
import { useClipboard } from '@/common/composables/useClipboard'
import ModelIcon from '@/common/widgets/icons/ModelIcon.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import { allModels, getModelsByPlatform } from '@/features/admin-accounts/presentation/composables/useModelWhitelist'

const { t } = useI18n()

const props = defineProps<{
  modelValue: string[]
  modelMappings?: { from: string; to: string }[]
  platform?: string
  platforms?: string[]
  suggestedModels?: string[]
  accountId?: number
  videoProvider?: boolean
  syncCredentials?: SyncUpstreamPreviewParams
}>()

const emit = defineEmits<{
  'update:modelValue': [value: string[]]
  'apply-mappings': [value: { from: string; to: string }[]]
}>()

const appStore = useAppStore()
const { copyToClipboard } = useClipboard()

const showDropdown = ref(false)
const searchQuery = ref('')
const customModel = ref('')
const customModelError = ref('')
const isComposing = ref(false)
const isSyncingUpstream = ref(false)
const normalizedPlatforms = computed(() => {
  const rawPlatforms =
    props.platforms && props.platforms.length > 0
      ? props.platforms
      : props.platform
        ? [props.platform]
        : []

  return Array.from(
    new Set(
      rawPlatforms
        .map(platform => platform?.trim())
        .filter((platform): platform is string => Boolean(platform))
    )
  )
})

const upstreamSyncPlatforms = new Set([
  'anthropic',
  'openai',
  'gemini',
  'antigravity',
  'grok',
  'multimodal',
  'kimi',
  'zhipu',
  'deepseek',
  'minimax',
  'opencode_go',
  'command_code',
  'cline'
])
const canSyncUpstream = computed(() => {
  if (props.accountId) {
    if (normalizedPlatforms.value.length === 0) return true
    return normalizedPlatforms.value.some(platform => upstreamSyncPlatforms.has(platform.toLowerCase()))
  }
  if (props.syncCredentials) {
    return upstreamSyncPlatforms.has(props.syncCredentials.platform.toLowerCase())
  }
  return false
})

const observedModels = ref<string[]>([])
const recommendedMappings = ref<{ from: string; to: string }[]>([])
const pendingMappings = computed(() => recommendedMappings.value.filter(
  suggestion => !props.modelMappings?.some(mapping => mapping.from.trim().toLowerCase() === suggestion.from.toLowerCase())
))
const isMultimodal = computed(() => normalizedPlatforms.value.length === 1 && normalizedPlatforms.value[0] === 'multimodal')

const applyRecommendedMappings = () => {
  const mappings = pendingMappings.value
  if (mappings.length === 0) return
  emit('apply-mappings', mappings.map(mapping => ({ ...mapping })))
  const targets = new Set(mappings.map(mapping => mapping.to))
  emit('update:modelValue', props.modelValue.filter(model => !targets.has(model)))
}

let syncGeneration = 0
onBeforeUnmount(() => { syncGeneration += 1 })
watch(() => [props.accountId, props.platform, props.platforms, props.syncCredentials, props.videoProvider], () => {
  observedModels.value = []
  recommendedMappings.value = []
  syncGeneration += 1
  isSyncingUpstream.value = false
})
const isGrok = computed(() => normalizedPlatforms.value.length === 1 && normalizedPlatforms.value[0] === 'grok')

const availableOptions = computed(() => {
  if (props.videoProvider || (isMultimodal.value && !props.suggestedModels)) {
    return Array.from(new Set([...observedModels.value, ...props.modelValue]), id => ({ value: id, label: id }))
  }
  if (props.suggestedModels) {
    return props.suggestedModels.map(model => ({ value: model, label: model }))
  }
  if (normalizedPlatforms.value.length === 0) {
    return allModels
  }

  const allowedModels = new Set<string>()
  for (const platform of normalizedPlatforms.value) {
    for (const model of getModelsByPlatform(platform)) {
      allowedModels.add(model)
    }
  }

  const options = Array.from(allowedModels, model => ({ value: model, label: model }))
  if (isGrok.value) {
    const existing = new Set(options.map(option => option.value))
    for (const id of [...observedModels.value, ...props.modelValue]) {
      if (!existing.has(id)) { options.push({ value: id, label: id }); existing.add(id) }
    }
  }
  return options
})

const filteredModels = computed(() => {
  const query = searchQuery.value.toLowerCase().trim()
  if (!query) return availableOptions.value
  return availableOptions.value.filter(
    m => m.value.toLowerCase().includes(query) || m.label.toLowerCase().includes(query)
  )
})

const toggleDropdown = () => {
  showDropdown.value = !showDropdown.value
  if (!showDropdown.value) searchQuery.value = ''
}

const removeModel = (model: string) => {
  emit('update:modelValue', props.modelValue.filter(m => m !== model))
}

const toggleModel = (model: string) => {
  if (props.modelValue.includes(model)) {
    removeModel(model)
  } else {
    emit('update:modelValue', [...props.modelValue, model])
  }
}

const copyModelId = async (model: string) => {
  await copyToClipboard(model)
}

const addCustom = () => {
  const model = customModel.value.trim()
  if (!model) return
  if (model.includes('*')) {
    const msg = t('admin.accounts.whitelistNoWildcard')
    customModelError.value = msg
    appStore.showInfo(msg)
    return
  }
  customModelError.value = ''
  if (props.modelValue.includes(model)) {
    appStore.showInfo(t('admin.accounts.modelExists'))
    return
  }
  const conflict = props.modelMappings?.find(mapping => mapping.from.trim() === model && mapping.to.trim() && mapping.to.trim() !== model)
  if (conflict) {
    appStore.showInfo(t('admin.accounts.modelMappingConflict', { from: model, to: conflict.to.trim() }))
    return
  }
  emit('update:modelValue', [...props.modelValue, model])
  customModel.value = ''
}

const handleEnter = () => {
  if (!isComposing.value) addCustom()
}

const fillRelated = () => {
  if (props.suggestedModels) {
    emit('update:modelValue', [...new Set([...props.modelValue, ...props.suggestedModels])])
    return
  }
  const newModels = [...props.modelValue]
  for (const platform of normalizedPlatforms.value) {
    for (const model of getModelsByPlatform(platform)) {
      if (!newModels.includes(model)) {
        newModels.push(model)
      }
    }
  }
  emit('update:modelValue', newModels)
}

const syncUpstreamModels = async () => {
  if (isSyncingUpstream.value) return
  if (!props.accountId && !props.syncCredentials) return

  isSyncingUpstream.value = true
  const generation = ++syncGeneration
  try {
    let result
    if (props.accountId) {
      result = await syncSavedAccountUpstreamModels(props.accountId)
    } else if (props.syncCredentials) {
      result = await syncUpstreamModelsPreview(props.syncCredentials)
    } else {
      return
    }

    if (generation !== syncGeneration) return
    const upstreamModels = result.models.map(model => model.trim()).filter(Boolean)
    if (upstreamModels.length === 0) {
      appStore.showInfo(t('admin.accounts.syncUpstreamModelsEmpty'))
      return
    }

    if (isMultimodal.value) {
      observedModels.value = upstreamModels
      recommendedMappings.value = Object.entries(result.recommended_mappings ?? {}).map(([from, to]) => ({ from, to }))
    }
    if (isGrok.value) {
      observedModels.value = upstreamModels
      appStore.showInfo(t('admin.accounts.grokCatalog.available', { count: upstreamModels.length }))
      return
    }
    const newModels = [...props.modelValue]
    let addedCount = 0
    for (const model of upstreamModels) {
      if (!newModels.includes(model)) {
        newModels.push(model)
        addedCount += 1
      }
    }

    emit('update:modelValue', newModels)
    if (addedCount > 0) {
      appStore.showSuccess(t('admin.accounts.syncUpstreamModelsSuccess', { count: addedCount, total: upstreamModels.length }))
    } else {
      appStore.showInfo(t('admin.accounts.syncUpstreamModelsNoChanges', { count: upstreamModels.length }))
    }
  } catch (error) {
    if (generation !== syncGeneration) return
    const message = error instanceof Error ? error.message : t('admin.accounts.syncUpstreamModelsFailed')
    appStore.showError(t('admin.accounts.syncUpstreamModelsError', { message }))
  } finally {
    if (generation === syncGeneration) isSyncingUpstream.value = false
  }
}

const clearAll = () => {
  emit('update:modelValue', [])
}

</script>
