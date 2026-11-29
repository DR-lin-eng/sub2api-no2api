<template>
  <div ref="rootRef" class="relative shrink-0">
    <!-- Always-visible compact search trigger pinned to the right of the tab bar -->
    <button
      type="button"
      data-testid="settings-global-search-trigger"
      :aria-expanded="open"
      :aria-label="t('admin.settings.sectionNav.searchPlaceholder')"
      class="flex h-9 items-center gap-2 rounded-xl border border-gray-200/80 bg-gray-50/90 px-2.5 text-xs text-gray-500 transition-colors hover:border-gray-300 hover:bg-white hover:text-gray-800 dark:border-dark-600/80 dark:bg-dark-800/80 dark:text-gray-400 dark:hover:border-dark-500 dark:hover:bg-dark-700 dark:hover:text-gray-100 sm:px-3"
      @click="openSearch"
    >
      <Icon name="search" size="xs" />
      <span class="hidden whitespace-nowrap sm:inline">
        {{ t("admin.settings.sectionNav.searchPlaceholder") }}
      </span>
      <kbd
        class="hidden rounded bg-white/90 px-1.5 py-0.5 font-mono text-[10px] text-gray-400 ring-1 ring-inset ring-gray-200 dark:bg-dark-700 dark:text-gray-400 dark:ring-dark-600 md:inline"
      >
        ⌘K
      </kbd>
    </button>

    <!-- Floating search dropdown panel -->
    <div
      v-if="open"
      data-testid="settings-global-search-panel"
      class="absolute right-0 top-full z-40 mt-2 w-[min(22rem,calc(100vw-2rem))] rounded-2xl border border-gray-200/90 bg-white/98 p-3 shadow-xl backdrop-blur-xl dark:border-dark-700 dark:bg-dark-800/98"
    >
      <div class="relative">
        <span class="pointer-events-none absolute inset-y-0 left-2.5 flex items-center text-gray-400 dark:text-gray-500">
          <Icon name="search" size="xs" />
        </span>
        <input
          ref="inputRef"
          v-model="query"
          type="search"
          data-testid="settings-global-search-input"
          class="w-full rounded-xl border border-gray-200 bg-gray-50/80 py-2 pl-8 pr-8 text-xs text-gray-900 placeholder-gray-400 outline-none focus:border-primary-400 focus:bg-white focus:ring-2 focus:ring-primary-500/20 dark:border-dark-600 dark:bg-dark-900/70 dark:text-gray-100 dark:placeholder-gray-500 dark:focus:border-primary-500 dark:focus:bg-dark-900"
          :placeholder="t('admin.settings.sectionNav.searchPlaceholder')"
          @keydown.enter.prevent="selectFirstMatch"
          @keydown.escape.prevent="closeSearch"
        />
        <button
          v-if="query"
          type="button"
          class="absolute inset-y-0 right-2 flex items-center text-gray-400 hover:text-gray-600 dark:hover:text-gray-200"
          :aria-label="t('admin.settings.sectionNav.searchClear')"
          @click="query = ''"
        >
          <Icon name="x" size="xs" />
        </button>
      </div>

      <div class="mt-2.5 max-h-72 space-y-2 overflow-y-auto pr-0.5">
        <div
          v-if="currentMatches.length === 0 && otherMatches.length === 0"
          class="rounded-xl border border-dashed border-gray-200 px-3 py-4 text-center text-xs text-gray-500 dark:border-dark-700 dark:text-gray-400"
        >
          {{ t("admin.settings.sectionNav.searchEmpty") }}
        </div>

        <ul v-if="currentMatches.length > 0" class="space-y-0.5">
          <li v-for="item in currentMatches" :key="`${item.tab}-${item.id}`">
            <button
              type="button"
              :data-testid="`settings-global-search-item-${item.id}`"
              class="flex w-full items-center justify-between gap-2 rounded-lg px-2.5 py-1.5 text-left text-[13px] text-gray-700 transition-colors hover:bg-primary-50/80 hover:text-primary-700 dark:text-gray-200 dark:hover:bg-primary-900/30 dark:hover:text-primary-200"
              @click="selectItem(item)"
            >
              <span class="truncate">{{ t(item.labelKey) }}</span>
              <span class="shrink-0 rounded bg-primary-50 px-1.5 py-0.5 text-[10px] text-primary-600 dark:bg-primary-900/40 dark:text-primary-300">
                {{ t(SETTINGS_TAB_LABEL_KEYS[item.tab]) }}
              </span>
            </button>
          </li>
        </ul>

        <div
          v-if="otherMatches.length > 0"
          :class="[
            'space-y-1',
            currentMatches.length > 0 && 'border-t border-gray-200/80 pt-2 dark:border-dark-700',
          ]"
        >
          <div class="px-2.5 text-[11px] font-semibold tracking-wide text-gray-400 dark:text-gray-500">
            {{ t("admin.settings.sectionNav.otherTabsTitle") }}
          </div>
          <ul class="space-y-0.5">
            <li v-for="item in otherMatches" :key="`${item.tab}-${item.id}`">
              <button
                type="button"
                :data-testid="`settings-global-search-item-${item.id}`"
                class="flex w-full items-center justify-between gap-2 rounded-lg px-2.5 py-1.5 text-left text-[13px] text-gray-700 transition-colors hover:bg-gray-100/90 hover:text-gray-900 dark:text-gray-200 dark:hover:bg-dark-700 dark:hover:text-white"
                @click="selectItem(item)"
              >
                <span class="truncate">{{ t(item.labelKey) }}</span>
                <span class="shrink-0 rounded bg-gray-100 px-1.5 py-0.5 text-[10px] text-gray-500 dark:bg-dark-700 dark:text-gray-400">
                  {{ t(SETTINGS_TAB_LABEL_KEYS[item.tab]) }}
                </span>
              </button>
            </li>
          </ul>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import Icon from "@/common/widgets/icons/Icon.vue";
import {
  SETTINGS_TAB_LABEL_KEYS,
  resolveAllVisibleItems,
  type SettingsNavItem,
  type SettingsNavVisibilityContext,
  type SettingsTabKey,
} from "../navigation";

const props = defineProps<{
  activeTab: SettingsTabKey;
  navContext: SettingsNavVisibilityContext;
}>();

const emit = defineEmits<{
  (e: "select", tab: SettingsTabKey, sectionId: string): void;
}>();

const { t } = useI18n();
const rootRef = ref<HTMLElement | null>(null);
const inputRef = ref<HTMLInputElement | null>(null);
const open = ref(false);
const query = ref("");

const normalizedQuery = computed(() => query.value.trim().toLowerCase());

function matchesQuery(item: SettingsNavItem, q: string): boolean {
  if (!q) return true;
  if (t(item.labelKey).toLowerCase().includes(q)) return true;
  if (item.id.toLowerCase().includes(q)) return true;
  if (t(SETTINGS_TAB_LABEL_KEYS[item.tab]).toLowerCase().includes(q)) return true;
  return Boolean(item.keywords?.some((kw) => kw.toLowerCase().includes(q)));
}

const allItems = computed(() => resolveAllVisibleItems(props.navContext));

const currentMatches = computed(() => {
  const q = normalizedQuery.value;
  return allItems.value.filter(
    (item) => item.tab === props.activeTab && matchesQuery(item, q),
  );
});

const otherMatches = computed(() => {
  const q = normalizedQuery.value;
  if (!q) return [];
  return allItems.value.filter(
    (item) => item.tab !== props.activeTab && matchesQuery(item, q),
  );
});

function openSearch(): void {
  open.value = true;
  void nextTick(() => {
    inputRef.value?.focus();
  });
}

function closeSearch(): void {
  open.value = false;
  query.value = "";
}

function selectItem(item: SettingsNavItem): void {
  emit("select", item.tab, item.id);
  closeSearch();
}

function selectFirstMatch(): void {
  const target = currentMatches.value[0] ?? otherMatches.value[0];
  if (target) {
    selectItem(target);
  }
}

function handleDocumentMouseDown(event: MouseEvent): void {
  if (!open.value) return;
  const target = event.target as Node | null;
  if (target && rootRef.value && !rootRef.value.contains(target)) {
    closeSearch();
  }
}

function handleGlobalKeydown(event: KeyboardEvent): void {
  if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
    event.preventDefault();
    if (open.value) {
      closeSearch();
    } else {
      openSearch();
    }
  } else if (event.key === "Escape" && open.value) {
    closeSearch();
  }
}

onMounted(() => {
  document.addEventListener("mousedown", handleDocumentMouseDown);
  document.addEventListener("keydown", handleGlobalKeydown);
});

onBeforeUnmount(() => {
  document.removeEventListener("mousedown", handleDocumentMouseDown);
  document.removeEventListener("keydown", handleGlobalKeydown);
});
</script>
