import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, reactive } from "vue";
import { flushPromises, mount } from "@vue/test-utils";

const {
  authState,
  routeQuery,
  routerReplace,
  getSettings,
  updateSettings,
  getWebSearchEmulationConfig,
  updateWebSearchEmulationConfig,
  getAdminApiKey,
  listAdminApiKeys,
  getOverloadCooldownSettings,
  getRateLimit429CooldownSettings,
  getOAuth401CleanupSettings,
  getGlobalTempUnschedulableSettings,
  getCodexSimulationSettings,
  getStreamTimeoutSettings,
  getRectifierSettings,
  getBetaPolicySettings,
  getUpstreamBillingProbeSettings,
  getOllamaCloudUsageSettings,
  getGroups,
  listProxies,
  getProviders,
  listAffiliateUsers,
  fetchPublicSettings,
  adminSettingsFetch,
  showError,
  showSuccess,
} = vi.hoisted(() => ({
  authState: { isAdmin: true },
  routeQuery: {} as Record<string, string | undefined>,
  routerReplace: vi.fn(),
  getSettings: vi.fn(),
  updateSettings: vi.fn(),
  getWebSearchEmulationConfig: vi.fn(),
  updateWebSearchEmulationConfig: vi.fn(),
  getAdminApiKey: vi.fn(),
  listAdminApiKeys: vi.fn(),
  getOverloadCooldownSettings: vi.fn(),
  getRateLimit429CooldownSettings: vi.fn(),
  getOAuth401CleanupSettings: vi.fn(),
  getGlobalTempUnschedulableSettings: vi.fn(),
  getCodexSimulationSettings: vi.fn(),
  getStreamTimeoutSettings: vi.fn(),
  getRectifierSettings: vi.fn(),
  getBetaPolicySettings: vi.fn(),
  getUpstreamBillingProbeSettings: vi.fn(),
  getOllamaCloudUsageSettings: vi.fn(),
  getGroups: vi.fn(),
  listProxies: vi.fn(),
  getProviders: vi.fn(),
  listAffiliateUsers: vi.fn(),
  fetchPublicSettings: vi.fn(),
  adminSettingsFetch: vi.fn(),
  showError: vi.fn(),
  showSuccess: vi.fn(),
}));

vi.mock("vue-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("vue-router")>()),
  useRoute: () => ({ query: reactive(routeQuery) }),
  useRouter: () => ({
    replace: (target: { query?: Record<string, string | undefined> }) => {
      routerReplace(target);
      if (target.query) {
        for (const key of Object.keys(routeQuery)) {
          delete routeQuery[key];
        }
        Object.assign(routeQuery, target.query);
      }
    },
  }),
}));

vi.mock("@/features/auth", () => ({
  useAuthStore: () => ({
    get isAdmin() {
      return authState.isAdmin;
    },
    hasPermission: () => true,
  }),
}));

vi.mock("vue-i18n", async (importOriginal) => {
  const actual = await importOriginal<typeof import("vue-i18n")>();
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key,
      locale: { value: "zh-CN" },
    }),
  };
});

vi.mock("@/features/admin-settings/data/datasources/registrationEmailBlacklistDatasource", () => ({
  getRegistrationEmailBlacklist: vi.fn().mockResolvedValue({ emails: [], max: 20000 }),
  updateRegistrationEmailBlacklist: vi.fn(),
}));

vi.mock(
  "@/features/admin-settings/data/datasources/adminSettingsQueries",
  async (importOriginal) => ({
    ...(await importOriginal<
      typeof import("@/features/admin-settings/data/datasources/adminSettingsQueries")
    >()),
    getSettings,
    getWebSearchEmulationConfig,
    getAdminApiKey,
    listAdminApiKeys,
    getOverloadCooldownSettings,
    getRateLimit429CooldownSettings,
    getOpenAIImagesOAuthUnavailableCooldownSettings: vi
      .fn()
      .mockResolvedValue({ cooldown_minutes: 30 }),
    getOAuth401CleanupSettings,
    getGlobalTempUnschedulableSettings,
    getCodexSimulationSettings,
    getStreamTimeoutSettings,
    getRectifierSettings,
    getBetaPolicySettings,
    getEmailTemplates: vi.fn().mockResolvedValue({ items: [] }),
    getEmailTemplate: vi.fn().mockResolvedValue({}),
    getPanelRateLimitSettings: vi.fn().mockResolvedValue({}),
  }),
);

vi.mock(
  "@/features/admin-settings/data/datasources/adminSettingsActions",
  async (importOriginal) => ({
    ...(await importOriginal<
      typeof import("@/features/admin-settings/data/datasources/adminSettingsActions")
    >()),
    updateSettings,
    updateWebSearchEmulationConfig,
  }),
);

vi.mock(
  "@/features/admin-accounts/data/datasources/adminAccountsDatasource",
  () => {
    const accountsAPI = {
      getUpstreamBillingProbeSettings,
      updateUpstreamBillingProbeSettings: vi.fn(),
      getOllamaCloudUsageSettings,
      updateOllamaCloudUsageSettings: vi.fn(),
    };
    return { accountsAPI, default: accountsAPI };
  },
);

vi.mock(
  "@/features/admin-groups/data/datasources/adminGroupQueries",
  async (importOriginal) => ({
    ...(await importOriginal<
      typeof import("@/features/admin-groups/data/datasources/adminGroupQueries")
    >()),
    getAll: getGroups,
  }),
);

vi.mock(
  "@/features/admin-proxies/data/datasources/adminProxiesDatasource",
  () => {
    const proxiesAPI = { list: listProxies };
    return { proxiesAPI, default: proxiesAPI };
  },
);

vi.mock(
  "@/features/admin-orders/data/datasources/adminPaymentQueries",
  async (importOriginal) => ({
    ...(await importOriginal<
      typeof import("@/features/admin-orders/data/datasources/adminPaymentQueries")
    >()),
    getProviders,
  }),
);

vi.mock(
  "@/features/affiliate/data/datasources/adminAffiliatesDatasource",
  () => {
    const affiliatesAPI = {
      listUsers: listAffiliateUsers,
    };
    return { affiliatesAPI, default: affiliatesAPI };
  },
);

vi.mock("@/core/stores/appStore", () => ({
  useAppStore: () => ({
    fetchPublicSettings,
    showError,
    showSuccess,
  }),
}));

vi.mock("@/features/admin-settings/presentation/stores/adminSettingsStore", () => ({
  useAdminSettingsStore: () => ({
    fetch: adminSettingsFetch,
  }),
}));

vi.mock("@/common/composables/useStepUp", () => ({
  useStepUp: () => ({
    run: <T,>(fn: () => Promise<T>) => fn(),
  }),
  isStepUpBlocked: () => false,
  isStepUpCancelled: () => false,
  stepUpBlockReason: () => "",
}));

vi.mock("@/common/composables/useClipboard", () => ({
  useClipboard: () => ({
    copyToClipboard: vi.fn(),
  }),
}));

import SettingsPage from "@/features/admin-settings/presentation/pages/SettingsPage.vue";

const AppLayoutStub = defineComponent({
  setup(_, { slots }) {
    return () => h("div", { class: "app-layout-stub" }, slots.default?.());
  },
});

const ToggleStub = defineComponent({
  props: { modelValue: { type: Boolean, default: false } },
  emits: ["update:modelValue"],
  setup(props, { emit }) {
    return () =>
      h("input", {
        type: "checkbox",
        checked: props.modelValue,
        onChange: (event: Event) =>
          emit("update:modelValue", (event.target as HTMLInputElement).checked),
      });
  },
});

const baseSettings = {
  site_name: "Sub2API",
  site_subtitle: "Gateway",
  table_default_page_size: 20,
  table_page_size_options: [10, 20, 50, 100],
  registration_enabled: true,
  email_verify_enabled: false,
  payment_enabled: true,
  affiliate_enabled: true,
  channel_monitor_enabled: true,
  client_ip_resolution_mode: "auto_compat",
  client_ip_resolution_status: {
    mode: "auto_compat",
    custom_prefix_count: 0,
    cloudflare_prefix_count: 0,
    cloudflare_ranges_source: "embedded",
  },
};

function mountPage() {
  return mount(SettingsPage, {
    global: {
      stubs: {
        AppLayout: AppLayoutStub,
        RouterLink: true,
        Select: true,
        Toggle: ToggleStub,
        Icon: true,
        ConfirmDialog: true,
        PaymentProviderList: true,
        PaymentProviderDialog: true,
        GroupBadge: true,
        GroupOptionItem: true,
        ProxySelector: true,
        ImageUpload: true,
        BackupSettings: true,
        PanelRateLimitSettingsCard: true,
        SettingsOAuth2ProviderPanel: true,
        TotpStepUpDialog: true,
        EmailTemplateEditor: true,
        RegistrationEmailBlacklistEditor: true,
      },
    },
  });
}

describe("SettingsPage P0 lazy loading, error retry, admin gating, and section navigation", () => {
  const originalIntersectionObserver = globalThis.IntersectionObserver;

  beforeEach(() => {
    vi.clearAllMocks();
    authState.isAdmin = true;
    for (const key of Object.keys(routeQuery)) {
      delete routeQuery[key];
    }

    getSettings.mockResolvedValue({ ...baseSettings });
    updateSettings.mockImplementation(async (payload) => ({ ...baseSettings, ...payload }));
    getWebSearchEmulationConfig.mockResolvedValue({ enabled: false, providers: [] });
    updateWebSearchEmulationConfig.mockResolvedValue({ enabled: false, providers: [] });
    getAdminApiKey.mockResolvedValue({ exists: false, masked_key: "" });
    listAdminApiKeys.mockResolvedValue({ items: [] });
    getOverloadCooldownSettings.mockResolvedValue({});
    getRateLimit429CooldownSettings.mockResolvedValue({});
    getOAuth401CleanupSettings.mockResolvedValue({ enabled: false });
    getGlobalTempUnschedulableSettings.mockResolvedValue({ enabled: false });
    getCodexSimulationSettings.mockResolvedValue({
      full_simulation_enabled: false,
      continuation_mode: "off",
      state_ttl_seconds: 604800,
      identity_secret_configured: false,
    });
    getStreamTimeoutSettings.mockResolvedValue({});
    getRectifierSettings.mockResolvedValue({});
    getBetaPolicySettings.mockResolvedValue({});
    getUpstreamBillingProbeSettings.mockResolvedValue({ enabled: false, interval_minutes: 30 });
    getOllamaCloudUsageSettings.mockResolvedValue({ enabled: false, interval_minutes: 60, debounce_minutes: 1 });
    getGroups.mockResolvedValue([]);
    listProxies.mockResolvedValue({ items: [] });
    getProviders.mockResolvedValue({ data: [] });
    listAffiliateUsers.mockResolvedValue({ items: [], total: 0 });
    fetchPublicSettings.mockResolvedValue(undefined);
    adminSettingsFetch.mockResolvedValue(undefined);
  });

  afterEach(() => {
    globalThis.IntersectionObserver = originalIntersectionObserver;
  });

  it("scrolls to a deep link after its first asynchronous tab mount", async () => {
    routeQuery.tab = "gateway";
    routeQuery.section = "gateway-ratelimit-429";
    const wrapper = mountPage();
    await flushPromises();
    await vi.dynamicImportSettled();
    await flushPromises();

    expect(wrapper.get("#settings-tab-gateway").attributes("aria-selected")).toBe("true");
    expect(wrapper.get(".settings-section-flash").text()).toContain("429");
    expect(getRateLimit429CooldownSettings).toHaveBeenCalledTimes(1);
    wrapper.unmount();
  });

  it("loads only main settings on initial general tab and defers tab-specific APIs until visited", async () => {
    const wrapper = mountPage();
    await flushPromises();

    // Only main settings should be loaded on initial general tab
    expect(getSettings).toHaveBeenCalledTimes(1);
    expect(getWebSearchEmulationConfig).not.toHaveBeenCalled();
    expect(listProxies).not.toHaveBeenCalled();
    expect(getGroups).not.toHaveBeenCalled();
    expect(getAdminApiKey).not.toHaveBeenCalled();
    expect(listAdminApiKeys).not.toHaveBeenCalled();
    expect(getProviders).not.toHaveBeenCalled();
    expect(getRateLimit429CooldownSettings).not.toHaveBeenCalled();
    expect(getUpstreamBillingProbeSettings).not.toHaveBeenCalled();
    expect(listAffiliateUsers).not.toHaveBeenCalled();

    // Saving from general tab before visiting gateway must not overwrite web search config
    await wrapper.get("form").trigger("submit.prevent");
    await flushPromises();
    expect(updateSettings).toHaveBeenCalledTimes(1);
    expect(updateWebSearchEmulationConfig).not.toHaveBeenCalled();

    // Visiting users loads subscription groups once
    await wrapper.get("#settings-tab-users").trigger("click");
    await flushPromises();
    expect(getGroups).toHaveBeenCalledTimes(1);

    // Visiting payment loads providers once
    await wrapper.get("#settings-tab-payment").trigger("click");
    await flushPromises();
    expect(getProviders).toHaveBeenCalledTimes(1);

    // Visiting features keeps only the affiliate feature toggle (custom users live under /admin/affiliates/settings)
    await wrapper.get("#settings-tab-features").trigger("click");
    await flushPromises();
    expect(listAffiliateUsers).not.toHaveBeenCalled();

    // Visiting gateway loads web search + gateway policies once
    await wrapper.get("#settings-tab-gateway").trigger("click");
    await flushPromises();
    expect(getWebSearchEmulationConfig).toHaveBeenCalledTimes(1);
    expect(getRateLimit429CooldownSettings).toHaveBeenCalledTimes(1);
    expect(getUpstreamBillingProbeSettings).toHaveBeenCalledTimes(1);

    // Revisiting gateway does not re-fetch
    await wrapper.get("#settings-tab-general").trigger("click");
    await wrapper.get("#settings-tab-gateway").trigger("click");
    await flushPromises();
    expect(getWebSearchEmulationConfig).toHaveBeenCalledTimes(1);
    expect(getRateLimit429CooldownSettings).toHaveBeenCalledTimes(1);
  });

  it("renders error state with retry action when loading settings fails instead of empty default form", async () => {
    getSettings
      .mockRejectedValueOnce(new Error("Network offline"))
      .mockResolvedValueOnce({ ...baseSettings, site_name: "Recovered Site" });

    const wrapper = mountPage();
    await flushPromises();

    expect(wrapper.find('[data-testid="settings-load-error"]').exists()).toBe(true);
    expect(wrapper.find("form").exists()).toBe(false);
    expect(wrapper.get('[data-testid="settings-load-error"]').text()).toContain("Network offline");

    await wrapper.get('[data-testid="settings-retry-load"]').trigger("click");
    await flushPromises();

    expect(getSettings).toHaveBeenCalledTimes(2);
    expect(wrapper.find('[data-testid="settings-load-error"]').exists()).toBe(false);
    expect(wrapper.find("form").exists()).toBe(true);
  });

  it("hides script delivery controls from staff and omits them on save", async () => {
    authState.isAdmin = false;
    getSettings.mockResolvedValue({
      ...baseSettings,
      frontend_assets: { enabled: true, china_origin: "https://static.example.org", global_origin: "local", unknown_region: "local" },
      frontend_asset_origins: ["https://static.example.org"],
    });
    const wrapper = mountPage();
    await flushPromises();
    expect(wrapper.find('[data-settings-section="frontend-assets"]').exists()).toBe(false);
    await wrapper.get("form").trigger("submit.prevent");
    await flushPromises();
    expect(updateSettings.mock.calls.at(-1)?.[0]).not.toHaveProperty("frontend_assets");
    wrapper.unmount();
  });

  it("gates admin API key panels, API requests, and nav items for non-full-admin users", async () => {
    authState.isAdmin = false;

    const wrapper = mountPage();
    await flushPromises();

    expect(wrapper.find("#settings-tab-permission-groups").exists()).toBe(false);
    expect(wrapper.find("#settings-tab-notifications").exists()).toBe(false);

    await wrapper.get("#settings-tab-security").trigger("click");
    await vi.dynamicImportSettled();
    await flushPromises();

    expect(getAdminApiKey).not.toHaveBeenCalled();
    expect(listAdminApiKeys).not.toHaveBeenCalled();
    expect(wrapper.find('[data-settings-section="security-scoped-api-keys"]').exists()).toBe(false);
    expect(wrapper.find('[data-testid="settings-nav-item-security-scoped-api-keys"]').exists()).toBe(false);
    expect(wrapper.find('[data-testid="settings-nav-item-security-oauth2-provider"]').exists()).toBe(false);
    expect(wrapper.find('[data-testid="settings-nav-item-security-registration"]').exists()).toBe(true);
  });

  it("renders collapsed floating minimap rail, supports direct tick jump, hover popover, cross-tab search, and single-card auto-hide", async () => {
    const scrollIntoViewMock = vi.fn();
    Element.prototype.scrollIntoView = scrollIntoViewMock;

    const wrapper = mountPage();
    await flushPromises();

    // General tab has 4 sections -> floating minimap rail visible, popover collapsed by default
    expect(wrapper.find('[data-testid="settings-section-nav"]').exists()).toBe(true);
    expect(wrapper.find('[data-testid="settings-section-rail"]').exists()).toBe(true);
    expect(wrapper.get('[data-testid="settings-section-popover"]').attributes("aria-hidden")).toBe("true");

    // Clicking a vertical minimap tick directly jumps to the target section
    await wrapper.get('[data-testid="settings-rail-tick-custom-menu"]').trigger("click");
    await flushPromises();
    expect(scrollIntoViewMock).toHaveBeenCalled();
    expect(
      wrapper.get('[data-testid="settings-rail-tick-custom-menu"]').attributes("aria-current"),
    ).toBe("location");
    expect(
      wrapper.get('[data-testid="settings-nav-item-custom-menu"]').attributes("aria-current"),
    ).toBe("location");
    expect(
      wrapper.get('[data-settings-section="custom-menu"]').classes(),
    ).toContain("settings-section-flash");
    expect(routerReplace).toHaveBeenCalledWith(
      expect.objectContaining({
        query: expect.objectContaining({
          tab: "general",
          section: "custom-menu",
        }),
      }),
    );

    // Hovering the minimap rail expands the floating directory popover
    await wrapper.get('[data-testid="settings-section-nav"]').trigger("mouseenter");
    await flushPromises();
    expect(wrapper.get('[data-testid="settings-section-popover"]').attributes("aria-hidden")).toBe("false");

    // Cross-tab search: search "429" from general tab -> match in gateway tab
    await wrapper.get('[data-testid="settings-section-search"]').setValue("429");
    await flushPromises();
    const crossResult = wrapper.get('[data-testid="settings-nav-search-cross-gateway-ratelimit-429"]');
    expect(crossResult.exists()).toBe(true);

    // Clicking cross-tab match switches to gateway tab with section query
    await crossResult.trigger("click");
    await vi.dynamicImportSettled();
    await flushPromises();
    expect(wrapper.get("#settings-tab-gateway").attributes("aria-selected")).toBe("true");
    expect(getRateLimit429CooldownSettings).toHaveBeenCalledTimes(1);
    expect(routerReplace).toHaveBeenCalledWith(
      expect.objectContaining({
        query: expect.objectContaining({
          tab: "gateway",
          section: "gateway-ratelimit-429",
        }),
      }),
    );

    // Escape closes the expanded popover
    document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
    await flushPromises();
    expect(wrapper.get('[data-testid="settings-section-popover"]').attributes("aria-hidden")).toBe("true");

    // Single-section tab (performance) hides the minimap rail, while top search trigger stays visible
    await wrapper.get("#settings-tab-performance").trigger("click");
    await flushPromises();
    expect(wrapper.find('[data-testid="settings-section-nav"]').exists()).toBe(false);
    expect(wrapper.find('[data-testid="settings-global-search-trigger"]').exists()).toBe(true);

    // Search from single-section tab jumps directly to another tab section
    await wrapper.get('[data-testid="settings-global-search-trigger"]').trigger("click");
    await flushPromises();
    await wrapper.get('[data-testid="settings-global-search-input"]').setValue("template");
    await flushPromises();
    await wrapper.get('[data-testid="settings-global-search-item-email-templates"]').trigger("click");
    await flushPromises();
    expect(wrapper.get("#settings-tab-email").attributes("aria-selected")).toBe("true");
  });

  it("updates active section via IntersectionObserver Scroll-Spy", async () => {
    let observerCallback: IntersectionObserverCallback | null = null;
    class MockIntersectionObserver {
      constructor(cb: IntersectionObserverCallback) {
        observerCallback = cb;
      }
      observe() {}
      unobserve() {}
      disconnect() {}
    }
    globalThis.IntersectionObserver =
      MockIntersectionObserver as unknown as typeof IntersectionObserver;

    const wrapper = mountPage();
    await flushPromises();

    const targetEl = wrapper.get('[data-settings-section="custom-menu"]').element;
    expect(observerCallback).not.toBeNull();
    observerCallback!(
      [
        {
          target: targetEl,
          isIntersecting: true,
          boundingClientRect: { top: 180 } as DOMRectReadOnly,
        } as IntersectionObserverEntry,
      ],
      {} as IntersectionObserver,
    );
    await flushPromises();

    expect(
      wrapper.get('[data-testid="settings-nav-item-custom-menu"]').attributes("aria-current"),
    ).toBe("location");
  });
});
