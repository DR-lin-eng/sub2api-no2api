<template>
  <div class="command-bar" :class="{ 'command-bar--video': selectedModeId === 'video' }">
    <!-- Left: Studio / Gallery & Session history menu -->
    <div class="relative inline-block shrink-0">
      <button
        ref="menuTriggerRef"
        type="button"
        class="command-bar__trigger"
        :aria-expanded="menuOpen"
        aria-haspopup="menu"
        @click="toggleMenu"
      >
        <Icon name="menu" size="sm" />
        <span>{{ currentViewLabel }}</span>
        <span class="command-bar__badge">{{ sessions.length }}</span>
        <Icon name="chevronDown" size="xs" />
      </button>

      <div v-if="menuOpen" ref="menuRef" class="command-bar__panel" role="menu">
        <button
          v-for="option in viewOptions"
          :key="option.value"
          type="button"
          role="menuitemradio"
          :aria-checked="option.value === modelValue"
          class="command-bar__item"
          :class="{ 'is-active': option.value === modelValue }"
          @click="handleSelectView(option.value)"
        >
          <Icon :name="option.icon" size="sm" />
          <span class="command-bar__item-label">{{ option.label }}</span>
          <span v-if="option.value === 'gallery' && galleryCount > 0" class="command-bar__badge">
            {{ galleryCount }}
          </span>
          <Icon v-else-if="option.value === modelValue" name="check" size="xs" />
        </button>

        <div class="command-bar__divider" role="presentation"></div>

        <MediaStudioSessionList
          :sessions="sessions"
          :active-id="activeSessionId"
          @select="handleSelect"
          @remove="handleRemove"
        />

        <div class="command-bar__divider" role="presentation"></div>

        <button type="button" class="command-bar__item is-primary" @click="handleNewConversation">
          <Icon name="plus" size="sm" />
          <span class="command-bar__item-label">{{ t('mediaStudio.session.new') }}</span>
        </button>
      </div>
    </div>

    <!-- Center: Mode Switcher (Image / Video / Chat) -->
    <div
      v-if="modelValue === 'studio' && modes.length > 0"
      class="command-bar__modes"
      role="tablist"
      data-testid="mode-segmented-control"
    >
      <button
        v-for="modeItem in modes"
        :key="modeItem.id"
        type="button"
        role="tab"
        :aria-selected="modeItem.id === selectedModeId"
        :disabled="!modeItem.available"
        :title="!modeItem.available ? t('mediaStudio.modeItems.disabled') : t(`mediaStudio.modeItems.${modeItem.id}.title`)"
        class="command-bar__mode-tab"
        :class="modeItem.id === selectedModeId ? 'is-active' : ''"
        :data-testid="`mode-tab-${modeItem.id}`"
        @click="emit('selectMode', modeItem.id)"
      >
        <Icon :name="modeItem.iconName" size="xs" />
        <span>{{ t(`mediaStudio.modeItems.${modeItem.id}.shortTitle`) }}</span>
      </button>
    </div>

    <!-- Right: Unified Model Switcher (auto-switches mode when selecting an image/video/chat model) -->
    <div v-if="modelValue === 'studio'" class="command-bar__model ml-auto shrink-0">
      <MediaStudioModelMenu
        :selected-mode-id="selectedModeId"
        :selected-group-id="selectedGroupId"
        :model="model"
        :model-selection-locked="modelSelectionLocked"
        :chatgpt-app-images="chatgptAppImages"
        :all-group-options="allGroupOptions"
        :group-options="groupOptions"
        :group-load-error="groupLoadError"
        :model-options="modelOptions"
        :loading-models="loadingModels"
        placement="bottom-right"
        @update:selected-group-id="emit('update:selectedGroupId', $event)"
        @update:model="emit('update:model', $event)"
        @select-target="emit('selectModelTarget', $event)"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import MediaStudioModelMenu from '@/features/media-studio/presentation/widgets/MediaStudioModelMenu.vue'
import MediaStudioSessionList from '@/features/media-studio/presentation/widgets/MediaStudioSessionList.vue'
import type { MediaStudioGroupOption } from '@/features/media-studio/data/datasources/mediaStudioDatasource'
import type {
  MediaStudioModelOption,
  MediaStudioSessionSummary,
} from '@/features/media-studio/presentation/composables/useMediaStudioController'
import type { MediaStudioMode, MediaStudioModeId } from '@/features/media-studio/presentation/composables/useMediaStudioPreview'

type MediaStudioView = 'studio' | 'gallery'

const props = withDefaults(defineProps<{
  modelValue: MediaStudioView
  galleryCount?: number
  sessions?: MediaStudioSessionSummary[]
  activeSessionId: string
  modes?: MediaStudioMode[]
  selectedModeId?: MediaStudioModeId
  selectedGroupId?: number
  model?: string
  modelSelectionLocked?: boolean
  chatgptAppImages?: boolean
  allGroupOptions?: MediaStudioGroupOption[]
  groupOptions?: MediaStudioGroupOption[]
  groupLoadError?: string
  modelOptions?: MediaStudioModelOption[]
  loadingModels?: boolean
}>(), {
  galleryCount: 0,
  sessions: () => [],
  modes: () => [],
  selectedModeId: 'image',
  selectedGroupId: 0,
  model: '',
  modelSelectionLocked: false,
  chatgptAppImages: false,
  allGroupOptions: () => [],
  groupOptions: () => [],
  groupLoadError: '',
  modelOptions: () => [],
  loadingModels: false,
})

const emit = defineEmits<{
  (e: 'update:modelValue', value: MediaStudioView): void
  (e: 'newConversation'): void
  (e: 'selectSession', id: string): void
  (e: 'removeSession', id: string): void
  (e: 'selectMode', id: MediaStudioModeId): void
  (e: 'update:selectedGroupId', value: number): void
  (e: 'update:model', value: string): void
  (e: 'selectModelTarget', payload: { groupId: number; mediaType: MediaStudioModeId; modelId: string }): void
}>()

const { t } = useI18n()
const menuOpen = ref(false)
const menuTriggerRef = ref<HTMLElement | null>(null)
const menuRef = ref<HTMLElement | null>(null)

const viewOptions = computed<{ value: MediaStudioView; label: string; icon: 'sparkles' | 'grid' }[]>(() => [
  { value: 'studio', label: t('mediaStudio.tabs.studio'), icon: 'sparkles' },
  { value: 'gallery', label: t('mediaStudio.tabs.gallery'), icon: 'grid' },
])
const currentViewLabel = computed(
  () => viewOptions.value.find(option => option.value === props.modelValue)?.label ?? '',
)

function toggleMenu() {
  menuOpen.value = !menuOpen.value
}

function handleSelectView(value: MediaStudioView) {
  menuOpen.value = false
  if (value !== props.modelValue) emit('update:modelValue', value)
}

function handleSelect(id: string) {
  menuOpen.value = false
  emit('selectSession', id)
}

function handleRemove(id: string) {
  emit('removeSession', id)
}

function handleNewConversation() {
  menuOpen.value = false
  emit('newConversation')
}

function closeOnOutsidePointer(event: PointerEvent) {
  const target = event.target
  if (!(target instanceof Node)) return
  if (menuRef.value?.contains(target) || menuTriggerRef.value?.contains(target)) return
  menuOpen.value = false
}

function closeOnEscape(event: KeyboardEvent) {
  if (event.key !== 'Escape') return
  menuOpen.value = false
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
.command-bar {
  @apply sticky top-16 z-30 mx-auto mb-3 flex w-full max-w-5xl flex-wrap items-center gap-2 px-1;
}

.command-bar__trigger {
  @apply inline-flex h-9 items-center gap-2 rounded-xl border border-gray-200 bg-white/90 px-3 text-xs font-medium text-gray-700 shadow-sm backdrop-blur transition-colors;
  @apply hover:border-primary-300 hover:bg-primary-50/60 hover:text-primary-700;
  @apply dark:border-dark-700 dark:bg-dark-900/90 dark:text-gray-300 dark:hover:border-primary-500/40 dark:hover:bg-primary-500/10 dark:hover:text-primary-300;
}

.command-bar__modes {
  @apply inline-flex h-9 items-center rounded-xl border border-gray-200 bg-white/90 p-0.5 shadow-sm backdrop-blur dark:border-dark-700 dark:bg-dark-900/90;
}

.command-bar__mode-tab {
  @apply inline-flex h-full items-center gap-1.5 rounded-[0.6rem] px-3 text-xs font-medium text-gray-600 transition-all hover:text-gray-900 disabled:cursor-not-allowed disabled:opacity-40;
  @apply dark:text-gray-300 dark:hover:text-white;
}

.command-bar__mode-tab.is-active {
  @apply bg-primary-500 text-white shadow-sm hover:text-white;
}

/* 下拉面板必须纵向排列：创作 / 作品库 / 分隔线 / 历史对话 / 新建对话。 */
.command-bar__panel {
  @apply absolute left-0 top-full z-40 mt-2 flex max-h-96 w-64 flex-col gap-0.5 overflow-y-auto rounded-2xl border border-gray-200 bg-white p-1.5 shadow-xl shadow-gray-900/10;
  @apply dark:border-dark-700 dark:bg-dark-900 dark:shadow-black/30;
}

.command-bar__item {
  @apply flex w-full items-center gap-2 rounded-xl px-3 py-2 text-left text-sm text-gray-700 transition-colors;
  @apply hover:bg-gray-100;
  @apply dark:text-gray-300 dark:hover:bg-dark-800;
}

.command-bar__item.is-active {
  @apply bg-primary-50 font-medium text-primary-600;
  @apply dark:bg-primary-500/15 dark:text-primary-300;
}

.command-bar__item.is-primary {
  @apply text-primary-600;
  @apply dark:text-primary-300;
}

.command-bar__item-label {
  @apply min-w-0 flex-1 truncate;
}

.command-bar__divider {
  @apply my-1 h-px w-full bg-gray-200 dark:bg-dark-700;
}

.command-bar__badge {
  @apply inline-flex h-5 min-w-[1.25rem] items-center justify-center rounded-full bg-gray-100 px-1.5 text-[11px] font-medium text-gray-500;
  @apply dark:bg-dark-800 dark:text-gray-400;
}

@media (max-width: 639px) {
  .command-bar--video {
    @apply z-20 flex-nowrap gap-1.5 rounded-xl bg-gray-50/95 py-1 backdrop-blur dark:bg-dark-950/95;
  }

  .command-bar--video .command-bar__trigger {
    @apply gap-1 px-2;
  }

  .command-bar--video .command-bar__trigger span {
    @apply sr-only;
  }

  .command-bar--video .command-bar__mode-tab {
    @apply gap-1 px-2;
  }

  .command-bar--video .command-bar__model {
    @apply min-w-0 shrink;
  }

  .command-bar--video :deep(.ms-model-trigger) {
    @apply max-w-full px-2;
  }
}
</style>
