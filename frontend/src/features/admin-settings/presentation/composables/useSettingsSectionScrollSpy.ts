import {
  computed,
  nextTick,
  onBeforeUnmount,
  onMounted,
  ref,
  watch,
  type ComputedRef,
  type Ref,
} from "vue";
import type { SettingsNavItem, SettingsTabKey } from "../navigation";

interface UseSettingsSectionScrollSpyOptions {
  contentRootRef: Ref<HTMLElement | null>;
  activeTab: ComputedRef<SettingsTabKey>;
  requestedSectionId: ComputedRef<string>;
  currentTabFlatItems: ComputedRef<SettingsNavItem[]>;
  hasSidebar: ComputedRef<boolean>;
}

export function useSettingsSectionScrollSpy({
  contentRootRef,
  activeTab,
  requestedSectionId,
  currentTabFlatItems,
  hasSidebar,
}: UseSettingsSectionScrollSpyOptions) {
  const activeSectionId = ref("");

  let observer: IntersectionObserver | null = null;
  let tabObserver: MutationObserver | null = null;
  let scrollLockTimer: number | null = null;
  let highlightTimer: number | null = null;
  let highlightedElement: HTMLElement | null = null;
  let scrollLocked = false;
  const intersectingMap = new Map<string, number>();

  function resolveSectionElement(item: SettingsNavItem): HTMLElement | null {
    const root = contentRootRef.value;
    if (!root) return null;
    const selector = item.selector ?? `[data-settings-section="${item.id}"]`;
    return root.querySelector<HTMLElement>(selector);
  }

  function disconnectObserver(): void {
    tabObserver?.disconnect();
    tabObserver = null;
    if (observer) {
      observer.disconnect();
      observer = null;
    }
    intersectingMap.clear();
  }

  function computeTopMostSection(): string {
    const items = currentTabFlatItems.value;
    if (items.length === 0) return "";

    if (intersectingMap.size > 0) {
      let bestId = "";
      let bestTop = Number.POSITIVE_INFINITY;
      for (const item of items) {
        const top = intersectingMap.get(item.id);
        if (top !== undefined && top < bestTop) {
          bestTop = top;
          bestId = item.id;
        }
      }
      if (bestId) return bestId;
    }

    let fallbackId = items[0]!.id;
    for (const item of items) {
      const el = resolveSectionElement(item);
      if (!el) continue;
      if (el.getBoundingClientRect().top <= 168) {
        fallbackId = item.id;
      }
    }
    return fallbackId;
  }

  function setupScrollSpy(): void {
    disconnectObserver();
    const items = currentTabFlatItems.value;
    // A deep-linked tab can finish importing after the route watcher. Wait
    // for the tab root once, then observe and scroll to its actual sections.
    const root = contentRootRef.value;
    if (root && items.length && !items.some(resolveSectionElement) && typeof MutationObserver !== "undefined") {
      tabObserver = new MutationObserver(() => {
        if (!items.some(resolveSectionElement)) return;
        setupScrollSpy();
        if (requestedSectionId.value) scrollToSectionById(requestedSectionId.value);
      });
      // Independent panels can render their sections after fetching the saved settings.
      tabObserver.observe(root, { childList: true, subtree: true });
    }
    if (!hasSidebar.value || items.length === 0) {
      activeSectionId.value = items[0]?.id ?? "";
      return;
    }

    if (!items.some((item) => item.id === activeSectionId.value)) {
      activeSectionId.value = items[0]!.id;
    }

    if (typeof IntersectionObserver === "undefined") {
      return;
    }

    const elementToId = new Map<Element, string>();
    observer = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) {
          const id = elementToId.get(entry.target);
          if (!id) continue;
          if (entry.isIntersecting) {
            intersectingMap.set(id, entry.boundingClientRect.top);
          } else {
            intersectingMap.delete(id);
          }
        }
        if (!scrollLocked) {
          const nextActive = computeTopMostSection();
          if (nextActive) {
            activeSectionId.value = nextActive;
          }
        }
      },
      {
        rootMargin: "-140px 0px -55% 0px",
        threshold: [0, 0.1, 0.25],
      },
    );

    for (const item of items) {
      const el = resolveSectionElement(item);
      if (!el) continue;
      elementToId.set(el, item.id);
      observer.observe(el);
    }
  }

  function flashElement(el: HTMLElement): void {
    if (highlightTimer != null) {
      window.clearTimeout(highlightTimer);
      highlightTimer = null;
    }
    if (highlightedElement && highlightedElement !== el) {
      highlightedElement.classList.remove("settings-section-flash");
    }
    el.classList.remove("settings-section-flash");
    void el.offsetWidth;
    el.classList.add("settings-section-flash");
    highlightedElement = el;
    highlightTimer = window.setTimeout(() => {
      el.classList.remove("settings-section-flash");
      if (highlightedElement === el) {
        highlightedElement = null;
      }
      highlightTimer = null;
    }, 1600);
  }

  function scrollToSectionById(sectionId: string, shouldFlash = true): boolean {
    const item = currentTabFlatItems.value.find((entry) => entry.id === sectionId);
    if (!item) return false;
    const el = resolveSectionElement(item);
    if (!el) return false;

    activeSectionId.value = item.id;
    scrollLocked = true;
    if (scrollLockTimer != null) {
      window.clearTimeout(scrollLockTimer);
    }
    if (typeof el.scrollIntoView === "function") {
      el.scrollIntoView({ behavior: "smooth", block: "start" });
    }
    if (shouldFlash) {
      flashElement(el);
    }
    scrollLockTimer = window.setTimeout(() => {
      scrollLocked = false;
      scrollLockTimer = null;
    }, 550);
    return true;
  }

  const sectionSignature = computed(() =>
    currentTabFlatItems.value.map((item) => item.id).join("|"),
  );

  watch(
    [activeTab, sectionSignature],
    async () => {
      await nextTick();
      setupScrollSpy();
      if (requestedSectionId.value) {
        scrollToSectionById(requestedSectionId.value, true);
      }
    },
    { flush: "post" },
  );

  watch(
    requestedSectionId,
    async (sectionId) => {
      if (!sectionId) return;
      await nextTick();
      scrollToSectionById(sectionId, true);
    },
    { flush: "post" },
  );

  onMounted(async () => {
    await nextTick();
    setupScrollSpy();
    if (requestedSectionId.value) {
      scrollToSectionById(requestedSectionId.value, true);
    }
  });

  onBeforeUnmount(() => {
    disconnectObserver();
    if (scrollLockTimer != null) {
      window.clearTimeout(scrollLockTimer);
    }
    if (highlightTimer != null) {
      window.clearTimeout(highlightTimer);
    }
    if (highlightedElement) {
      highlightedElement.classList.remove("settings-section-flash");
    }
  });

  return {
    activeSectionId,
    scrollToSectionById,
  };
}
