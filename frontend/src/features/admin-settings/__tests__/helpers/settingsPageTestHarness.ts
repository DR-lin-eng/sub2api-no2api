vi.mock("@/features/admin-settings/data/datasources/registrationEmailBlacklistDatasource", () => ({
  getRegistrationEmailBlacklist: vi.fn().mockResolvedValue({ emails: [], max: 20000 }),
  updateRegistrationEmailBlacklist: vi.fn(),
}));

import { vi } from "vitest";
import type { Component } from "vue";
import { mount } from "@vue/test-utils";

vi.mock("vue-router", async (importOriginal) => ({
 ...(await importOriginal<typeof import("vue-router")>()),
 useRoute: () => ({ query: {} }),
 useRouter: () => ({ replace: vi.fn() }),
}));

vi.mock("@/features/auth", () => ({ useAuthStore: () => ({ isAdmin: true, hasPermission: () => true }) }));

import SettingsView from "@/features/admin-settings/presentation/pages/SettingsPage.vue";
import PanelRateLimitSettingsCard from "@/features/admin-settings/presentation/widgets/PanelRateLimitSettingsCard.vue";

const {
  getSettings,
  updateSettings,
  getWebSearchEmulationConfig,
  updateWebSearchEmulationConfig,
  getAdminApiKey,
  getOverloadCooldownSettings,
  getRateLimit429CooldownSettings,
  updateRateLimit429CooldownSettings,
  getOpenAIImagesOAuthUnavailableCooldownSettings,
  updateOpenAIImagesOAuthUnavailableCooldownSettings,
  getOAuth401CleanupSettings,
  updateOAuth401CleanupSettings,
  getGlobalTempUnschedulableSettings,
  updateGlobalTempUnschedulableSettings,
  getCodexSimulationSettings,
  forceDisableCodexSimulationSettings,
  updateCodexSimulationSettings,
  syncCodexTurnStates,
  getEmailTemplates,
  getEmailTemplate,
  updateEmailTemplate,
  restoreOfficialEmailTemplate,
  previewEmailTemplate,
  getPanelRateLimitSettings,
  updatePanelRateLimitSettings,
  getStreamTimeoutSettings,
  updateStreamTimeoutSettings,
  getRectifierSettings,
  getBetaPolicySettings,
  getUpstreamBillingProbeSettings,
  updateUpstreamBillingProbeSettings,
  getOllamaCloudUsageSettings,
  updateOllamaCloudUsageSettings,
  getGroups,
  listProxies,
  getProviders,
  updateProvider,
  createProvider,
  deleteProvider,
  fetchPublicSettings,
  adminSettingsFetch,
  showError,
  showSuccess,
} = vi.hoisted(() => ({
  getSettings: vi.fn(),
  updateSettings: vi.fn(),
  getWebSearchEmulationConfig: vi.fn(),
  updateWebSearchEmulationConfig: vi.fn(),
  getAdminApiKey: vi.fn(),
  getOverloadCooldownSettings: vi.fn(),
  getRateLimit429CooldownSettings: vi.fn(),
  updateRateLimit429CooldownSettings: vi.fn(),
  getOpenAIImagesOAuthUnavailableCooldownSettings: vi.fn(),
  updateOpenAIImagesOAuthUnavailableCooldownSettings: vi.fn(),
  getOAuth401CleanupSettings: vi.fn(),
  updateOAuth401CleanupSettings: vi.fn(),
  getGlobalTempUnschedulableSettings: vi.fn(),
  updateGlobalTempUnschedulableSettings: vi.fn(),
  getCodexSimulationSettings: vi.fn(),
  forceDisableCodexSimulationSettings: vi.fn(),
  updateCodexSimulationSettings: vi.fn(),
  syncCodexTurnStates: vi.fn(),
  getEmailTemplates: vi.fn(),
  getEmailTemplate: vi.fn(),
  updateEmailTemplate: vi.fn(),
  restoreOfficialEmailTemplate: vi.fn(),
  previewEmailTemplate: vi.fn(),
  getPanelRateLimitSettings: vi.fn(),
  updatePanelRateLimitSettings: vi.fn(),
  getStreamTimeoutSettings: vi.fn(),
  updateStreamTimeoutSettings: vi.fn(),
  getRectifierSettings: vi.fn(),
  getBetaPolicySettings: vi.fn(),
  getUpstreamBillingProbeSettings: vi.fn().mockResolvedValue({
    enabled: true,
    interval_minutes: 30,
  }),
  updateUpstreamBillingProbeSettings: vi.fn().mockImplementation(async (payload) => payload),
  getOllamaCloudUsageSettings: vi.fn().mockResolvedValue({
    enabled: false,
    interval_minutes: 60,
    debounce_minutes: 1,
  }),
  updateOllamaCloudUsageSettings: vi.fn().mockImplementation(async (payload) => payload),
  getGroups: vi.fn(),
  listProxies: vi.fn(),
  getProviders: vi.fn(),
  updateProvider: vi.fn(),
  createProvider: vi.fn(),
  deleteProvider: vi.fn(),
  fetchPublicSettings: vi.fn(),
  adminSettingsFetch: vi.fn(),
  showError: vi.fn(),
  showSuccess: vi.fn(),
}));

const localeRef = vi.hoisted(() => ({ value: "zh-CN" }));

vi.mock("@/api", () => ({
  adminAPI: {
    settings: {
      getSettings,
      updateSettings,
      getWebSearchEmulationConfig,
      updateWebSearchEmulationConfig,
      getAdminApiKey,
      getOverloadCooldownSettings,
      getRateLimit429CooldownSettings,
      updateRateLimit429CooldownSettings,
      getOpenAIImagesOAuthUnavailableCooldownSettings,
      updateOpenAIImagesOAuthUnavailableCooldownSettings,
      getOAuth401CleanupSettings,
      updateOAuth401CleanupSettings,
      getGlobalTempUnschedulableSettings,
      updateGlobalTempUnschedulableSettings,
      getPanelRateLimitSettings,
      updatePanelRateLimitSettings,
      getStreamTimeoutSettings,
      updateStreamTimeoutSettings,
      getRectifierSettings,
      getBetaPolicySettings,
    },
    accounts: {
      getUpstreamBillingProbeSettings,
      updateUpstreamBillingProbeSettings,
      getOllamaCloudUsageSettings,
      updateOllamaCloudUsageSettings,
    },
    groups: {
      getAll: getGroups,
    },
    proxies: {
      list: listProxies,
    },
    payment: {
      getProviders,
      updateProvider,
      createProvider,
      deleteProvider,
    },
  },
}));

vi.mock(
  "@/features/admin-settings/data/datasources/adminSettingsQueries",
  async (importOriginal) => {
    const actual = await importOriginal<
      typeof import("@/features/admin-settings/data/datasources/adminSettingsQueries")
    >();
    return {
      ...actual,
      getAdminApiKey,
      getBetaPolicySettings,
      getEmailTemplates,
      getEmailTemplate,
      getGlobalTempUnschedulableSettings,
      getCodexSimulationSettings,
      getOverloadCooldownSettings,
      getPanelRateLimitSettings,
      getRateLimit429CooldownSettings,
      getOpenAIImagesOAuthUnavailableCooldownSettings,
      getOAuth401CleanupSettings,
      getRectifierSettings,
      getSettings,
      getStreamTimeoutSettings,
      getWebSearchEmulationConfig,
      listAdminApiKeys: vi.fn().mockResolvedValue({ items: [] }),
    };
  },
);

vi.mock(
  "@/features/admin-settings/data/datasources/adminSettingsActions",
  async (importOriginal) => {
    const actual = await importOriginal<
      typeof import("@/features/admin-settings/data/datasources/adminSettingsActions")
    >();
    return {
      ...actual,
      createAdminApiKey: vi.fn(),
      deleteAdminApiKey: vi.fn(),
      updateEmailTemplate,
      restoreOfficialEmailTemplate,
      previewEmailTemplate,
      regenerateAdminApiKey: vi.fn(),
      resetWebSearchUsage: vi.fn(),
      revokeAdminApiKey: vi.fn(),
      rotateAdminApiKey: vi.fn(),
      sendTestEmail: vi.fn(),
      testSmtpConnection: vi.fn(),
      testWebSearchEmulation: vi.fn(),
      updateAdminApiKey: vi.fn(),
      updateBetaPolicySettings: vi.fn(),
      forceDisableCodexSimulationSettings,
      updateCodexSimulationSettings,
      syncCodexTurnStates,
      updateGlobalTempUnschedulableSettings,
      updateOverloadCooldownSettings: vi.fn(),
      updatePanelRateLimitSettings,
      updateRateLimit429CooldownSettings,
      updateOpenAIImagesOAuthUnavailableCooldownSettings,
      updateOAuth401CleanupSettings,
      updateRectifierSettings: vi.fn(),
      updateSettings,
      updateStreamTimeoutSettings,
      updateWebSearchEmulationConfig,
    };
  },
);

vi.mock(
  "@/features/admin-accounts/data/datasources/adminAccountsDatasource",
  () => {
    const accountsAPI = {
      getUpstreamBillingProbeSettings,
      updateUpstreamBillingProbeSettings,
      getOllamaCloudUsageSettings,
      updateOllamaCloudUsageSettings,
    };
    return { accountsAPI, default: accountsAPI };
  },
);

vi.mock(
  "@/features/admin-groups/data/datasources/adminGroupQueries",
  async (importOriginal) => {
    const actual = await importOriginal<
      typeof import("@/features/admin-groups/data/datasources/adminGroupQueries")
    >();
    return { ...actual, getAll: getGroups };
  },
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
  "@/features/admin-orders/data/datasources/adminPaymentActions",
  async (importOriginal) => ({
    ...(await importOriginal<
      typeof import("@/features/admin-orders/data/datasources/adminPaymentActions")
    >()),
    updateProvider,
    createProvider,
    deleteProvider,
  }),
);

vi.mock(
  "@/features/affiliate/data/datasources/adminAffiliatesDatasource",
  () => {
    const affiliatesAPI = {
      listUsers: vi.fn().mockResolvedValue({ items: [], total: 0 }),
      lookupUsers: vi.fn().mockResolvedValue([]),
      updateUserSettings: vi.fn().mockResolvedValue(undefined),
      clearUserSettings: vi.fn().mockResolvedValue(undefined),
      batchSetRate: vi.fn().mockResolvedValue(undefined),
    };
    return { affiliatesAPI, default: affiliatesAPI };
  },
);

vi.mock("@/stores", () => ({
  useAppStore: () => ({
    showError,
    showSuccess,
    showWarning: vi.fn(),
    showInfo: vi.fn(),
    fetchPublicSettings,
  }),
}));

vi.mock("@/core/stores/appStore", () => ({
  useAppStore: () => ({
    showError,
    showSuccess,
    showWarning: vi.fn(),
    showInfo: vi.fn(),
    fetchPublicSettings,
  }),
}));

vi.mock("@/features/admin-settings/presentation/stores/adminSettingsStore", () => ({
  useAdminSettingsStore: () => ({
    fetch: adminSettingsFetch,
  }),
}));

vi.mock("@/common/composables/useClipboard", () => ({
  useClipboard: () => ({
    copyToClipboard: vi.fn(),
  }),
}));

vi.mock("@/core/utils/apiError", () => ({
  extractApiErrorMessage: () => "error",
}));

import {
  AppLayoutStub,
  ImageUploadStub,
  SelectStub,
  ToggleStub,
  baseSettingsResponse,
  settingsTestTranslations,
} from "./settingsPageTestFixtures";

vi.mock("vue-i18n", async () => {
  const actual = await vi.importActual<typeof import("vue-i18n")>("vue-i18n");
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params?: Record<string, string>) =>
        (settingsTestTranslations[key] ?? key).replace(/\{(\w+)\}/g, (_, token) => params?.[token] ?? `{${token}}`),
      locale: localeRef,
    }),
  };
});

export function mountView(extraStubs: Record<string, Component | boolean> = {}) {
  return mount(SettingsView, {
    global: {
      stubs: {
        AppLayout: AppLayoutStub,
        RouterLink: true,
        Select: SelectStub,
        Toggle: ToggleStub,
        Icon: true,
        ConfirmDialog: true,
        PaymentProviderList: true,
        PaymentProviderDialog: true,
        GroupBadge: true,
        GroupOptionItem: true,
        ProxySelector: true,
        ImageUpload: ImageUploadStub,
        BackupSettings: true,
        PanelRateLimitSettingsCard: true,
        SettingsOAuth2ProviderPanel: true,
        ...extraStubs,
      },
    },
  });
}

export function resetSettingsPageMocks(
  settingsOverrides: Record<string, unknown> = {},
) {

    getSettings.mockReset();
    updateSettings.mockReset();
    getWebSearchEmulationConfig.mockReset();
    updateWebSearchEmulationConfig.mockReset();
    getAdminApiKey.mockReset();
    getOverloadCooldownSettings.mockReset();
    getRateLimit429CooldownSettings.mockReset();
    updateRateLimit429CooldownSettings.mockReset();
    getOpenAIImagesOAuthUnavailableCooldownSettings.mockReset();
    updateOpenAIImagesOAuthUnavailableCooldownSettings.mockReset();
    getOAuth401CleanupSettings.mockReset();
    updateOAuth401CleanupSettings.mockReset();
    getGlobalTempUnschedulableSettings.mockReset();
    updateGlobalTempUnschedulableSettings.mockReset();
    getCodexSimulationSettings.mockReset();
    forceDisableCodexSimulationSettings.mockReset();
    updateCodexSimulationSettings.mockReset();
    syncCodexTurnStates.mockReset();
    getEmailTemplates.mockReset();
    getEmailTemplate.mockReset();
    updateEmailTemplate.mockReset();
    restoreOfficialEmailTemplate.mockReset();
    previewEmailTemplate.mockReset();
    getPanelRateLimitSettings.mockReset();
    updatePanelRateLimitSettings.mockReset();
    getStreamTimeoutSettings.mockReset();
    updateStreamTimeoutSettings.mockReset();
    getRectifierSettings.mockReset();
    getBetaPolicySettings.mockReset();
    getUpstreamBillingProbeSettings.mockReset();
    updateUpstreamBillingProbeSettings.mockReset();
    getOllamaCloudUsageSettings.mockReset();
    updateOllamaCloudUsageSettings.mockReset();
    getGroups.mockReset();
    listProxies.mockReset();
    getProviders.mockReset();
    updateProvider.mockReset();
    createProvider.mockReset();
    deleteProvider.mockReset();
    fetchPublicSettings.mockReset();
    adminSettingsFetch.mockReset();
    showError.mockReset();
    showSuccess.mockReset();
    localeRef.value = "zh-CN";

    getSettings.mockResolvedValue({ ...baseSettingsResponse });
    updateSettings.mockImplementation(async (payload) => ({
      ...baseSettingsResponse,
      ...payload,
    }));
    getWebSearchEmulationConfig.mockResolvedValue({
      enabled: false,
      providers: [],
    });
    updateWebSearchEmulationConfig.mockResolvedValue({
      enabled: false,
      providers: [],
    });
    getAdminApiKey.mockResolvedValue({
      exists: false,
      masked_key: "",
    });
    getOverloadCooldownSettings.mockResolvedValue({
      enabled: true,
      cooldown_minutes: 10,
    });
    getRateLimit429CooldownSettings.mockResolvedValue({
      enabled: true,
      cooldown_seconds: 5,
      auto_disable_enabled: false,
      auto_disable_threshold: 3,
      auto_disable_quota_check_enabled: false,
      auto_enable_after_quota_reset_enabled: false,
      auto_enable_when_quota_available_enabled: false,
    });
    updateRateLimit429CooldownSettings.mockImplementation(async (payload) => payload);
    getOpenAIImagesOAuthUnavailableCooldownSettings.mockResolvedValue({
      cooldown_minutes: 30,
    });
    updateOpenAIImagesOAuthUnavailableCooldownSettings.mockImplementation(
      async (payload) => payload,
    );
    getOAuth401CleanupSettings.mockResolvedValue({ enabled: false });
    updateOAuth401CleanupSettings.mockImplementation(async (payload) => payload);
    getGlobalTempUnschedulableSettings.mockResolvedValue({ enabled: true });
    updateGlobalTempUnschedulableSettings.mockImplementation(
      async (payload) => payload,
    );
    getCodexSimulationSettings.mockResolvedValue({
      full_simulation_enabled: false,
      turn_state_replay_enabled: false,
      turn_state_auto_replay_enabled: false,
      turn_state_target_length: 292,
      turn_state_watch_models: [],
      turn_states: [],
      continuation_mode: "off",
      state_ttl_seconds: 604800,
      identity_secret_configured: false,
    });
    updateCodexSimulationSettings.mockImplementation(async (payload) => ({
      ...payload,
      identity_secret_configured: true,
    }));
    forceDisableCodexSimulationSettings.mockResolvedValue({
      full_simulation_enabled: false,
      turn_state_replay_enabled: false,
      turn_state_auto_replay_enabled: false,
      turn_state_target_length: 292,
      turn_state_watch_models: [],
      turn_states: [],
      continuation_mode: "off",
      state_ttl_seconds: 604800,
      identity_secret_configured: true,
    });
    getEmailTemplates.mockResolvedValue({ events: [], locales: [] });
    getPanelRateLimitSettings.mockResolvedValue({
      enabled: true,
      user_rpm: 240,
      heavy_rpm: 60,
      exempt_admin: true,
      public_ip_rpm: 300,
    });
    updatePanelRateLimitSettings.mockImplementation(async (payload) => payload);
    getStreamTimeoutSettings.mockResolvedValue({
      response_header_timeout_degradation_enabled: true,
      response_header_timeout_seconds: 20,
      enabled: true,
      action: "temp_unsched",
      temp_unsched_minutes: 5,
      threshold_count: 3,
      threshold_window_minutes: 10,
      openai_first_output_timeout_seconds: 90,
      openai_high_effort_first_output_timeout_seconds: 180,
      stream_keepalive_interval_seconds: 10,
    });
    updateStreamTimeoutSettings.mockImplementation(async (payload) => payload);
    getRectifierSettings.mockResolvedValue({
      enabled: true,
      thinking_signature_enabled: true,
      thinking_budget_enabled: true,
      apikey_signature_enabled: false,
      apikey_signature_patterns: [],
    });
    getBetaPolicySettings.mockResolvedValue({
      rules: [],
    });
    getUpstreamBillingProbeSettings.mockResolvedValue({
      enabled: true,
      interval_minutes: 30,
    });
    updateUpstreamBillingProbeSettings.mockImplementation(async (payload) => payload);
    getOllamaCloudUsageSettings.mockResolvedValue({
      enabled: false,
      interval_minutes: 60,
      debounce_minutes: 1,
    });
    updateOllamaCloudUsageSettings.mockImplementation(async (payload) => payload);
    getGroups.mockResolvedValue([]);
    listProxies.mockResolvedValue({
      items: [],
    });
    getProviders.mockResolvedValue({
      data: [],
    });
    fetchPublicSettings.mockResolvedValue(undefined);
    adminSettingsFetch.mockResolvedValue(undefined);

  if (Object.keys(settingsOverrides).length > 0) {
    getSettings.mockResolvedValue({ ...baseSettingsResponse, ...settingsOverrides });
    updateSettings.mockImplementation(async (payload) => ({
      ...baseSettingsResponse,
      ...settingsOverrides,
      ...payload,
    }));
  }
}

export {
  AppLayoutStub,
  ImageUploadStub,
  PanelRateLimitSettingsCard,
  SelectStub,
  SettingsView,
  ToggleStub,
  adminSettingsFetch,
  baseSettingsResponse,
  createProvider,
  deleteProvider,
  fetchPublicSettings,
  forceDisableCodexSimulationSettings,
  getAdminApiKey,
  getBetaPolicySettings,
  getCodexSimulationSettings,
  getEmailTemplate,
  getEmailTemplates,
  getGlobalTempUnschedulableSettings,
  getGroups,
  getOAuth401CleanupSettings,
  getOllamaCloudUsageSettings,
  getOpenAIImagesOAuthUnavailableCooldownSettings,
  getOverloadCooldownSettings,
  getPanelRateLimitSettings,
  getProviders,
  getRateLimit429CooldownSettings,
  getRectifierSettings,
  getSettings,
  getStreamTimeoutSettings,
  getUpstreamBillingProbeSettings,
  getWebSearchEmulationConfig,
  listProxies,
  localeRef,
  previewEmailTemplate,
  restoreOfficialEmailTemplate,
  showError,
  showSuccess,
  syncCodexTurnStates,
  updateCodexSimulationSettings,
  updateEmailTemplate,
  updateGlobalTempUnschedulableSettings,
  updateOAuth401CleanupSettings,
  updateOllamaCloudUsageSettings,
  updateOpenAIImagesOAuthUnavailableCooldownSettings,
  updatePanelRateLimitSettings,
  updateProvider,
  updateRateLimit429CooldownSettings,
  updateSettings,
  updateStreamTimeoutSettings,
  updateUpstreamBillingProbeSettings,
  updateWebSearchEmulationConfig,
};
