<template>
  <div class="relative space-y-6">
    <div ref="contentRootRef" class="min-w-0 space-y-6">
      <slot />
      <slot name="footer" />
    </div>

    <SettingsSectionMinimap
      v-if="hasSidebar"
      :class="{ 'hidden sm:block': activeTab === 'notifications' }"
      v-model:search-query="searchQuery"
      :normalized-query="normalizedQuery"
      :active-section-id="activeSectionId"
      :nav-context="navContext"
      :current-tab-groups="currentTabGroups"
      :filtered-current-groups="filteredCurrentGroups"
      :filtered-other-tab-items="filteredOtherTabItems"
      @search-enter="handleSearchEnter"
      @navigate="navigateToItem"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, ref } from "vue";
import { useI18n } from "vue-i18n";
import {
  SETTINGS_TAB_LABEL_KEYS,
  resolveAllVisibleItems,
  resolveVisibleGroupsForTab,
  type SettingsNavItem,
  type SettingsNavVisibilityContext,
  type SettingsTabKey,
} from "../navigation";
import { useSettingsSectionScrollSpy } from "../composables/useSettingsSectionScrollSpy";
import SettingsSectionMinimap from "./SettingsSectionMinimap.vue";

const props = defineProps<{
  activeTab: SettingsTabKey;
  requestedSectionId?: string;
  navContext: SettingsNavVisibilityContext;
}>();

const emit = defineEmits<{
  (e: "select-tab", tab: SettingsTabKey, sectionId?: string): void;
  (e: "select-section", sectionId: string): void;
}>();

const { t } = useI18n();
const contentRootRef = ref<HTMLElement | null>(null);
const searchQuery = ref("");

const normalizedQuery = computed(() => searchQuery.value.trim().toLowerCase());

const currentTabGroups = computed(() =>
  resolveVisibleGroupsForTab(props.activeTab, props.navContext),
);

const currentTabFlatItems = computed(() =>
  currentTabGroups.value.flatMap((group) => group.items),
);

const hasSidebar = computed(() => currentTabFlatItems.value.length > 1);

function matchesQuery(item: SettingsNavItem, query: string): boolean {
  if (!query) return true;
  if (t(item.labelKey).toLowerCase().includes(query)) return true;
  if (item.id.toLowerCase().includes(query)) return true;
  if (t(SETTINGS_TAB_LABEL_KEYS[item.tab]).toLowerCase().includes(query)) return true;
  return Boolean(item.keywords?.some((kw) => kw.toLowerCase().includes(query)));
}

const filteredCurrentGroups = computed(() => {
  const query = normalizedQuery.value;
  if (!query) return currentTabGroups.value;
  return currentTabGroups.value
    .map((group) => ({
      ...group,
      items: group.items.filter((item) => matchesQuery(item, query)),
    }))
    .filter((group) => group.items.length > 0);
});

const filteredCurrentFlatItems = computed(() =>
  filteredCurrentGroups.value.flatMap((group) => group.items),
);

const filteredOtherTabItems = computed(() => {
  const query = normalizedQuery.value;
  if (!query) return [];
  return resolveAllVisibleItems(props.navContext).filter(
    (item) => item.tab !== props.activeTab && matchesQuery(item, query),
  );
});

const { activeSectionId, scrollToSectionById } = useSettingsSectionScrollSpy({
  contentRootRef,
  activeTab: computed(() => props.activeTab),
  requestedSectionId: computed(() => props.requestedSectionId ?? ""),
  currentTabFlatItems,
  hasSidebar,
});

function navigateToItem(item: SettingsNavItem): void {
  if (item.tab !== props.activeTab) {
    searchQuery.value = "";
    emit("select-tab", item.tab, item.id);
    return;
  }
  emit("select-section", item.id);
  void nextTick(() => {
    scrollToSectionById(item.id, true);
  });
}

function handleSearchEnter(): void {
  const firstLocal = filteredCurrentFlatItems.value[0];
  if (firstLocal) {
    navigateToItem(firstLocal);
    return;
  }
  const firstCross = filteredOtherTabItems.value[0];
  if (firstCross) {
    navigateToItem(firstCross);
  }
}
</script>

<style>
[data-settings-section],
[data-settings-panel="gateway-resilience"] > .space-y-6 > .card,
[data-settings-panel="identity-providers"] > .space-y-6 > .card,
[data-settings-panel="backup"] > .space-y-6 > .card {
  scroll-margin-top: 8.75rem;
}

.settings-section-flash {
  box-shadow: 0 0 0 2px rgb(20 184 166 / 0.55), 0 10px 24px rgb(15 23 42 / 0.08);
  transition: box-shadow 0.3s ease;
}

.dark .settings-section-flash {
  box-shadow: 0 0 0 2px rgb(45 212 191 / 0.55), 0 12px 28px rgb(0 0 0 / 0.32);
}
</style>
