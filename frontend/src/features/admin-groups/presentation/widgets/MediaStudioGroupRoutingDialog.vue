<template>
  <BaseDialog
    :show="visible"
    :title="t('admin.groups.mediaStudioRouting.title')"
    width="wide"
    @close="emit('close')"
  >
    <div class="space-y-5">
      <p class="text-sm text-gray-600 dark:text-gray-300">
        {{ t('admin.groups.mediaStudioRouting.description') }}
      </p>

      <section class="rounded-xl border border-gray-200 bg-gray-50 p-4 dark:border-dark-700 dark:bg-dark-800/70">
        <div class="mb-3">
          <h3 class="font-semibold text-gray-900 dark:text-white">
            {{ t('admin.groups.mediaStudioRouting.groupTitle') }}
          </h3>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.groups.mediaStudioRouting.groupHint') }}
          </p>
        </div>

        <div v-if="availableGroups().length === 0" class="text-sm text-gray-500 dark:text-gray-400">
          {{ t('admin.groups.mediaStudioRouting.noGroups') }}
        </div>

        <div v-else class="space-y-2">
          <div
            v-for="group in availableGroups()"
            :key="group.id"
            class="rounded-lg border border-gray-200 bg-white px-2.5 py-2 dark:border-dark-600 dark:bg-dark-900"
          >
            <div class="flex items-center gap-2">
              <input
                :checked="isSelected(group.id)"
                type="checkbox"
                class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500 dark:border-dark-500 dark:bg-dark-800"
                @change="toggleGroup(group)"
              />
              <div class="min-w-0 flex-1">
                <div class="truncate text-sm font-medium text-gray-900 dark:text-gray-100">{{ group.name }}</div>
                <div class="text-xs text-gray-500 dark:text-gray-400">{{ group.platform }} · #{{ group.id }}</div>
              </div>
              <button
                type="button"
                class="rounded p-1 text-gray-400 hover:bg-gray-100 hover:text-gray-700 disabled:opacity-30 dark:hover:bg-dark-700 dark:hover:text-gray-200"
                :disabled="!isSelected(group.id) || selectedIndex(group.id) === 0"
                :title="t('admin.groups.mediaStudioRouting.moveUp')"
                @click="moveGroup(group.id, -1)"
              >
                <Icon name="chevronUp" size="xs" />
              </button>
              <button
                type="button"
                class="rounded p-1 text-gray-400 hover:bg-gray-100 hover:text-gray-700 disabled:opacity-30 dark:hover:bg-dark-700 dark:hover:text-gray-200"
                :disabled="!isSelected(group.id) || selectedIndex(group.id) === selectedIds.length - 1"
                :title="t('admin.groups.mediaStudioRouting.moveDown')"
                @click="moveGroup(group.id, 1)"
              >
                <Icon name="chevronDown" size="xs" />
              </button>
            </div>

            <div v-if="isSelected(group.id)" class="mt-2 border-t border-gray-100 pt-2 dark:border-dark-700">
              <div class="mb-1 text-xs text-gray-500 dark:text-gray-400">
                {{ t('admin.groups.mediaStudioRouting.mediaType') }}
              </div>
              <div class="flex flex-wrap gap-1.5">
                <button
                  v-for="option in mediaTypeOptions"
                  :key="option.value"
                  type="button"
                  :disabled="isMediaTypeDisabledForGroup(group, option.value)"
                  :title="isMediaTypeDisabledForGroup(group, option.value) ? t('admin.groups.mediaStudioRouting.mediaTypeChatMultimodalDisabled') : ''"
                  class="inline-flex items-center gap-1 rounded-md border px-2 py-0.5 text-xs transition-colors disabled:cursor-not-allowed disabled:opacity-40"
                  :class="isMediaTypeEnabled(group.id, option.value)
                    ? 'border-primary-500 bg-primary-50 text-primary-700 dark:border-primary-400 dark:bg-primary-500/10 dark:text-primary-300'
                    : 'border-gray-200 text-gray-600 hover:bg-gray-50 dark:border-dark-600 dark:text-gray-300 dark:hover:bg-dark-800'"
                  @click="toggleMediaType(group, option.value)"
                >
                  <span>{{ t(option.labelKey) }}</span>
                  <span
                    v-if="isMediaTypeEnabled(group.id, option.value)"
                    class="rounded-full bg-primary-500/15 px-1 text-[10px] font-medium"
                  >
                    {{ (selectedModelsByType[group.id]?.[option.value] || []).length }}
                  </span>
                </button>
              </div>

              <div v-if="enabledTypesForGroup(group.id).length === 0" class="mt-2 text-xs text-amber-600 dark:text-amber-300">
                {{ t('admin.groups.mediaStudioRouting.mediaTypeRequired') }}
              </div>
              <template v-else>
                <div
                  v-if="enabledTypesForGroup(group.id).length > 1"
                  class="mt-2 flex flex-wrap gap-1 border-b border-gray-100 pb-1.5 dark:border-dark-700"
                >
                  <button
                    v-for="mediaType in enabledTypesForGroup(group.id)"
                    :key="`tab-${mediaType}`"
                    type="button"
                    class="rounded-md px-2 py-0.5 text-[11px] font-medium transition-colors"
                    :class="activeMediaType(group.id) === mediaType
                      ? 'bg-primary-500 text-white'
                      : 'text-gray-500 hover:bg-gray-100 dark:text-gray-400 dark:hover:bg-dark-800'"
                    @click="activeMediaTypes[group.id] = mediaType"
                  >
                    {{ t(mediaTypeLabelKey(mediaType)) }}
                  </button>
                </div>

                <div class="mb-1 mt-2 text-xs text-gray-500 dark:text-gray-400">
                  {{ t('admin.groups.mediaStudioRouting.modelsHint') }}
                </div>
                <div v-if="loadingModelGroupIds.has(group.id)" class="text-xs text-gray-500 dark:text-gray-400">
                  {{ t('admin.groups.mediaStudioRouting.loadingModels') }}
                </div>
                <div v-else-if="availableModels(group.id, activeMediaType(group.id)).length === 0" class="text-xs text-amber-600 dark:text-amber-300">
                  {{ t('admin.groups.mediaStudioRouting.noModels') }}
                </div>
                <div v-else class="max-h-40 space-y-1 overflow-y-auto pr-1">
                  <label
                    v-for="model in availableModels(group.id, activeMediaType(group.id))"
                    :key="model"
                    class="flex cursor-pointer items-center gap-2 rounded-md px-1.5 py-1 text-xs text-gray-700 hover:bg-gray-50 dark:text-gray-300 dark:hover:bg-dark-800"
                  >
                    <input
                      :checked="isModelSelected(group.id, activeMediaType(group.id), model)"
                      type="checkbox"
                      class="h-3.5 w-3.5 rounded border-gray-300 text-primary-600 focus:ring-primary-500 dark:border-dark-500 dark:bg-dark-800"
                      @change="toggleModel(group.id, activeMediaType(group.id), model)"
                    />
                    <span class="min-w-0 truncate font-mono">{{ model }}</span>
                  </label>
                </div>
              </template>
            </div>
          </div>
        </div>

        <div class="mt-3 text-xs text-gray-500 dark:text-gray-400">
          {{ t('admin.groups.mediaStudioRouting.selectedCount', { count: selectedIds.length }) }}
        </div>
      </section>

      <div v-if="errorMessage" class="rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-700 dark:border-red-500/30 dark:bg-red-500/10 dark:text-red-200">
        {{ errorMessage }}
      </div>
    </div>

    <template #footer>
      <div class="flex justify-end gap-3">
        <button type="button" class="btn btn-secondary" @click="emit('close')">
          {{ t('common.cancel') }}
        </button>
        <button type="button" class="btn btn-primary" :disabled="loading || saving" @click="save">
          <Icon v-if="saving" name="refresh" size="sm" class="mr-2 animate-spin" />
          {{ saving ? t('common.saving') : t('common.save') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/common/widgets/feedback/BaseDialog.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import {
  getAllIncludingInactive,
  getMediaStudioModels,
} from '@/features/admin-groups/data/datasources/adminGroupQueries'
import {
  getMediaStudioGroupRoutes,
  saveMediaStudioGroupRoutes,
  type MediaStudioGroupMediaType,
  type MediaStudioGroupRoutes,
} from '@/features/admin-groups/data/datasources/mediaStudioGroupRouteDatasource'
import type { AdminGroup } from '@/features/admin-groups/data/dtos/adminGroupDtos'
import {
  isMediaStudioAudioModel,
  isMediaStudioImageModel,
  isMediaStudioVideoModel,
} from '@/features/custom-model-config/domain/services/modelCapabilityService'

const props = defineProps<{ visible: boolean }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const { t } = useI18n()

const groups = ref<AdminGroup[]>([])
const loading = ref(false)
const saving = ref(false)
const errorMessage = ref('')
const modelCandidates = ref<Map<number, string[]>>(new Map())
const loadingModelGroupIds = ref<Set<number>>(new Set())
const selectedIds = ref<number[]>([])
const selectedMediaTypes = reactive<Record<number, MediaStudioGroupMediaType[]>>({})
const activeMediaTypes = reactive<Record<number, MediaStudioGroupMediaType>>({})
const selectedModelsByType = reactive<Record<number, Partial<Record<MediaStudioGroupMediaType, string[]>>>>({})

const mediaTypeOptions: Array<{
  value: MediaStudioGroupMediaType
  labelKey: string
}> = [
  { value: 'image', labelKey: 'admin.groups.mediaStudioRouting.mediaTypeImage' },
  { value: 'video', labelKey: 'admin.groups.mediaStudioRouting.mediaTypeVideo' },
  { value: 'audio', labelKey: 'admin.groups.mediaStudioRouting.mediaTypeAudio' },
  { value: 'chat', labelKey: 'admin.groups.mediaStudioRouting.mediaTypeChat' },
]

function mediaTypeLabelKey(value: MediaStudioGroupMediaType): string {
  return mediaTypeOptions.find(option => option.value === value)?.labelKey ?? 'admin.groups.mediaStudioRouting.mediaTypeImage'
}

function normalizeMediaType(value: unknown): MediaStudioGroupMediaType | '' {
  return value === 'image' || value === 'video' || value === 'audio' || value === 'chat' ? value : ''
}

function isMediaTypeDisabledForGroup(group: AdminGroup, mediaType: MediaStudioGroupMediaType): boolean {
  return mediaType === 'chat' && group.platform === 'multimodal'
}

function modelMatchesMediaType(model: string, mediaType: MediaStudioGroupMediaType): boolean {
  if (mediaType === 'image') return isMediaStudioImageModel(model)
  if (mediaType === 'video') return isMediaStudioVideoModel(model)
  if (mediaType === 'audio') return isMediaStudioAudioModel(model)
  return !isMediaStudioImageModel(model) && !isMediaStudioVideoModel(model) && !isMediaStudioAudioModel(model)
}

function availableGroups(): AdminGroup[] {
  return groups.value.filter(group => group.status === 'active')
}

function isSelected(id: number): boolean {
  return selectedIds.value.includes(id)
}

function selectedIndex(id: number): number {
  return selectedIds.value.indexOf(id)
}

function enabledTypesForGroup(groupId: number): MediaStudioGroupMediaType[] {
  return selectedMediaTypes[groupId] || []
}

function isMediaTypeEnabled(groupId: number, mediaType: MediaStudioGroupMediaType): boolean {
  return enabledTypesForGroup(groupId).includes(mediaType)
}

function activeMediaType(groupId: number): MediaStudioGroupMediaType {
  const enabled = enabledTypesForGroup(groupId)
  const current = activeMediaTypes[groupId]
  if (current && enabled.includes(current)) return current
  return enabled[0] || 'image'
}

async function toggleGroup(group: AdminGroup): Promise<void> {
  const index = selectedIndex(group.id)
  if (index >= 0) {
    selectedIds.value.splice(index, 1)
    delete selectedMediaTypes[group.id]
    delete activeMediaTypes[group.id]
    delete selectedModelsByType[group.id]
  } else {
    selectedIds.value.push(group.id)
    selectedMediaTypes[group.id] = []
    selectedModelsByType[group.id] = {}
    await loadGroupModels(group)
  }
}

function moveGroup(id: number, offset: number): void {
  const index = selectedIndex(id)
  const nextIndex = index + offset
  if (index < 0 || nextIndex < 0 || nextIndex >= selectedIds.value.length) return
  const [item] = selectedIds.value.splice(index, 1)
  selectedIds.value.splice(nextIndex, 0, item)
}

function applyRoutes(routes: MediaStudioGroupRoutes): void {
  const selectableIds = new Set(availableGroups().map(group => group.id))
  const validRoutes = routes.filter(entry => selectableIds.has(entry.group_id))
  const orderedGroupIDs: number[] = []
  for (const key of Object.keys(selectedMediaTypes)) delete selectedMediaTypes[Number(key)]
  for (const key of Object.keys(activeMediaTypes)) delete activeMediaTypes[Number(key)]
  for (const key of Object.keys(selectedModelsByType)) delete selectedModelsByType[Number(key)]

  for (const entry of validRoutes) {
    if (!orderedGroupIDs.includes(entry.group_id)) {
      orderedGroupIDs.push(entry.group_id)
      selectedMediaTypes[entry.group_id] = []
      selectedModelsByType[entry.group_id] = {}
    }
    const mediaType = normalizeMediaType(entry.media_type)
    if (!mediaType) continue
    if (!selectedMediaTypes[entry.group_id].includes(mediaType)) {
      selectedMediaTypes[entry.group_id].push(mediaType)
    }
    selectedModelsByType[entry.group_id][mediaType] = [...(entry.models || [])]
    if (!activeMediaTypes[entry.group_id]) activeMediaTypes[entry.group_id] = mediaType
  }
  selectedIds.value = orderedGroupIDs
}

function buildRoutes(): MediaStudioGroupRoutes {
  const built: MediaStudioGroupRoutes = []
  let priority = 0
  for (const group_id of selectedIds.value) {
    for (const media_type of enabledTypesForGroup(group_id)) {
      built.push({
        group_id,
        media_type,
        priority: priority++,
        enabled: true,
        models: selectedModelsByType[group_id]?.[media_type] || [],
      })
    }
  }
  return built
}

function toggleMediaType(group: AdminGroup, mediaType: MediaStudioGroupMediaType): void {
  if (isMediaTypeDisabledForGroup(group, mediaType)) return
  const current = enabledTypesForGroup(group.id)
  if (current.includes(mediaType)) {
    selectedMediaTypes[group.id] = current.filter(item => item !== mediaType)
    if (selectedModelsByType[group.id]) delete selectedModelsByType[group.id][mediaType]
    if (activeMediaTypes[group.id] === mediaType) {
      activeMediaTypes[group.id] = selectedMediaTypes[group.id][0] || 'image'
    }
    return
  }
  selectedMediaTypes[group.id] = [...current, mediaType]
  if (!selectedModelsByType[group.id]) selectedModelsByType[group.id] = {}
  if (!selectedModelsByType[group.id][mediaType]) selectedModelsByType[group.id][mediaType] = []
  activeMediaTypes[group.id] = mediaType
}

function availableModels(groupId: number, mediaType: MediaStudioGroupMediaType): string[] {
  const candidates = modelCandidates.value.get(groupId) || []
  const configured = selectedModelsByType[groupId]?.[mediaType] || []
  const matched = candidates.filter(model => modelMatchesMediaType(model, mediaType))
  return [...new Set([...matched, ...configured])]
}

function isModelSelected(groupId: number, mediaType: MediaStudioGroupMediaType, model: string): boolean {
  return (selectedModelsByType[groupId]?.[mediaType] || []).includes(model)
}

function toggleModel(groupId: number, mediaType: MediaStudioGroupMediaType, model: string): void {
  if (!selectedModelsByType[groupId]) selectedModelsByType[groupId] = {}
  const current = selectedModelsByType[groupId][mediaType] || []
  selectedModelsByType[groupId][mediaType] = current.includes(model)
    ? current.filter(item => item !== model)
    : [...current, model]
}

async function loadGroupModels(group: AdminGroup): Promise<void> {
  if (modelCandidates.value.has(group.id) || loadingModelGroupIds.value.has(group.id)) return
  loadingModelGroupIds.value = new Set([...loadingModelGroupIds.value, group.id])
  try {
    const models = await getMediaStudioModels(group.id, group.platform)
    const next = new Map(modelCandidates.value)
    next.set(group.id, models)
    modelCandidates.value = next
  } finally {
    const nextLoading = new Set(loadingModelGroupIds.value)
    nextLoading.delete(group.id)
    loadingModelGroupIds.value = nextLoading
  }
}

async function load(): Promise<void> {
  loading.value = true
  errorMessage.value = ''
  try {
    const [allGroups, routes] = await Promise.all([
      getAllIncludingInactive(),
      getMediaStudioGroupRoutes(),
    ])
    groups.value = allGroups
    applyRoutes(routes)
    const selectedGroupIds = new Set(selectedIds.value)
    await Promise.all(
      allGroups
        .filter(group => selectedGroupIds.has(group.id))
        .map(group => loadGroupModels(group)),
    )
  } catch (error) {
    errorMessage.value = error instanceof Error ? error.message : t('admin.groups.mediaStudioRouting.loadFailed')
  } finally {
    loading.value = false
  }
}

async function save(): Promise<void> {
  saving.value = true
  errorMessage.value = ''
  try {
    const missingMediaTypes = selectedIds.value.some(groupId => enabledTypesForGroup(groupId).length === 0)
    if (missingMediaTypes) {
      errorMessage.value = t('admin.groups.mediaStudioRouting.mediaTypeRequired')
      return
    }
    const missingModels = selectedIds.value.some(groupId =>
      enabledTypesForGroup(groupId).some(mediaType => (selectedModelsByType[groupId]?.[mediaType] || []).length === 0),
    )
    if (missingModels) {
      errorMessage.value = t('admin.groups.mediaStudioRouting.modelRequired')
      return
    }
    await saveMediaStudioGroupRoutes(buildRoutes())
    emit('saved')
    emit('close')
  } catch (error) {
    errorMessage.value = error instanceof Error ? error.message : t('admin.groups.mediaStudioRouting.saveFailed')
  } finally {
    saving.value = false
  }
}

watch(
  () => props.visible,
  (visible) => {
    if (visible) void load()
  },
)
</script>
