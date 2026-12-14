import type { Ref } from "vue";
import {
  normalizeRechargeBonusMode,
  normalizeRechargeBonusTiers,
} from "@/features/billing/rechargeBonus";
import { normalizeRegistrationEmailSuffixDomains } from "@/core/utils/registrationEmailPolicy";
import {
  buildAuthSourceDefaultsState,
  defaultWeChatConnectScopesForMode,
  deriveWeChatConnectStoredMode,
  normalizeDefaultSubscriptionSettings,
  normalizePlatformQuotasMap,
  resolveWeChatConnectModeCapabilities,
  type AuthSourceDefaultsState,
  type SystemSettings,
} from "@/features/admin-settings/data/dtos/systemSettingsDtos";
import type { OpenAIFastPolicyRule } from "@/features/admin-settings/data/dtos/adminSettingsDtos";
import { defaultLoginAgreementDocuments } from "./settingsAgreementResolver";
import type { SettingsForm } from "./settingsForm";
import type {
  CodexClientRow,
  FingerprintSignalRow,
} from "./useSettingsStructuredEditors";

interface HydrateSettingsFormContext {
  settings: SystemSettings;
  form: SettingsForm;
  localText: (zh: string, en: string) => string;
  normalizeHumanVerificationProvider: () => void;
  clientIPTrustedProxiesText: Ref<string>;
  loadClaudeOAuthSystemPromptBlocks: () => void;
  codexBlacklistRows: Ref<CodexClientRow[]>;
  codexWhitelistRows: Ref<CodexClientRow[]>;
  codexFingerprintRows: Ref<FingerprintSignalRow[]>;
  parseCodexEntriesToRows: (raw: string) => CodexClientRow[];
  parseFingerprintSignalsToRows: (raw: string) => FingerprintSignalRow[];
  defaultFingerprintSignalRows: () => FingerprintSignalRow[];
  authSourceDefaults: AuthSourceDefaultsState;
  registrationEmailSuffixWhitelistTags: Ref<string[]>;
  registrationEmailSuffixWhitelistDraft: Ref<string>;
  tablePageSizeOptionsInput: Ref<string>;
  formatTablePageSizeOptions: (options: number[]) => string;
  smtpPasswordManuallyEdited: Ref<boolean>;
  openaiFastPolicyForm: { rules: OpenAIFastPolicyRule[] };
  openaiFastPolicyLoaded: Ref<boolean>;
}

export function hydrateSettingsFormFromResponse({
  settings,
  form,
  localText,
  normalizeHumanVerificationProvider,
  clientIPTrustedProxiesText,
  loadClaudeOAuthSystemPromptBlocks,
  codexBlacklistRows,
  codexWhitelistRows,
  codexFingerprintRows,
  parseCodexEntriesToRows,
  parseFingerprintSignalsToRows,
  defaultFingerprintSignalRows,
  authSourceDefaults,
  registrationEmailSuffixWhitelistTags,
  registrationEmailSuffixWhitelistDraft,
  tablePageSizeOptionsInput,
  formatTablePageSizeOptions,
  smtpPasswordManuallyEdited,
  openaiFastPolicyForm,
  openaiFastPolicyLoaded,
}: HydrateSettingsFormContext): void {
  settings.payment_load_balance_strategy =
    settings.payment_load_balance_strategy || "round-robin";

  for (const [key, value] of Object.entries(settings)) {
    if (value !== null && value !== undefined) {
      (form as Record<string, unknown>)[key] = value;
    }
  }

  // Keep the response snapshot separate so a save can send only changed asset fields.
  form.frontend_assets = settings.frontend_assets ? { ...settings.frontend_assets } : undefined;
  normalizeHumanVerificationProvider();
  form.payment_recharge_bonus_enabled = settings.payment_recharge_bonus_enabled === true;
  form.payment_recharge_bonus_tiers = normalizeRechargeBonusTiers(
    settings.payment_recharge_bonus_tiers,
  );
  form.payment_recharge_bonus_mode = normalizeRechargeBonusMode(
    settings.payment_recharge_bonus_mode,
  );
  form.payment_recharge_bonus_notice = settings.payment_recharge_bonus_notice || "";
  clientIPTrustedProxiesText.value = (
    settings.client_ip_trusted_proxies || []
  ).join("\n");
  loadClaudeOAuthSystemPromptBlocks();
  codexBlacklistRows.value = parseCodexEntriesToRows(
    form.codex_cli_only_blacklist,
  );
  codexWhitelistRows.value = parseCodexEntriesToRows(
    form.codex_cli_only_whitelist,
  );
  codexFingerprintRows.value = form.codex_cli_only_engine_fingerprint_signals
    ? parseFingerprintSignalsToRows(form.codex_cli_only_engine_fingerprint_signals)
    : defaultFingerprintSignalRows();
  form.login_agreement_mode =
    settings.login_agreement_mode === "checkbox" ? "checkbox" : "modal";
  form.login_agreement_updated_at =
    settings.login_agreement_updated_at || "2026-03-31";
  form.login_agreement_documents =
    Array.isArray(settings.login_agreement_documents) &&
    settings.login_agreement_documents.length > 0
      ? settings.login_agreement_documents.map((doc) => ({
          id: doc.id || "",
          title: doc.title || "",
          content_md: doc.content_md || "",
        }))
      : defaultLoginAgreementDocuments(localText);

  Object.assign(authSourceDefaults, buildAuthSourceDefaultsState(settings));
  form.default_platform_quotas = normalizePlatformQuotasMap(
    settings.default_platform_quotas,
  );
  form.default_platform_quotas_apply_to_admin_created =
    settings.default_platform_quotas_apply_to_admin_created === true;
  form.backend_mode_enabled = settings.backend_mode_enabled;
  form.default_subscriptions = normalizeDefaultSubscriptionSettings(
    settings.default_subscriptions,
  );
  registrationEmailSuffixWhitelistTags.value =
    normalizeRegistrationEmailSuffixDomains(
      settings.registration_email_suffix_whitelist,
    );
  tablePageSizeOptionsInput.value = formatTablePageSizeOptions(
    Array.isArray(settings.table_page_size_options)
      ? settings.table_page_size_options
      : [10, 20, 50, 100],
  );
  registrationEmailSuffixWhitelistDraft.value = "";

  // Clear secret inputs after load so placeholders indicate configured state
  form.smtp_password = "";
  smtpPasswordManuallyEdited.value = false;
  form.turnstile_secret_key = "";
  form.recaptcha_secret_key = "";
  form.cap_secret_key = "";
  form.aliyun_captcha_access_key_secret = "";
  form.linuxdo_connect_client_secret = "";
  form.dingtalk_connect_client_secret = "";
  form.github_oauth_client_secret = "";
  form.google_oauth_client_secret = "";
  form.wechat_connect_app_secret = "";
  form.wechat_connect_open_app_secret = "";
  form.wechat_connect_mp_app_secret = "";
  form.wechat_connect_mobile_app_secret = "";
  form.oidc_connect_client_secret = "";

  const wechatCapabilities = resolveWeChatConnectModeCapabilities(
    settings.wechat_connect_open_enabled,
    settings.wechat_connect_mp_enabled,
    settings.wechat_connect_mobile_enabled,
    settings.wechat_connect_mode,
  );
  form.wechat_connect_open_enabled = wechatCapabilities.openEnabled;
  form.wechat_connect_mp_enabled = wechatCapabilities.mpEnabled;
  form.wechat_connect_mobile_enabled = wechatCapabilities.mobileEnabled;
  form.wechat_connect_mode = deriveWeChatConnectStoredMode(
    wechatCapabilities.openEnabled,
    wechatCapabilities.mpEnabled,
    wechatCapabilities.mobileEnabled,
    settings.wechat_connect_mode,
  );

  const legacyWeChatAppID = String(settings.wechat_connect_app_id || "").trim();
  const legacyWeChatSecretConfigured = Boolean(
    settings.wechat_connect_app_secret_configured,
  );
  if (!form.wechat_connect_open_app_id && wechatCapabilities.openEnabled) {
    form.wechat_connect_open_app_id = legacyWeChatAppID;
  }
  if (!form.wechat_connect_mp_app_id && wechatCapabilities.mpEnabled) {
    form.wechat_connect_mp_app_id = legacyWeChatAppID;
  }
  if (!form.wechat_connect_mobile_app_id && wechatCapabilities.mobileEnabled) {
    form.wechat_connect_mobile_app_id = legacyWeChatAppID;
  }
  if (!form.wechat_connect_open_app_secret_configured && wechatCapabilities.openEnabled) {
    form.wechat_connect_open_app_secret_configured = legacyWeChatSecretConfigured;
  }
  if (!form.wechat_connect_mp_app_secret_configured && wechatCapabilities.mpEnabled) {
    form.wechat_connect_mp_app_secret_configured = legacyWeChatSecretConfigured;
  }
  if (!form.wechat_connect_mobile_app_secret_configured && wechatCapabilities.mobileEnabled) {
    form.wechat_connect_mobile_app_secret_configured = legacyWeChatSecretConfigured;
  }
  form.wechat_connect_scopes = defaultWeChatConnectScopesForMode(
    form.wechat_connect_mode,
  );

  // Only populate OpenAI fast/flex policy when present so partial/old backends aren't overwritten
  if (
    settings.openai_fast_policy_settings &&
    Array.isArray(settings.openai_fast_policy_settings.rules)
  ) {
    openaiFastPolicyForm.rules = settings.openai_fast_policy_settings.rules.map(
      (rule) => ({
        ...rule,
        user_ids: rule.user_ids ? [...rule.user_ids] : [],
        model_whitelist: rule.model_whitelist ? [...rule.model_whitelist] : [],
      }),
    );
    openaiFastPolicyLoaded.value = true;
  }
}
