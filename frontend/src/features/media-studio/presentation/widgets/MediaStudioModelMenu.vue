<template>
  <div class="relative">
    <button
      ref="triggerRef"
      type="button"
      class="ms-model-trigger"
      :class="isLockedSingleOption ? 'cursor-default opacity-85' : ''"
      :aria-expanded="menuOpen"
      :disabled="isLockedSingleOption"
      :title="isLockedSingleOption ? t('mediaStudio.composer.modelLockedHint') : (model || t('mediaStudio.composer.selectModel'))"
      data-testid="model-menu-trigger"
      @click="toggleMenu"
    >
      <span class="ms-model-dot" :class="modeDotClass(selectedModeId)"></span>
      <span class="max-w-[10rem] truncate font-mono text-xs font-semibold text-gray-900 dark:text-white">
        {{ model || t('mediaStudio.composer.selectModel') }}
      </span>
      <span
        v-if="activeTriggerPriceOrRate"
        class="hidden rounded-full bg-primary-50 px-1.5 py-0.5 font-mono text-[10px] font-medium text-primary-700 sm:inline-flex dark:bg-primary-500/15 dark:text-primary-300"
      >
        {{ activeTriggerPriceOrRate }}
      </span>
      <Icon v-if="isLockedSingleOption" name="lock" size="xs" class="text-primary-500" />
      <Icon v-else :name="menuOpen ? 'chevronUp' : 'chevronDown'" size="xs" class="text-gray-400" />
    </button>

    <div
      v-if="menuOpen"
      ref="menuRef"
      class="absolute z-40 w-[min(22rem,calc(100vw-1.5rem))] overflow-hidden rounded-2xl border border-gray-200 bg-white shadow-xl shadow-gray-900/15 dark:border-dark-700 dark:bg-dark-900 dark:shadow-black/40"
      :class="placement === 'top-left' ? 'bottom-11 left-0' : 'right-0 top-11'"
      data-testid="model-menu-popover"
    >
      <!-- STEP 1: Pick Model (shows rate multiplier range + image per-shot price) -->
      <template v-if="menuStep === 'model'">
        <div class="border-b border-gray-100 p-2 dark:border-dark-800">
          <div class="flex items-center gap-1.5 rounded-xl border border-gray-200 bg-gray-50 px-2.5 py-1.5 dark:border-dark-700 dark:bg-dark-800">
            <Icon name="search" size="xs" class="shrink-0 text-gray-400" />
            <input
              v-model="searchQuery"
              type="text"
              class="w-full bg-transparent text-xs text-gray-800 outline-none placeholder:text-gray-400 dark:text-gray-100 dark:placeholder:text-gray-500"
              :placeholder="t('mediaStudio.composer.searchModels')"
            />
          </div>
        </div>

        <div class="max-h-80 overflow-y-auto p-1.5">
          <p v-if="loadingModels && modelEntries.length === 0" class="px-2.5 py-4 text-center text-xs text-gray-500 dark:text-gray-400">
            {{ t('mediaStudio.composer.loadingModels') }}
          </p>

          <template v-else-if="filteredModelEntries.length > 0">
            <button
              v-for="entry in filteredModelEntries"
              :key="`${entry.mediaType}:${entry.modelId}`"
              type="button"
              class="flex w-full items-center justify-between gap-2 rounded-xl px-2.5 py-2 text-left transition-colors"
              :class="isEntryCurrentModel(entry)
                ? 'bg-primary-50/90 text-primary-800 dark:bg-primary-500/15 dark:text-primary-200'
                : 'text-gray-700 hover:bg-gray-50 dark:text-gray-200 dark:hover:bg-dark-800'"
              :data-testid="`model-option-${entry.mediaType}-${entry.modelId}`"
              @click="openGroupSubmenu(entry)"
            >
              <div class="min-w-0 flex-1">
                <div class="flex items-center gap-1.5">
                  <Icon :name="modeIcon(entry.mediaType)" size="xs" class="shrink-0 opacity-75" />
                  <span class="truncate font-mono text-xs font-semibold">{{ entry.modelId }}</span>
                  <span
                    class="shrink-0 rounded-full px-1.5 py-0.5 text-[10px] font-medium"
                    :class="modeBadgeClass(entry.mediaType)"
                  >
                    {{ t(`mediaStudio.modeItems.${entry.mediaType}.shortTitle`) }}
                  </span>
                </div>
                <div class="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-0.5 pl-5 text-[11px] text-gray-500 dark:text-gray-400">
                  <span class="font-mono text-primary-700 dark:text-primary-300">
                    {{ t('mediaStudio.composer.rateRange', { range: entry.multiplierRange }) }}
                  </span>
                  <span
                    v-if="entry.mediaType === 'image' && entry.imagePriceRange"
                    class="font-mono text-amber-700 dark:text-amber-300"
                  >
                    {{ entry.imagePriceRange }}
                  </span>
                  <span class="opacity-75">
                    {{ t('mediaStudio.composer.groupCount', { count: entry.groups.length }) }}
                  </span>
                </div>
              </div>
              <div class="flex shrink-0 items-center gap-1">
                <Icon
                  v-if="isEntryCurrentModel(entry)"
                  name="check"
                  size="xs"
                  class="text-primary-500"
                />
                <Icon name="chevronRight" size="xs" class="text-gray-400" />
              </div>
            </button>
          </template>

          <p v-else-if="searchQuery.trim()" class="px-2.5 py-4 text-center text-xs text-gray-400">
            {{ t('mediaStudio.composer.noMatchingModels') }}
          </p>

          <div v-else class="space-y-2 px-2 py-2">
            <p class="text-xs leading-5 text-gray-500 dark:text-gray-400">
              {{ groupLoadError || (modelSelectionLocked ? t('mediaStudio.composer.modelLockedEmpty') : t('mediaStudio.composer.manualModelHint')) }}
            </p>
            <template v-if="!modelSelectionLocked && groupOptions.length > 0">
              <input
                v-model="manualModelInput"
                type="text"
                class="h-8 w-full min-w-0 rounded-lg border border-gray-200 bg-white px-2.5 text-xs text-gray-800 outline-none focus:border-primary-400 dark:border-dark-700 dark:bg-dark-800 dark:text-gray-100"
                :placeholder="t('mediaStudio.composer.model')"
                @keydown.enter.prevent="applyManualModel"
              />
              <button
                type="button"
                class="w-full rounded-lg bg-primary-500 px-3 py-1.5 text-xs font-medium text-white transition-colors hover:bg-primary-600 disabled:cursor-not-allowed disabled:opacity-40"
                :disabled="!manualModelInput.trim()"
                @click="applyManualModel"
              >
                {{ t('mediaStudio.composer.applyModel') }}
              </button>
            </template>
          </div>
        </div>

        <div class="border-t border-gray-100 bg-gray-50/70 px-3 py-1.5 text-[11px] text-gray-400 dark:border-dark-800 dark:bg-dark-800/50 dark:text-gray-500">
          {{ t('mediaStudio.composer.autoSwitchModeHint') }}
        </div>
      </template>

      <!-- STEP 2: Group submenu for the chosen model (detailed rate multiplier + per-image price) -->
      <template v-else-if="pendingModelEntry">
        <div class="flex items-center gap-2 border-b border-gray-100 px-2.5 py-2 dark:border-dark-800">
          <button
            type="button"
            class="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-lg text-gray-500 transition-colors hover:bg-gray-100 hover:text-gray-900 dark:text-gray-400 dark:hover:bg-dark-800 dark:hover:text-white"
            :aria-label="t('common.back')"
            data-testid="model-menu-back"
            @click="menuStep = 'model'"
          >
            <Icon name="chevronLeft" size="xs" />
          </button>
          <div class="min-w-0 flex-1">
            <div class="flex items-center gap-1.5">
              <span class="truncate font-mono text-xs font-semibold text-gray-900 dark:text-white">
                {{ pendingModelEntry.modelId }}
              </span>
              <span
                class="shrink-0 rounded-full px-1.5 py-0.5 text-[10px] font-medium"
                :class="modeBadgeClass(pendingModelEntry.mediaType)"
              >
                {{ t(`mediaStudio.modeItems.${pendingModelEntry.mediaType}.shortTitle`) }}
              </span>
            </div>
            <p class="text-[11px] text-gray-400 dark:text-gray-500">
              {{ t('mediaStudio.composer.selectGroupForModel') }}
            </p>
          </div>
        </div>

        <div class="max-h-72 space-y-1 overflow-y-auto p-1.5" data-testid="model-group-submenu">
          <button
            v-for="group in pendingModelEntry.groups"
            :key="`${group.groupId}-${pendingModelEntry.mediaType}`"
            type="button"
            class="flex w-full items-center justify-between gap-2 rounded-xl border px-2.5 py-2 text-left transition-colors"
            :class="isCurrentSelection(group.groupId, pendingModelEntry.mediaType, pendingModelEntry.modelId)
              ? 'border-primary-400 bg-primary-50/90 text-primary-800 dark:border-primary-500/50 dark:bg-primary-500/15 dark:text-primary-200'
              : 'border-transparent text-gray-700 hover:bg-gray-50 dark:text-gray-200 dark:hover:bg-dark-800'"
            :data-testid="`model-group-option-${group.groupId}`"
            @click="chooseGroupForModel(group.groupId)"
          >
            <div class="min-w-0 flex-1">
              <div class="flex items-center gap-1.5">
                <span class="truncate text-xs font-semibold">{{ group.groupName }}</span>
                <span class="shrink-0 rounded bg-gray-100 px-1.5 py-0.5 text-[10px] text-gray-500 dark:bg-dark-800 dark:text-gray-400">
                  {{ group.platform }}
                </span>
              </div>
              <div class="mt-1 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[11px]">
                <span class="rounded-full bg-primary-500/10 px-1.5 py-0.5 font-mono font-semibold text-primary-700 dark:text-primary-300">
                  {{ t('mediaStudio.composer.rateDetail', { rate: formatMediaStudioMultiplier(group.rateMultiplier) }) }}
                </span>
                <span
                  v-if="pendingModelEntry.mediaType === 'image' && group.imagePriceDetail"
                  class="font-mono text-amber-700 dark:text-amber-300"
                >
                  {{ group.imagePriceDetail }}
                </span>
              </div>
            </div>
            <Icon
              v-if="isCurrentSelection(group.groupId, pendingModelEntry.mediaType, pendingModelEntry.modelId)"
              name="check"
              size="sm"
              class="shrink-0 text-primary-500"
            />
          </button>
        </div>
      </template>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import type {
  MediaStudioGroupOption,
  MediaStudioImagePricing,
} from '@/features/media-studio/data/datasources/mediaStudioDatasource'
import type { MediaStudioModelOption } from '@/features/media-studio/presentation/composables/useMediaStudioController'
import type { MediaStudioModeId } from '@/features/media-studio/presentation/composables/useMediaStudioPreview'
import {
  formatMediaStudioImagePriceRange,
  formatMediaStudioImageTierBreakdown,
  formatMediaStudioMultiplier,
  formatMediaStudioMultiplierRange,
} from '@/features/media-studio/presentation/utils/mediaStudioFormatters'

interface ModelGroupDetail {
  groupId: number
  groupName: string
  platform: string
  rateMultiplier: number
  imagePricing?: MediaStudioImagePricing
  imagePriceDetail: string
}

interface UnifiedModelEntry {
  modelId: string
  mediaType: MediaStudioModeId
  groups: ModelGroupDetail[]
  multiplierRange: string
  imagePriceRange: string
}

const props = withDefaults(defineProps<{
  selectedModeId: MediaStudioModeId
  selectedGroupId: number
  model: string
  modelSelectionLocked: boolean
  chatgptAppImages?: boolean
  allGroupOptions?: MediaStudioGroupOption[]
  groupOptions: MediaStudioGroupOption[]
  groupLoadError: string
  modelOptions: MediaStudioModelOption[]
  loadingModels: boolean
  placement?: 'bottom-right' | 'top-left'
}>(), {
  allGroupOptions: () => [],
  placement: 'bottom-right',
})

const emit = defineEmits<{
  'update:selectedGroupId': [value: number]
  'update:model': [value: string]
  selectTarget: [payload: { groupId: number; mediaType: MediaStudioModeId; modelId: string }]
}>()

const { t } = useI18n()
const menuOpen = ref(false)
const menuStep = ref<'model' | 'group'>('model')
const pendingModelKey = ref('')
const searchQuery = ref('')
const manualModelInput = ref('')
const menuRef = ref<HTMLElement | null>(null)
const triggerRef = ref<HTMLButtonElement | null>(null)

const effectiveGroups = computed<MediaStudioGroupOption[]>(() => (
  props.allGroupOptions.length > 0 ? props.allGroupOptions : props.groupOptions
))

const modelEntries = computed<UnifiedModelEntry[]>(() => {
  const map = new Map<string, {
    modelId: string
    mediaType: MediaStudioModeId
    groups: ModelGroupDetail[]
    pricings: MediaStudioImagePricing[]
  }>()

  for (const group of effectiveGroups.value) {
    if (group.media_type !== 'image' && group.media_type !== 'video' && group.media_type !== 'chat') continue
    const isCurrent = group.group_id === props.selectedGroupId && group.media_type === props.selectedModeId
    const runtimeIds = isCurrent ? props.modelOptions.map(option => option.id) : []
    const configuredIds = group.models ?? []
    const mergedModels = [...new Set([...runtimeIds, ...configuredIds].filter(Boolean))]
    const multiplier = typeof group.rate_multiplier === 'number' && group.rate_multiplier > 0
      ? group.rate_multiplier
      : 1

    for (const modelId of mergedModels) {
      const key = `${group.media_type}:${modelId}`
      let entry = map.get(key)
      if (!entry) {
        entry = { modelId, mediaType: group.media_type, groups: [], pricings: [] }
        map.set(key, entry)
      }
      if (entry.groups.some(item => item.groupId === group.group_id)) continue
      const imgPricing = group.image_pricing?.[modelId]
      if (imgPricing) entry.pricings.push(imgPricing)
      const tierDetail = formatMediaStudioImageTierBreakdown(imgPricing)
      const singleRange = imgPricing ? formatMediaStudioImagePriceRange([imgPricing], t('mediaStudio.composer.perImageSuffix')) : ''
      entry.groups.push({
        groupId: group.group_id,
        groupName: group.group_name,
        platform: group.platform,
        rateMultiplier: multiplier,
        imagePricing: imgPricing,
        imagePriceDetail: tierDetail || singleRange,
      })
    }
  }

  const list: UnifiedModelEntry[] = Array.from(map.values()).map((entry) => {
    const sortedGroups = [...entry.groups].sort((a, b) => a.rateMultiplier - b.rateMultiplier)
    return {
      modelId: entry.modelId,
      mediaType: entry.mediaType,
      groups: sortedGroups,
      multiplierRange: formatMediaStudioMultiplierRange(sortedGroups.map(g => g.rateMultiplier)),
      imagePriceRange: entry.mediaType === 'image'
        ? formatMediaStudioImagePriceRange(entry.pricings, t('mediaStudio.composer.perImageSuffix'))
        : '',
    }
  })

  return list.sort((a, b) => {
    const aCur = a.mediaType === props.selectedModeId ? 0 : 1
    const bCur = b.mediaType === props.selectedModeId ? 0 : 1
    if (aCur !== bCur) return aCur - bCur
    return a.modelId.localeCompare(b.modelId)
  })
})

const filteredModelEntries = computed(() => {
  const query = searchQuery.value.trim().toLowerCase()
  if (!query) return modelEntries.value
  return modelEntries.value.filter((entry) => (
    entry.modelId.toLowerCase().includes(query) ||
    entry.mediaType.toLowerCase().includes(query) ||
    entry.groups.some(g => g.groupName.toLowerCase().includes(query) || g.platform.toLowerCase().includes(query))
  ))
})

const pendingModelEntry = computed(() => (
  modelEntries.value.find(entry => `${entry.mediaType}:${entry.modelId}` === pendingModelKey.value) ?? null
))

const isLockedSingleOption = computed(() => (
  props.modelSelectionLocked &&
  modelEntries.value.length <= 1 &&
  (modelEntries.value[0]?.groups.length ?? 0) <= 1 &&
  !props.loadingModels &&
  Boolean(props.model)
))

const activeTriggerPriceOrRate = computed(() => {
  const group = props.groupOptions.find(item => item.group_id === props.selectedGroupId)
  if (!group) return ''
  if (props.selectedModeId === 'image') {
    const pricing = group.image_pricing?.[props.model]
    if (pricing) {
      const priceText = formatMediaStudioImagePriceRange([pricing], t('mediaStudio.composer.perImageSuffix'))
      if (priceText) return priceText
    }
  }
  const mult = typeof group.rate_multiplier === 'number' && group.rate_multiplier > 0 ? group.rate_multiplier : 1
  return formatMediaStudioMultiplier(mult)
})

function isEntryCurrentModel(entry: UnifiedModelEntry): boolean {
  return entry.mediaType === props.selectedModeId && entry.modelId === props.model
}

function isCurrentSelection(groupId: number, mediaType: MediaStudioModeId, modelId: string): boolean {
  return groupId === props.selectedGroupId && mediaType === props.selectedModeId && modelId === props.model
}

function modeIcon(mode: MediaStudioModeId): 'grid' | 'play' | 'chatBubble' {
  if (mode === 'video') return 'play'
  if (mode === 'chat') return 'chatBubble'
  return 'grid'
}

function modeDotClass(mode: MediaStudioModeId): string {
  if (mode === 'video') return 'bg-violet-500'
  if (mode === 'chat') return 'bg-sky-500'
  return 'bg-primary-500'
}

function modeBadgeClass(mode: MediaStudioModeId): string {
  if (mode === 'video') return 'bg-violet-50 text-violet-700 dark:bg-violet-500/15 dark:text-violet-300'
  if (mode === 'chat') return 'bg-sky-50 text-sky-700 dark:bg-sky-500/15 dark:text-sky-300'
  return 'bg-primary-50 text-primary-700 dark:bg-primary-500/15 dark:text-primary-300'
}

function toggleMenu() {
  if (isLockedSingleOption.value) return
  menuOpen.value = !menuOpen.value
  if (!menuOpen.value) return
  menuStep.value = 'model'
  pendingModelKey.value = ''
  searchQuery.value = ''
  manualModelInput.value = props.model
}

function openGroupSubmenu(entry: UnifiedModelEntry) {
  pendingModelKey.value = `${entry.mediaType}:${entry.modelId}`
  menuStep.value = 'group'
}

function chooseGroupForModel(groupId: number) {
  const entry = pendingModelEntry.value
  if (!entry) return
  emit('selectTarget', {
    groupId,
    mediaType: entry.mediaType,
    modelId: entry.modelId,
  })
  menuOpen.value = false
  menuStep.value = 'model'
}

function applyManualModel() {
  if (props.modelSelectionLocked) return
  const value = manualModelInput.value.trim()
  if (!value) return
  emit('update:model', value)
  menuOpen.value = false
}

function closeOnOutsidePointer(event: PointerEvent) {
  const target = event.target
  if (!(target instanceof Node)) return
  if (menuRef.value?.contains(target) || triggerRef.value?.contains(target)) return
  menuOpen.value = false
}

function closeOnEscape(event: KeyboardEvent) {
  if (event.key === 'Escape') menuOpen.value = false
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

<style scoped>
.ms-model-trigger {
  @apply inline-flex h-9 items-center gap-1.5 rounded-xl border border-gray-200 bg-white/90 px-2.5 text-xs font-medium text-gray-700 shadow-sm backdrop-blur transition-colors;
  @apply hover:border-primary-300 hover:bg-primary-50/50 dark:border-dark-700 dark:bg-dark-900/90 dark:text-gray-200 dark:hover:border-primary-500/40 dark:hover:bg-dark-800;
}

.ms-model-dot {
  @apply inline-block h-2 w-2 shrink-0 rounded-full;
}
</style>
