<template>
  <div
    :class="[
      'settings-minimap-popover w-64 sm:w-72 rounded-2xl border border-gray-200/90 bg-white/95 p-3 shadow-xl backdrop-blur-xl transition-all duration-200 ease-out dark:border-dark-700/90 dark:bg-dark-800/95',
      open
        ? 'pointer-events-auto translate-x-0 scale-100 opacity-100'
        : 'pointer-events-none translate-x-2 scale-95 opacity-0',
    ]"
    :aria-hidden="!open"
    data-testid="settings-section-popover"
  >
    <!-- Search input -->
    <div class="relative mb-2.5">
      <span class="pointer-events-none absolute inset-y-0 left-2.5 flex items-center text-gray-400 dark:text-gray-500">
        <Icon name="search" size="xs" />
      </span>
      <input
        ref="searchInputRef"
        :value="searchQuery"
        type="search"
        data-testid="settings-section-search"
        class="w-full rounded-xl border border-gray-200/90 bg-gray-50/80 py-1.5 pl-8 pr-7 text-xs text-gray-900 placeholder-gray-400 outline-none transition-colors focus:border-primary-400 focus:bg-white focus:ring-2 focus:ring-primary-500/20 dark:border-dark-600 dark:bg-dark-900/70 dark:text-gray-100 dark:placeholder-gray-500 dark:focus:border-primary-500 dark:focus:bg-dark-900"
        :placeholder="t('admin.settings.sectionNav.searchPlaceholder')"
        @focus="$emit('search-focus')"
        @blur="$emit('search-blur')"
        @input="$emit('update:searchQuery', ($event.target as HTMLInputElement).value)"
        @keydown.enter.prevent="$emit('search-enter')"
        @keydown.escape.prevent="$emit('close')"
      />
      <button
        v-if="searchQuery"
        type="button"
        class="absolute inset-y-0 right-2 flex items-center text-gray-400 hover:text-gray-600 dark:hover:text-gray-200"
        :aria-label="t('admin.settings.sectionNav.searchClear')"
        @click="$emit('update:searchQuery', '')"
      >
        <Icon name="x" size="xs" />
      </button>
    </div>

    <!-- Scrollable grouped section directory -->
    <nav
      class="settings-minimap-scroll max-h-[min(64vh,460px)] space-y-3.5 overflow-y-auto pr-0.5"
      :aria-label="t('admin.settings.sectionNav.navAriaLabel')"
    >
      <div
        v-if="normalizedQuery && filteredCurrentGroups.length === 0 && filteredOtherTabItems.length === 0"
        class="rounded-xl border border-dashed border-gray-200 px-3 py-4 text-center text-xs text-gray-500 dark:border-dark-700 dark:text-gray-400"
        data-testid="settings-section-search-empty"
      >
        {{ t('admin.settings.sectionNav.searchEmpty') }}
      </div>

      <div
        v-for="group in filteredCurrentGroups"
        :key="group.id"
        class="space-y-1"
        :data-testid="`settings-nav-group-${group.id}`"
      >
        <div class="px-2.5 text-[11px] font-semibold tracking-wide text-gray-400 dark:text-gray-500">
          {{ t(group.labelKey) }}
        </div>
        <ul class="space-y-0.5">
          <li v-for="item in group.items" :key="item.id">
            <button
              type="button"
              :data-testid="`settings-nav-item-${item.id}`"
              :aria-current="activeSectionId === item.id ? 'location' : undefined"
              :class="[
                'settings-nav-item group flex w-full items-center justify-between gap-2 rounded-lg px-2.5 py-1.5 text-left text-[13px] transition-colors',
                activeSectionId === item.id
                  ? 'settings-nav-item-active bg-primary-50/90 font-medium text-primary-700 dark:bg-primary-900/25 dark:text-primary-200'
                  : 'text-gray-600 hover:bg-gray-100/80 hover:text-gray-900 dark:text-gray-300 dark:hover:bg-dark-700/80 dark:hover:text-white',
              ]"
              @click="$emit('navigate', item)"
            >
              <span class="truncate">{{ t(item.labelKey) }}</span>
              <span
                v-if="item.enabled !== undefined"
                class="h-2 w-2 shrink-0 rounded-full transition-colors"
                :class="
                  item.enabled(navContext)
                    ? 'bg-emerald-500'
                    : 'bg-gray-300 dark:bg-dark-600'
                "
                :title="
                  item.enabled(navContext)
                    ? t('admin.settings.sectionNav.enabledStatus')
                    : t('admin.settings.sectionNav.disabledStatus')
                "
              />
              <span
                v-else-if="item.saveMode === 'independent'"
                class="shrink-0 rounded px-1 py-0.5 text-[10px] font-medium leading-none text-gray-400 ring-1 ring-inset ring-gray-200/80 dark:text-gray-500 dark:ring-dark-600"
                :title="t('admin.settings.sectionNav.independentSaveHint')"
              >
                {{ t('admin.settings.sectionNav.independentBadge') }}
              </span>
            </button>
          </li>
        </ul>
      </div>

      <!-- Cross-tab matches when searching -->
      <div
        v-if="normalizedQuery && filteredOtherTabItems.length > 0"
        class="space-y-1 border-t border-gray-200/80 pt-3 dark:border-dark-700/80"
        data-testid="settings-section-search-other-tabs"
      >
        <div class="px-2.5 text-[11px] font-semibold tracking-wide text-gray-400 dark:text-gray-500">
          {{ t('admin.settings.sectionNav.otherTabsTitle') }}
        </div>
        <ul class="space-y-0.5">
          <li v-for="item in filteredOtherTabItems" :key="`${item.tab}-${item.id}`">
            <button
              type="button"
              :data-testid="`settings-nav-search-cross-${item.id}`"
              class="flex w-full items-center justify-between gap-2 rounded-lg px-2.5 py-1.5 text-left text-[13px] text-gray-600 transition-colors hover:bg-gray-100/80 hover:text-gray-900 dark:text-gray-300 dark:hover:bg-dark-700/80 dark:hover:text-white"
              @click="$emit('navigate', item)"
            >
              <span class="truncate">{{ t(item.labelKey) }}</span>
              <span class="shrink-0 rounded bg-gray-100 px-1.5 py-0.5 text-[10px] text-gray-500 dark:bg-dark-700 dark:text-gray-400">
                {{ t(SETTINGS_TAB_LABEL_KEYS[item.tab]) }}
              </span>
            </button>
          </li>
        </ul>
      </div>
    </nav>
  </div>
</template>

<script setup lang="ts">
import { ref } from "vue";
import { useI18n } from "vue-i18n";
import Icon from "@/common/widgets/icons/Icon.vue";
import {
  SETTINGS_TAB_LABEL_KEYS,
  type ResolvedSettingsNavGroup,
  type SettingsNavItem,
  type SettingsNavVisibilityContext,
} from "../navigation";

defineProps<{
  open: boolean;
  searchQuery: string;
  normalizedQuery: string;
  activeSectionId: string;
  navContext: SettingsNavVisibilityContext;
  filteredCurrentGroups: ResolvedSettingsNavGroup[];
  filteredOtherTabItems: SettingsNavItem[];
}>();

defineEmits<{
  (e: "update:searchQuery", value: string): void;
  (e: "search-enter"): void;
  (e: "search-focus"): void;
  (e: "search-blur"): void;
  (e: "navigate", item: SettingsNavItem): void;
  (e: "close"): void;
}>();

const { t } = useI18n();
const searchInputRef = ref<HTMLInputElement | null>(null);

defineExpose({
  focusSearch: () => searchInputRef.value?.focus(),
});
</script>

<style scoped>
.settings-minimap-scroll {
  scrollbar-width: thin;
}

.settings-nav-item {
  position: relative;
}

.settings-nav-item-active::before {
  content: "";
  position: absolute;
  left: 0;
  top: 0.375rem;
  bottom: 0.375rem;
  width: 2.5px;
  border-radius: 9999px;
  background: linear-gradient(180deg, #14b8a6, #0ea5e9);
}
</style>
