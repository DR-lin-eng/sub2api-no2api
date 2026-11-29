<template>
  <aside
    ref="rootRef"
    class="fixed right-2.5 top-1/2 z-30 -translate-y-1/2 sm:right-4"
    :aria-label="t('admin.settings.sectionNav.navAriaLabel')"
    data-testid="settings-section-nav"
    @mouseenter="handleMouseEnter"
    @mouseleave="handleMouseLeave"
  >
    <div class="relative flex items-center">
      <!-- Floating expanded directory panel (positioned to the left of the tick rail) -->
      <div class="pointer-events-none absolute right-full top-1/2 mr-3 -translate-y-1/2">
        <SettingsSectionPopover
          :open="isOpen"
          :search-query="searchQuery"
          :normalized-query="normalizedQuery"
          :active-section-id="activeSectionId"
          :nav-context="navContext"
          :filtered-current-groups="filteredCurrentGroups"
          :filtered-other-tab-items="filteredOtherTabItems"
          @update:search-query="$emit('update:searchQuery', $event)"
          @search-enter="$emit('search-enter')"
          @search-focus="handleSearchFocus"
          @search-blur="handleSearchBlur"
          @navigate="handleNavigate"
          @close="closePopover"
        />
      </div>

      <!-- Default collapsed vertical minimap tick rail -->
      <div
        role="group"
        :aria-label="t('admin.settings.sectionNav.navAriaLabel')"
        :class="[
          'flex flex-col items-end rounded-full px-1.5 py-2.5 transition-all duration-200',
          isOpen
            ? 'bg-white/90 shadow-md ring-1 ring-gray-200/80 backdrop-blur-md dark:bg-dark-800/90 dark:ring-dark-700'
            : 'bg-white/65 shadow-sm ring-1 ring-gray-200/50 backdrop-blur-sm hover:bg-white/90 hover:shadow-md dark:bg-dark-800/65 dark:ring-dark-700/60 dark:hover:bg-dark-800/90 lg:bg-transparent lg:shadow-none lg:ring-0 lg:backdrop-blur-none lg:hover:bg-white/80 lg:hover:shadow-sm lg:hover:ring-1 dark:lg:bg-transparent dark:lg:hover:bg-dark-800/80',
        ]"
        data-testid="settings-section-rail"
        @click.self="togglePinned"
      >
        <div
          v-for="(group, groupIndex) in currentTabGroups"
          :key="group.id"
          :class="['flex flex-col items-end gap-1.5', groupIndex > 0 && 'mt-2.5']"
        >
          <button
            v-for="(item, itemIndex) in group.items"
            :key="item.id"
            type="button"
            :data-testid="`settings-rail-tick-${item.id}`"
            :title="t(item.labelKey)"
            :aria-label="t(item.labelKey)"
            :aria-current="activeSectionId === item.id ? 'location' : undefined"
            class="group/tick flex h-2.5 items-center justify-end px-1 outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40"
            @click="handleTickClick(item)"
          >
            <span
              :class="[
                'block rounded-full transition-all duration-200',
                tickWidthClass(item.id, itemIndex),
                activeSectionId === item.id
                  ? 'h-[3px] bg-gray-900 dark:bg-white'
                  : 'h-[2px] bg-gray-300/95 group-hover/tick:bg-gray-600 dark:bg-dark-500 dark:group-hover/tick:bg-gray-300',
              ]"
            />
          </button>
        </div>
      </div>
    </div>
  </aside>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import type {
  ResolvedSettingsNavGroup,
  SettingsNavItem,
  SettingsNavVisibilityContext,
} from "../navigation";
import SettingsSectionPopover from "./SettingsSectionPopover.vue";

const props = defineProps<{
  searchQuery: string;
  normalizedQuery: string;
  activeSectionId: string;
  navContext: SettingsNavVisibilityContext;
  currentTabGroups: ResolvedSettingsNavGroup[];
  filteredCurrentGroups: ResolvedSettingsNavGroup[];
  filteredOtherTabItems: SettingsNavItem[];
}>();

const emit = defineEmits<{
  (e: "update:searchQuery", value: string): void;
  (e: "search-enter"): void;
  (e: "navigate", item: SettingsNavItem): void;
}>();

const { t } = useI18n();
const rootRef = ref<HTMLElement | null>(null);
const hovered = ref(false);
const pinned = ref(false);
const searchFocused = ref(false);
let closeTimer: number | null = null;

const isOpen = computed(
  () =>
    pinned.value ||
    hovered.value ||
    searchFocused.value ||
    props.normalizedQuery.length > 0,
);

function clearCloseTimer(): void {
  if (closeTimer != null) {
    window.clearTimeout(closeTimer);
    closeTimer = null;
  }
}

function handleMouseEnter(): void {
  clearCloseTimer();
  hovered.value = true;
}

function handleMouseLeave(): void {
  clearCloseTimer();
  closeTimer = window.setTimeout(() => {
    hovered.value = false;
    closeTimer = null;
  }, 180);
}

function handleSearchFocus(): void {
  clearCloseTimer();
  searchFocused.value = true;
}

function handleSearchBlur(): void {
  searchFocused.value = false;
}

function togglePinned(): void {
  pinned.value = !pinned.value;
}

function closePopover(): void {
  clearCloseTimer();
  hovered.value = false;
  pinned.value = false;
  searchFocused.value = false;
  if (props.searchQuery) {
    emit("update:searchQuery", "");
  }
}

function handleNavigate(item: SettingsNavItem): void {
  emit("navigate", item);
  pinned.value = false;
  searchFocused.value = false;
}

function handleTickClick(item: SettingsNavItem): void {
  // Clicking a tick jumps straight to that section and keeps the popover accessible
  emit("navigate", item);
  // On touch / narrow screens without hover, also reveal popover briefly or let user tap again
  if (typeof window !== "undefined" && window.innerWidth < 1024) {
    pinned.value = !pinned.value;
  }
}

function tickWidthClass(itemId: string, itemIndex: number): string {
  if (props.activeSectionId === itemId) {
    return "w-5";
  }
  if (itemIndex === 0) {
    return "w-4 group-hover/tick:w-5";
  }
  return itemIndex % 2 === 1
    ? "w-2.5 group-hover/tick:w-4"
    : "w-3 group-hover/tick:w-4";
}

function handleDocumentClick(event: MouseEvent): void {
  if (!pinned.value && !searchFocused.value) return;
  const target = event.target as Node | null;
  if (target && rootRef.value && !rootRef.value.contains(target)) {
    pinned.value = false;
    searchFocused.value = false;
  }
}

function handleDocumentKeydown(event: KeyboardEvent): void {
  if (event.key === "Escape" && isOpen.value) {
    closePopover();
  }
}

onMounted(() => {
  document.addEventListener("mousedown", handleDocumentClick);
  document.addEventListener("keydown", handleDocumentKeydown);
});

onBeforeUnmount(() => {
  clearCloseTimer();
  document.removeEventListener("mousedown", handleDocumentClick);
  document.removeEventListener("keydown", handleDocumentKeydown);
});
</script>
