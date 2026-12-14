import { reactive, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import type { SettingsTabKey } from "../navigation";

export const settingsTabKeys = [
  "general",
  "agreement",
  "features",
  "security",
  "users",
  "permission-groups",
  "gateway",
  "performance",
  "payment",
  "email",
  "notifications",
  "backup",
] as const;

export type SettingsTab = SettingsTabKey;

const settingsTabKeyboardActions = {
  ArrowLeft: -1,
  ArrowUp: -1,
  ArrowRight: 1,
  ArrowDown: 1,
  Home: "first",
  End: "last",
} as const;

interface UseSettingsTabsNavigationOptions {
  isAdmin: () => boolean;
  onActivateTab: (tab: SettingsTab) => void;
}

export function useSettingsTabsNavigation({
  isAdmin,
  onActivateTab,
}: UseSettingsTabsNavigationOptions) {
  const route = useRoute();
  const router = useRouter();

  function resolveSettingsTab(value: unknown): SettingsTab {
    if (
      typeof value !== "string" ||
      !settingsTabKeys.includes(value as SettingsTab)
    ) {
      return "general";
    }
    if ((value === "permission-groups" || value === "notifications") && !isAdmin()) {
      return "general";
    }
    return value as SettingsTab;
  }

  function resolveSettingsSection(value: unknown): string {
    return typeof value === "string" ? value.trim() : "";
  }

  const activeTab = ref<SettingsTab>(resolveSettingsTab(route.query.tab));
  const requestedSectionId = ref<string>(
    resolveSettingsSection(route.query.section),
  );
  const mountedTabs = reactive(new Set<SettingsTab>([activeTab.value]));
  const panelRateLimitSettingsMounted = ref(activeTab.value === "security");

  const settingsTabs = [
    { key: "general" as SettingsTab, icon: "home" as const },
    { key: "agreement" as SettingsTab, icon: "document" as const },
    { key: "features" as SettingsTab, icon: "bolt" as const },
    { key: "security" as SettingsTab, icon: "shield" as const },
    { key: "users" as SettingsTab, icon: "user" as const },
    ...(isAdmin() ? [{ key: "permission-groups" as SettingsTab, icon: "shield" as const }] : []),
    { key: "gateway" as SettingsTab, icon: "server" as const },
    { key: "performance" as SettingsTab, icon: "bolt" as const },
    { key: "payment" as SettingsTab, icon: "creditCard" as const },
    { key: "email" as SettingsTab, icon: "mail" as const },
    ...(isAdmin() ? [{ key: "notifications" as SettingsTab, icon: "bell" as const }] : []),
    { key: "backup" as SettingsTab, icon: "database" as const },
  ];

  function activateTab(tab: SettingsTab, section?: string): void {
    const resolvedTab = resolveSettingsTab(tab);
    mountedTabs.add(resolvedTab);
    if (resolvedTab === "security") {
      panelRateLimitSettingsMounted.value = true;
    }
    activeTab.value = resolvedTab;
    requestedSectionId.value = section ? section.trim() : "";
    onActivateTab(resolvedTab);
  }

  function syncRouteQuery(tab: SettingsTab, section?: string): void {
    const nextSection = section ? section.trim() : undefined;
    const currentSection = resolveSettingsSection(route.query.section) || undefined;
    if (route.query.tab === tab && currentSection === nextSection) {
      return;
    }
    const nextQuery: Record<string, unknown> = {
      ...route.query,
      tab,
    };
    if (nextSection) {
      nextQuery.section = nextSection;
    } else {
      delete nextQuery.section;
    }
    void router.replace({
      query: nextQuery as typeof route.query,
    });
  }

  function selectSettingsTab(tab: SettingsTab, section?: string): void {
    const resolvedTab = resolveSettingsTab(tab);
    activateTab(resolvedTab, section);
    syncRouteQuery(resolvedTab, section);
  }

  function updateSettingsSectionQuery(sectionId: string): void {
    const normalized = sectionId.trim();
    requestedSectionId.value = normalized;
    syncRouteQuery(activeTab.value, normalized || undefined);
  }

  watch(
    () => [route.query.tab, route.query.section] as const,
    ([tab, section]) => {
      const nextTab = resolveSettingsTab(tab);
      const nextSection = resolveSettingsSection(section);
      activateTab(nextTab, nextSection);
    },
  );

  function focusSettingsTab(tab: SettingsTab): void {
    window.requestAnimationFrame(() => {
      document.getElementById(`settings-tab-${tab}`)?.focus();
    });
  }

  function handleSettingsTabKeydown(event: KeyboardEvent, tab: SettingsTab): void {
    const action =
      settingsTabKeyboardActions[
        event.key as keyof typeof settingsTabKeyboardActions
      ];
    if (action === undefined) {
      return;
    }

    event.preventDefault();
    const currentIndex = settingsTabs.findIndex((item) => item.key === tab);
    let nextIndex = currentIndex < 0 ? 0 : currentIndex;

    if (action === "first") {
      nextIndex = 0;
    } else if (action === "last") {
      nextIndex = settingsTabs.length - 1;
    } else {
      nextIndex =
        (nextIndex + action + settingsTabs.length) % settingsTabs.length;
    }

    const nextTab = settingsTabs[nextIndex]?.key;
    if (!nextTab) {
      return;
    }

    selectSettingsTab(nextTab);
    focusSettingsTab(nextTab);
  }

  return {
    activeTab,
    handleSettingsTabKeydown,
    mountedTabs,
    panelRateLimitSettingsMounted,
    requestedSectionId,
    selectSettingsTab,
    settingsTabs,
    updateSettingsSectionQuery,
  };
}
