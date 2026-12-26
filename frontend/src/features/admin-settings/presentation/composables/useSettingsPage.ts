import { computed, onMounted, reactive, ref } from "vue";
import { useI18n } from "vue-i18n";
import { useAuthStore } from "@/features/auth";
import { useClipboard } from "@/common/composables/useClipboard";
import {
  isStepUpBlocked,
  isStepUpCancelled,
  stepUpBlockReason,
  useStepUp,
} from "@/common/composables/useStepUp";
import { useAppStore } from "@/core/stores/appStore";
import { extractApiErrorMessage } from "@/core/utils/apiError";
import { getSettings } from "@/features/admin-settings/data/datasources/adminSettingsQueries";
import { updateSettings } from "@/features/admin-settings/data/datasources/adminSettingsActions";
import { useAdminSettingsStore } from "@/features/admin-settings/presentation/stores/adminSettingsStore";
import { loginAgreementRoutePath } from "./settingsAgreementResolver";
import type { FrontendAssetSettings } from "@/features/admin-settings/data/dtos/systemSettingsDtos";
import { createSettingsForm } from "./settingsForm";
import { hydrateSettingsFormFromResponse } from "./settingsLoadHydration";
import { buildSettingsSavePayload } from "./settingsSavePayload";
import { prepareSettingsSave } from "./settingsSavePreparation";
import { applySettingsSaveResponse } from "./settingsSaveResponse";
import { showSettingsSaveValidationError } from "./settingsValidationToast";
import { useSettingsAdminApiKeys } from "./useSettingsAdminApiKeys";
import { useSettingsClaudePromptBlocks } from "./useSettingsClaudePromptBlocks";
import { useSettingsGatewayPolicies } from "./useSettingsGatewayPolicies";
import { useSettingsIdentityAccess } from "./useSettingsIdentityAccess";
import { useSettingsPaymentProviders } from "./useSettingsPaymentProviders";
import { useSettingsRegistrationDefaults } from "./useSettingsRegistrationDefaults";
import { useSettingsSchedulerViewModel } from "./useSettingsSchedulerViewModel";
import { useSettingsSmtpTest } from "./useSettingsSmtpTest";
import { useSettingsStructuredEditors } from "./useSettingsStructuredEditors";
import {
  useSettingsTabsNavigation,
  type SettingsTab,
} from "./useSettingsTabsNavigation";
import { useSettingsWebSearch } from "./useSettingsWebSearch";

export function useSettingsPage() {
  const { t, locale } = useI18n();
  const appStore = useAppStore();
  const authStore = useAuthStore();
  const settingsStepUp = useStepUp();
  const adminSettingsStore = useAdminSettingsStore();
  const { copyToClipboard } = useClipboard();

  const isZhLocale = computed(() => locale.value.startsWith("zh"));
  function localText(zh: string, en: string): string {
    return isZhLocale.value ? zh : en;
  }

  const paymentGuideHref = computed(() =>
    locale.value.startsWith("zh")
      ? "https://github.com/DR-lin-eng/sub2api-no2api/blob/main/docs/PAYMENT_CN.md"
      : "https://github.com/DR-lin-eng/sub2api-no2api/blob/main/docs/PAYMENT.md",
  );

  const paymentMethodsHref = computed(() =>
    locale.value.startsWith("zh")
      ? "https://github.com/DR-lin-eng/sub2api-no2api/blob/main/docs/PAYMENT_CN.md#支持的支付方式"
      : "https://github.com/DR-lin-eng/sub2api-no2api/blob/main/docs/PAYMENT.md#supported-payment-methods",
  );

  const loadedTabData = new Set<SettingsTab>();
  let ensureTabDataLoaded: (tab: SettingsTab) => void = () => {};

  const tabsNav = useSettingsTabsNavigation({
    isAdmin: () => authStore.isAdmin,
    onActivateTab: (tab) => ensureTabDataLoaded(tab),
  });

  const loading = ref(true);
  const loadFailed = ref(false);
  const loadErrorMessage = ref("");
  const saving = ref(false);
  const form = reactive(createSettingsForm(localText));
  let savedResetFrontends: string[] = [];
  let savedAssets: FrontendAssetSettings | undefined;

  const claudePrompt = useSettingsClaudePromptBlocks(form, t);
  const identityAccess = useSettingsIdentityAccess(form, t, localText, copyToClipboard);
  const registrationDefaults = useSettingsRegistrationDefaults(form, t, localText);
  const structuredEditors = useSettingsStructuredEditors(form);
  const schedulerVm = useSettingsSchedulerViewModel(form, t);
  const smtpTest = useSettingsSmtpTest(form);
  const adminApiKeys = useSettingsAdminApiKeys(copyToClipboard, settingsStepUp);
  const gatewayPolicies = useSettingsGatewayPolicies();
  const webSearch = useSettingsWebSearch();
  const paymentProviders = useSettingsPaymentProviders(form, saveSettings);

  ensureTabDataLoaded = (tab: SettingsTab): void => {
    if (loadedTabData.has(tab)) return;
    loadedTabData.add(tab);

    switch (tab) {
      case "users":
        void registrationDefaults.loadSubscriptionGroups();
        break;
      case "security":
        tabsNav.panelRateLimitSettingsMounted.value = true;
        if (authStore.isAdmin) {
          void adminApiKeys.loadAdminApiKey();
          void adminApiKeys.loadScopedAdminApiKeys();
        }
        break;
      case "gateway":
        void webSearch.loadWebSearchConfig();
        void gatewayPolicies.loadUpstreamBillingProbeSettings();
        void gatewayPolicies.loadOllamaCloudUsageSettings();
        void gatewayPolicies.loadOAuth401CleanupSettings();
        void gatewayPolicies.loadOverloadCooldownSettings();
        void gatewayPolicies.loadRateLimit429CooldownSettings();
        void gatewayPolicies.loadGlobalTempUnschedulableSettings();
        void gatewayPolicies.loadCodexSimulationSettings();
        void gatewayPolicies.loadStreamTimeoutSettings();
        void gatewayPolicies.loadRectifierSettings();
        void gatewayPolicies.loadBetaPolicySettings();
        break;
      case "payment":
        void paymentProviders.loadProviders();
        break;
      default:
        break;
    }
  };

  // Keep this baseline local to the loaded page. A save from another tab can
  // change any of these values while this form remains open.
  const securityKeys = [
    "totp_enabled", "passkey_enabled", "session_binding_enabled", "step_up_enabled",
  ] as const;
  const savedSecurity = new Map<(typeof securityKeys)[number], boolean>();

  async function loadSettings() {
    loading.value = true;
    loadFailed.value = false;
    loadErrorMessage.value = "";
    try {
      const settings = await getSettings();
      savedAssets = settings.frontend_assets;
      savedResetFrontends = [...(settings.frontend_url_allowlist ?? [])];
      form.frontend_url_allowlist = [...savedResetFrontends];
      hydrateSettingsFormFromResponse({
        settings,
        form,
        localText,
        normalizeHumanVerificationProvider:
          identityAccess.normalizeHumanVerificationProvider,
        clientIPTrustedProxiesText: identityAccess.clientIPTrustedProxiesText,
        loadClaudeOAuthSystemPromptBlocks:
          claudePrompt.loadClaudeOAuthSystemPromptBlocks,
        codexBlacklistRows: structuredEditors.codexBlacklistRows,
        codexWhitelistRows: structuredEditors.codexWhitelistRows,
        codexFingerprintRows: structuredEditors.codexFingerprintRows,
        parseCodexEntriesToRows: structuredEditors.parseCodexEntriesToRows,
        parseFingerprintSignalsToRows:
          structuredEditors.parseFingerprintSignalsToRows,
        defaultFingerprintSignalRows:
          structuredEditors.defaultFingerprintSignalRows,
        authSourceDefaults: registrationDefaults.authSourceDefaults,
        registrationEmailSuffixWhitelistTags:
          registrationDefaults.registrationEmailSuffixWhitelistTags,
        registrationEmailSuffixWhitelistDraft:
          registrationDefaults.registrationEmailSuffixWhitelistDraft,
        tablePageSizeOptionsInput: structuredEditors.tablePageSizeOptionsInput,
        formatTablePageSizeOptions: structuredEditors.formatTablePageSizeOptions,
        smtpPasswordManuallyEdited: smtpTest.smtpPasswordManuallyEdited,
        openaiFastPolicyForm: gatewayPolicies.openaiFastPolicyForm,
        openaiFastPolicyLoaded: gatewayPolicies.openaiFastPolicyLoaded,
      });
      for (const key of securityKeys) savedSecurity.set(key, form[key]);
    } catch (error: unknown) {
      loadFailed.value = true;
      const message = extractApiErrorMessage(
        error,
        t("admin.settings.failedToLoad"),
      );
      loadErrorMessage.value = message;
      appStore.showError(message);
    } finally {
      loading.value = false;
    }
  }

  async function retryLoadSettings() {
    await loadSettings();
    if (!loadFailed.value) {
      ensureTabDataLoaded(tabsNav.activeTab.value);
    }
  }

  async function saveSettings() {
    saving.value = true;
    try {
      const preparation = prepareSettingsSave({
        form,
        tablePageSizeOptionsInput: structuredEditors.tablePageSizeOptionsInput.value,
        authSourceDefaults: registrationDefaults.authSourceDefaults,
        authSourceDefaultsMeta: registrationDefaults.authSourceDefaultsMeta.value,
        parseTablePageSizeOptionsInput:
          structuredEditors.parseTablePageSizeOptionsInput,
        normalizeLoginAgreementDocumentsForSave:
          structuredEditors.normalizeLoginAgreementDocumentsForSave,
        findDuplicateLoginAgreementDocumentId:
          structuredEditors.findDuplicateLoginAgreementDocumentId,
        findDuplicateDefaultSubscription:
          registrationDefaults.findDuplicateDefaultSubscription,
        syncWeChatConnectMode: identityAccess.syncWeChatConnectMode,
        serializeClaudeOAuthSystemPromptBlocks:
          claudePrompt.serializeClaudeOAuthSystemPromptBlocks,
      });
      if (!preparation.ok) {
        showSettingsSaveValidationError(preparation.error, {
          t,
          localText,
          showError: appStore.showError,
        });
        return;
      }

      const payload = buildSettingsSavePayload({
        savedAssets: authStore.isAdmin ? savedAssets : undefined,
        form,
        normalizedDefaultSubscriptions:
          preparation.normalizedDefaultSubscriptions,
        registrationEmailSuffixWhitelistTags:
          registrationDefaults.registrationEmailSuffixWhitelistTags.value,
        clientIPTrustedProxies: identityAccess.parseClientIPTrustedProxies(
          identityAccess.clientIPTrustedProxiesText.value,
        ),
        wechatStoredMode: preparation.wechatStoredMode,
        claudeOAuthSystemPromptBlocksJSON:
          preparation.claudeOAuthSystemPromptBlocksJSON,
        codexFingerprintSignalsJSON:
          structuredEditors.serializeFingerprintRowsToJSON(
            structuredEditors.codexFingerprintRows.value,
          ),
        codexBlacklistJSON: structuredEditors.serializeCodexRowsToJSON(
          structuredEditors.codexBlacklistRows.value,
        ),
        codexWhitelistJSON: structuredEditors.serializeCodexRowsToJSON(
          structuredEditors.codexWhitelistRows.value,
        ),
        currentOrigin: identityAccess.currentOrigin,
        openaiFastPolicyLoaded: gatewayPolicies.openaiFastPolicyLoaded.value,
        openaiFastPolicyRules: gatewayPolicies.openaiFastPolicyForm.rules,
        authSourceDefaults: registrationDefaults.authSourceDefaults,
      });

      const resetFrontends = form.frontend_url_allowlist;
      if (JSON.stringify(resetFrontends) === JSON.stringify(savedResetFrontends)) {
        delete payload.frontend_url_allowlist;
      }
      const submitted = securityKeys.map(key => [key, form[key]] as const);
      for (const [key, value] of submitted) {
        if (!savedSecurity.has(key) || savedSecurity.get(key) === value) delete payload[key];
      }
      const updated = await settingsStepUp.run(() => updateSettings(payload));
      const pending = submitted.filter(([key, value]) => form[key] !== value)
        .map(([key]) => [key, form[key]] as const);
      const pendingResetFrontends = form.frontend_url_allowlist !== resetFrontends ? form.frontend_url_allowlist : undefined;
      savedResetFrontends = [...(updated.frontend_url_allowlist ?? [])];
      savedAssets = updated.frontend_assets ? { ...updated.frontend_assets } : undefined;
      applySettingsSaveResponse({
        form,
        updated,
        normalizeHumanVerificationProvider:
          identityAccess.normalizeHumanVerificationProvider,
        clientIPTrustedProxiesText: identityAccess.clientIPTrustedProxiesText,
        authSourceDefaults: registrationDefaults.authSourceDefaults,
        registrationEmailSuffixWhitelistTags:
          registrationDefaults.registrationEmailSuffixWhitelistTags,
        registrationEmailSuffixWhitelistDraft:
          registrationDefaults.registrationEmailSuffixWhitelistDraft,
        tablePageSizeOptionsInput: structuredEditors.tablePageSizeOptionsInput,
        formatTablePageSizeOptions: structuredEditors.formatTablePageSizeOptions,
        smtpPasswordManuallyEdited: smtpTest.smtpPasswordManuallyEdited,
        openaiFastPolicyForm: gatewayPolicies.openaiFastPolicyForm,
        openaiFastPolicyLoaded: gatewayPolicies.openaiFastPolicyLoaded,
      });

      for (const [key, value] of submitted) {
        savedSecurity.set(key, updated[key] ?? value);
      }
      for (const [key, value] of pending) form[key] = value;
      form.frontend_url_allowlist = pendingResetFrontends ?? [...savedResetFrontends];

      const wsOk = webSearch.webSearchConfigLoaded.value
        ? await webSearch.saveWebSearchConfig()
        : true;
      await appStore.fetchPublicSettings(true);
      await adminSettingsStore.fetch(true);
      if (wsOk) {
        appStore.showSuccess(t("admin.settings.settingsSaved"));
      }
    } catch (error: unknown) {
      if (isStepUpCancelled(error)) return;
      if (isStepUpBlocked(error)) {
        appStore.showError(
          stepUpBlockReason(error) === "STEP_UP_ADMIN_API_KEY_FORBIDDEN"
            ? t("stepUp.adminApiKeyForbidden")
            : t("stepUp.notEnabled"),
        );
        return;
      }
      if (
        (error as { reason?: string })?.reason === "STEP_UP_ENABLE_REQUIRES_TOTP"
      ) {
        appStore.showError(t("admin.settings.security.stepUpEnableRequiresTotp"));
        return;
      }
      appStore.showError(
        extractApiErrorMessage(error, t("admin.settings.failedToSave")),
      );
    } finally {
      saving.value = false;
    }
  }

  onMounted(() => {
    void loadSettings();
    ensureTabDataLoaded(tabsNav.activeTab.value);
  });

  return {
    ...tabsNav,
    ...claudePrompt,
    ...identityAccess,
    ...registrationDefaults,
    ...structuredEditors,
    ...schedulerVm,
    ...smtpTest,
    ...adminApiKeys,
    ...gatewayPolicies,
    ...webSearch,
    ...paymentProviders,
    form,
    isZhLocale,
    loadErrorMessage,
    loadFailed,
    loading,
    localText,
    loginAgreementRoutePath,
    paymentGuideHref,
    paymentMethodsHref,
    retryLoadSettings,
    saveSettings,
    saving,
    settingsStepUp,
    t,
  };
}

export type SettingsPageContext = ReturnType<typeof useSettingsPage>;
