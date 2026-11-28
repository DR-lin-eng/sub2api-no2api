<template>
  <Teleport to="body">
    <transition name="flyout">
      <div
        v-if="open && items.length > 0"
        ref="panelRef"
        class="fixed z-50 w-56 rounded-xl border border-gray-200 bg-white/95 p-1.5 shadow-xl backdrop-blur-md dark:border-dark-700 dark:bg-dark-800/95"
        :style="panelStyle"
        role="menu"
        :aria-label="title"
        @mouseenter="emit('mouseenter')"
        @mouseleave="emit('mouseleave')"
      >
        <div class="mb-1 border-b border-gray-100 px-2.5 py-1.5 text-xs font-semibold text-gray-500 dark:border-dark-700 dark:text-dark-400">
          {{ title }}
        </div>
        <div class="max-h-[70vh] space-y-0.5 overflow-y-auto">
          <router-link
            v-for="item in items"
            :key="item.id"
            :to="item.query ? { path: item.path, query: item.query } : item.path"
            role="menuitem"
            class="flex items-center gap-2.5 rounded-lg px-2.5 py-2 text-sm font-medium transition-colors"
            :class="
              isNavItemActive(item, currentPath)
                ? 'bg-primary-50 text-primary-600 dark:bg-primary-900/30 dark:text-primary-400'
                : 'text-gray-700 hover:bg-gray-100 hover:text-gray-900 dark:text-dark-200 dark:hover:bg-dark-700 dark:hover:text-white'
            "
            @click="emit('select', item.path)"
          >
            <span class="relative h-4 w-4 flex-shrink-0">
              <span
                v-if="item.iconSvg"
                class="block h-4 w-4 flyout-svg-icon"
                v-html="sanitizeSvg(item.iconSvg)"
              ></span>
              <Icon v-else-if="item.icon" :name="item.icon" size="sm" />
            </span>
            <span class="min-w-0 flex-1 truncate">{{ item.label }}</span>
            <span
              v-if="hasBadge(item)"
              class="h-2 w-2 flex-shrink-0 rounded-full bg-red-500 shadow-[0_0_0_3px_rgba(239,68,68,0.15)]"
            ></span>
          </router-link>
        </div>
      </div>
    </transition>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import { sanitizeSvg } from '@/core/utils/sanitize'
import { isNavItemActive, type NavItem } from './sidebarNavigation'

const props = defineProps<{
  open: boolean
  title: string
  items: NavItem[]
  anchorTop: number
  anchorLeft: number
  currentPath: string
  supportInboxUnread: boolean
  supportUserUnread: boolean
}>()

const emit = defineEmits<{
  close: []
  select: [path: string]
  mouseenter: []
  mouseleave: []
}>()

const panelRef = ref<HTMLElement | null>(null)

const panelStyle = computed(() => {
  const viewportHeight = typeof window !== 'undefined' ? window.innerHeight : 800
  const estimatedHeight = Math.min(props.items.length * 38 + 44, viewportHeight * 0.72)
  const clampedTop = Math.max(12, Math.min(props.anchorTop, viewportHeight - estimatedHeight - 12))
  return {
    top: `${clampedTop}px`,
    left: `${props.anchorLeft}px`,
  }
})

function hasBadge(item: NavItem): boolean {
  if (item.badge === 'supportInbox') return props.supportInboxUnread
  if (item.badge === 'supportUser') return props.supportUserUnread
  return false
}

function onKeydown(event: KeyboardEvent) {
  if (props.open && event.key === 'Escape') {
    emit('close')
  }
}

function onDocumentClick(event: MouseEvent) {
  if (!props.open) return
  const target = event.target as HTMLElement | null
  if (panelRef.value && target && !panelRef.value.contains(target) && !target.closest('[data-flyout-trigger]')) {
    emit('close')
  }
}

onMounted(() => {
  document.addEventListener('keydown', onKeydown)
  document.addEventListener('click', onDocumentClick)
})

onBeforeUnmount(() => {
  document.removeEventListener('keydown', onKeydown)
  document.removeEventListener('click', onDocumentClick)
})
</script>

<style scoped>
.flyout-enter-active,
.flyout-leave-active {
  transition: opacity 0.14s ease, transform 0.14s ease;
}

.flyout-enter-from,
.flyout-leave-to {
  opacity: 0;
  transform: translateX(-4px);
}

.flyout-svg-icon {
  color: currentColor;
}

.flyout-svg-icon :deep(svg) {
  display: block;
  width: 1rem;
  height: 1rem;
}
</style>
