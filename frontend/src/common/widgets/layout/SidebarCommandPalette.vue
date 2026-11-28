<template>
  <Teleport to="body">
    <transition name="modal">
      <div
        v-if="open"
        class="fixed inset-0 z-[70] flex items-start justify-center bg-black/50 px-4 pt-[12vh] backdrop-blur-sm"
        role="dialog"
        aria-modal="true"
        :aria-label="t('nav.quickJump')"
        @click.self="close"
      >
        <div class="w-full max-w-lg overflow-hidden rounded-2xl border border-gray-200 bg-white shadow-2xl dark:border-dark-700 dark:bg-dark-900">
          <!-- Search input -->
          <div class="flex items-center gap-3 border-b border-gray-100 px-4 py-3 dark:border-dark-800">
            <Icon name="search" size="md" class="flex-shrink-0 text-gray-400 dark:text-dark-400" />
            <input
              ref="inputRef"
              v-model="query"
              type="text"
              class="w-full bg-transparent text-sm text-gray-900 placeholder:text-gray-400 focus:outline-none dark:text-white dark:placeholder:text-dark-400"
              :placeholder="t('nav.quickJumpPlaceholder')"
              data-testid="command-palette-input"
              @keydown.down.prevent="moveSelection(1)"
              @keydown.up.prevent="moveSelection(-1)"
              @keydown.enter.prevent="confirmSelection"
              @keydown.esc.prevent="close"
            />
            <button
              v-if="query"
              type="button"
              class="rounded-md p-1 text-gray-400 hover:bg-gray-100 hover:text-gray-600 dark:hover:bg-dark-800 dark:hover:text-gray-200"
              :aria-label="t('common.clear')"
              @click="query = ''"
            >
              <Icon name="x" size="sm" />
            </button>
            <kbd class="hidden rounded border border-gray-200 bg-gray-50 px-1.5 py-0.5 text-[11px] font-medium text-gray-400 dark:border-dark-700 dark:bg-dark-800 dark:text-dark-400 sm:inline-block">
              ESC
            </kbd>
          </div>

          <!-- Results -->
          <div ref="listRef" class="max-h-[55vh] overflow-y-auto p-2" role="listbox">
            <template v-if="results.length > 0">
              <button
                v-for="(entry, index) in results"
                :key="entry.id"
                type="button"
                role="option"
                :aria-selected="index === activeIndex"
                :data-palette-index="index"
                class="flex w-full items-center gap-3 rounded-xl px-3 py-2.5 text-left transition-colors"
                :class="
                  index === activeIndex
                    ? 'bg-primary-50 text-primary-700 dark:bg-primary-900/30 dark:text-primary-300'
                    : 'text-gray-700 hover:bg-gray-100 dark:text-dark-200 dark:hover:bg-dark-800'
                "
                @mouseenter="activeIndex = index"
                @click="selectEntry(entry)"
              >
                <span class="relative flex h-8 w-8 flex-shrink-0 items-center justify-center rounded-lg bg-gray-100/80 text-gray-600 dark:bg-dark-800 dark:text-dark-300">
                  <span
                    v-if="entry.iconSvg"
                    class="block h-4 w-4 palette-svg-icon"
                    v-html="sanitizeSvg(entry.iconSvg)"
                  ></span>
                  <Icon v-else-if="entry.icon" :name="entry.icon" size="sm" />
                </span>
                <div class="min-w-0 flex-1">
                  <div class="flex items-center gap-2">
                    <span class="truncate text-sm font-medium">{{ entry.label }}</span>
                    <span
                      v-if="hasBadge(entry)"
                      class="h-2 w-2 flex-shrink-0 rounded-full bg-red-500"
                    ></span>
                  </div>
                  <div class="truncate text-xs text-gray-400 dark:text-dark-400">
                    <span>{{ entry.sectionTitle }}</span>
                    <span v-if="entry.groupLabel"> · {{ entry.groupLabel }}</span>
                    <span class="ml-1.5 font-mono text-[11px] opacity-75">{{ entry.path }}</span>
                  </div>
                </div>
                <Icon
                  v-if="index === activeIndex"
                  name="arrowRight"
                  size="sm"
                  class="flex-shrink-0 opacity-70"
                />
              </button>
            </template>
            <div v-else class="px-4 py-10 text-center text-sm text-gray-500 dark:text-dark-400">
              {{ t('nav.quickJumpEmpty') }}
            </div>
          </div>

          <!-- Footer hints -->
          <div class="flex items-center justify-between border-t border-gray-100 bg-gray-50/70 px-4 py-2 text-[11px] text-gray-500 dark:border-dark-800 dark:bg-dark-950/60 dark:text-dark-400">
            <div class="flex items-center gap-3">
              <span class="inline-flex items-center gap-1">
                <kbd class="rounded border border-gray-200 bg-white px-1 py-0.5 font-mono dark:border-dark-700 dark:bg-dark-800">↑</kbd>
                <kbd class="rounded border border-gray-200 bg-white px-1 py-0.5 font-mono dark:border-dark-700 dark:bg-dark-800">↓</kbd>
                {{ t('nav.quickJumpHintNavigate') }}
              </span>
              <span class="inline-flex items-center gap-1">
                <kbd class="rounded border border-gray-200 bg-white px-1 py-0.5 font-mono dark:border-dark-700 dark:bg-dark-800">↵</kbd>
                {{ t('nav.quickJumpHintOpen') }}
              </span>
            </div>
            <span class="inline-flex items-center gap-1">
              <kbd class="rounded border border-gray-200 bg-white px-1 py-0.5 font-mono dark:border-dark-700 dark:bg-dark-800">ESC</kbd>
              {{ t('nav.quickJumpHintClose') }}
            </span>
          </div>
        </div>
      </div>
    </transition>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import { sanitizeSvg } from '@/core/utils/sanitize'
import { searchNavigationEntries, type SearchableNavEntry } from './sidebarNavigation'

const props = defineProps<{
  open: boolean
  entries: SearchableNavEntry[]
  supportInboxUnread: boolean
  supportUserUnread: boolean
}>()

const emit = defineEmits<{
  close: []
  navigate: [entry: SearchableNavEntry]
}>()

const { t } = useI18n()
const query = ref('')
const activeIndex = ref(0)
const inputRef = ref<HTMLInputElement | null>(null)
const listRef = ref<HTMLElement | null>(null)

const results = computed(() => searchNavigationEntries(props.entries, query.value))

watch(
  () => props.open,
  async (isOpen) => {
    if (isOpen) {
      query.value = ''
      activeIndex.value = 0
      await nextTick()
      inputRef.value?.focus()
    }
  },
)

watch(results, () => {
  activeIndex.value = 0
})

function hasBadge(entry: SearchableNavEntry): boolean {
  if (entry.badge === 'supportInbox') return props.supportInboxUnread
  if (entry.badge === 'supportUser') return props.supportUserUnread
  return false
}

function close() {
  emit('close')
}

function moveSelection(delta: number) {
  if (results.value.length === 0) return
  const count = results.value.length
  activeIndex.value = (activeIndex.value + delta + count) % count
  void nextTick(() => {
    const activeEl = listRef.value?.querySelector<HTMLElement>(`[data-palette-index="${activeIndex.value}"]`)
    activeEl?.scrollIntoView({ block: 'nearest' })
  })
}

function confirmSelection() {
  const entry = results.value[activeIndex.value]
  if (entry) {
    selectEntry(entry)
  }
}

function selectEntry(entry: SearchableNavEntry) {
  emit('navigate', entry)
  close()
}
</script>

<style scoped>
.palette-svg-icon {
  color: currentColor;
}

.palette-svg-icon :deep(svg) {
  display: block;
  width: 1rem;
  height: 1rem;
}
</style>
