export interface EmailTemplateOption {
  value: string;
  label?: string;
  description?: string;
  category?: string;
  optional?: boolean;
}

export type EmailTemplateEventOption = string | EmailTemplateOption;

export interface EmailTemplateSummary {
  event: string;
  locale: string;
  subject: string;
  is_custom?: boolean;
  updated_at?: string;
}

export interface EmailTemplateListResponse {
  events: EmailTemplateEventOption[];
  locales: string[];
  templates?: EmailTemplateSummary[];
  placeholders?: string[];
}

export interface EmailTemplateDetail {
  event: string;
  locale: string;
  subject: string;
  html: string;
  is_custom?: boolean;
  updated_at?: string;
  placeholders?: string[];
}

export interface UpdateEmailTemplateRequest {
  subject: string;
  html: string;
}

export interface PreviewEmailTemplateRequest extends UpdateEmailTemplateRequest {
  event: string;
  locale: string;
}

export interface EmailTemplatePreviewResponse {
  subject: string;
  html: string;
}

export interface TestSmtpRequest {
  smtp_host: string;
  smtp_port: number;
  smtp_username: string;
  smtp_password: string;
  smtp_use_tls: boolean;
}

export interface SendTestEmailRequest extends TestSmtpRequest {
  email: string;
  smtp_from_email: string;
  smtp_from_name: string;
}

export interface AdminApiKeyStatus {
  exists: boolean;
  masked_key: string;
}

export type AdminApiKeyScope =
  | "admin.read"
  | "admin.write"
  | "admin.migration.users.export"
  | "admin.migration.users.import"
  | "admin.migration.userkeys.export"
  | "admin.migration.userkeys.import"
  | "admin.migration.export"
  | "admin.migration.import"
  | "admin.redeem.secrets"
  | "admin.users.read"
  | "admin.users.write"
  | "admin.accounts.read"
  | "admin.accounts.write"
  | "admin.claude.resets.read"
  | "admin.settings.read"
  | "admin.settings.write"
  | "admin.backups.read"
  | "admin.backups.write"
  | "admin.system.read"
  | "admin.system.write"
  | "admin.audit.read"
  | "admin.audit.write"
  | "admin.ops.read"
  | "admin.ops.write";

export interface AdminApiKeyResourceRule {
  group_ids: number[];
  all_groups: boolean;
  include_ungrouped: boolean;
  account_types: string[];
  platforms: string[];
}

export interface AdminApiKeyResourcePolicy {
  rules: AdminApiKeyResourceRule[];
}

export interface AdminApiKey {
  id: string;
  name: string;
  key_prefix: string;
  last_four: string;
  scopes: AdminApiKeyScope[];
  full_access?: boolean;
  allowed_ips?: string[];
  resource_policy?: AdminApiKeyResourcePolicy | null;
  status: "active" | "revoked" | string;
  expires_at?: string | null;
  created_by: number;
  last_used_at?: string | null;
  created_at: string;
  updated_at: string;
  revoked_at?: string | null;
}

export interface CreateAdminApiKeyRequest {
  name: string;
  scopes: AdminApiKeyScope[];
  expires_at?: string | null;
  full_access?: boolean;
  confirm_full_access?: boolean;
  allowed_ips?: string[];
  resource_policy?: AdminApiKeyResourcePolicy | null;
}

export interface UpdateAdminApiKeyRequest {
  name?: string;
  scopes?: AdminApiKeyScope[];
  expires_at?: string | null;
  full_access?: boolean;
  confirm_full_access?: boolean;
  allowed_ips?: string[];
  resource_policy?: AdminApiKeyResourcePolicy | null;
}

export interface OverloadCooldownSettings {
  enabled: boolean;
  cooldown_minutes: number;
}

export interface RateLimit429CooldownSettings {
  enabled: boolean;
  cooldown_seconds: number;
  auto_disable_enabled: boolean;
  auto_disable_threshold: number;
  auto_disable_quota_check_enabled: boolean;
  auto_enable_after_quota_reset_enabled: boolean;
  auto_enable_when_quota_available_enabled: boolean;
}

export interface OpenAIImagesOAuthUnavailableCooldownSettings {
  cooldown_minutes: number;
}

export interface OAuth401CleanupSettings {
  enabled: boolean;
  revoke_same_workspace?: boolean;
}

export interface GlobalTempUnschedulableSettings {
  enabled: boolean;
}

export type CodexContinuationMode = "off" | "shadow" | "enforce";

export interface CodexTurnStateObservation {
  account_id: number;
  model: string;
  source: string;
  proxy_enabled: boolean;
  last_seen_at?: string;
  last_response_at?: string;
  last_response_had_state: boolean;
  last_accepted_at?: string;
  state_digest?: string;
  length_match: boolean;
  state: {
    valid: boolean;
    expired: boolean;
    version: number;
    version_hex?: string;
    token_characters: number;
    token_bytes: number;
    token_bytes_known: boolean;
    issued_at?: string;
    estimated_expires_at?: string;
    parse_error?: string;
  };
  encrypted_content: {
    last_bytes: number;
    last_bytes_known: boolean;
    baseline_bytes: number;
    delta_bytes: number;
    classification: string;
    last_observed_at?: string;
  };
  rotation: {
    count: number;
    last_at?: string;
    last_reason?: string;
  };
  probe: {
    missing_since?: string;
    last_healthy_at?: string;
    next_probe_at?: string;
    in_flight: boolean;
    recovering: boolean;
  };
}

export interface CodexTurnStateObservability {
  generated_at: string;
  scope: "current_node";
  enabled: boolean;
  target_length: number;
  token_ttl_seconds: number;
  items: CodexTurnStateObservation[];
}

export interface CodexSimulationSettings {
  full_simulation_enabled: boolean;
  c_level_simulation_enabled?: boolean;
  experimental_transport_enabled?: boolean;
  codex_prewarm_continuation_force_enabled?: boolean;
  codex_prewarm_role_rewrite_disabled?: boolean;
  turn_state_replay_enabled: boolean;
  turn_state_auto_replay_enabled: boolean;
  turn_state_proxy_probe_enabled?: boolean;
  turn_state_probe_proxy_id?: number | null;
  turn_state_target_length: number;
  turn_state_watch_models: string[];
  turn_states: string[];
  turn_state_observability?: CodexTurnStateObservability;
  continuation_mode: CodexContinuationMode;
  state_ttl_seconds: number;
  identity_secret_configured: boolean;
}

export type UpdateCodexSimulationSettings = Omit<
  CodexSimulationSettings,
  "identity_secret_configured" | "turn_state_observability"
>;

export interface StreamTimeoutSettings {
  response_header_timeout_degradation_enabled: boolean;
  response_header_timeout_seconds: number;
  enabled: boolean;
  action: "temp_unsched" | "error" | "none";
  temp_unsched_minutes: number;
  threshold_count: number;
  threshold_window_minutes: number;
  openai_first_output_timeout_seconds?: number;
  openai_high_effort_first_output_timeout_seconds?: number;
  stream_keepalive_interval_seconds?: number;
}

/**
 * `display_only` only reveals generated summaries; `force` can change cost and
 * cache behavior by enabling thinking when the request did not ask for it.
 */
export type ThinkingDisplayMode = "off" | "display_only" | "force";

export interface RectifierSettings {
  enabled: boolean;
  thinking_signature_enabled: boolean;
  thinking_budget_enabled: boolean;
  thinking_display_mode: ThinkingDisplayMode;
  apikey_signature_enabled: boolean;
  apikey_signature_patterns: string[];
}

export interface OpenAIFastPolicyRule {
  service_tier: "all" | "priority" | "flex";
  action: "pass" | "filter" | "block" | "force_priority";
  scope: "all" | "oauth" | "apikey" | "bedrock";
  user_ids?: number[];
  error_message?: string;
  model_whitelist?: string[];
  fallback_action?: "pass" | "filter" | "block" | "force_priority";
  fallback_error_message?: string;
}

export interface OpenAIFastPolicySettings {
  rules: OpenAIFastPolicyRule[];
}

export interface BetaPolicyRule {
  beta_token: string;
  action: "pass" | "filter" | "block";
  scope: "all" | "oauth" | "apikey" | "bedrock";
  error_message?: string;
  model_whitelist?: string[];
  fallback_action?: "pass" | "filter" | "block";
  fallback_error_message?: string;
}

export interface BetaPolicySettings {
  rules: BetaPolicyRule[];
}

export interface WebSearchProviderConfig {
  type: "brave" | "tavily" | "exa" | "searchapi";
  api_key: string;
  api_key_configured: boolean;
  quota_limit: number | null;
  subscribed_at: number | null;
  quota_used?: number;
  proxy_id: number | null;
  expires_at: number | null;
}

export interface WebSearchEmulationConfig {
  enabled: boolean;
  providers: WebSearchProviderConfig[];
}

export interface WebSearchTestResult {
  provider: string;
  results: Array<{
    url: string;
    title: string;
    snippet: string;
    page_age?: string;
  }>;
  query: string;
}

/**
 * Authenticated panel endpoints are limited per user account; public endpoints
 * are limited per publicly routable client IP.
 */
export interface PanelRateLimitSettings {
  enabled: boolean;
  user_rpm: number;
  heavy_rpm: number;
  exempt_admin: boolean;
  public_ip_rpm: number;
}

export const DEFAULT_PANEL_RATE_LIMIT_SETTINGS: Readonly<PanelRateLimitSettings> =
  Object.freeze({
    enabled: false,
    user_rpm: 240,
    heavy_rpm: 60,
    exempt_admin: true,
    public_ip_rpm: 300,
  });

const PANEL_RATE_LIMIT_RPM_MAX = 100000;

function normalizePanelRate(value: unknown, fallback: number): number {
  return typeof value === "number" &&
    Number.isInteger(value) &&
    value >= 0 &&
    value <= PANEL_RATE_LIMIT_RPM_MAX
    ? value
    : fallback;
}

export function normalizePanelRateLimitSettings(
  input: unknown,
): PanelRateLimitSettings {
  const value =
    input && typeof input === "object"
      ? (input as Record<string, unknown>)
      : {};

  return {
    enabled: value.enabled === true,
    user_rpm: normalizePanelRate(
      value.user_rpm,
      DEFAULT_PANEL_RATE_LIMIT_SETTINGS.user_rpm,
    ),
    heavy_rpm: normalizePanelRate(
      value.heavy_rpm,
      DEFAULT_PANEL_RATE_LIMIT_SETTINGS.heavy_rpm,
    ),
    exempt_admin:
      typeof value.exempt_admin === "boolean"
        ? value.exempt_admin
        : DEFAULT_PANEL_RATE_LIMIT_SETTINGS.exempt_admin,
    public_ip_rpm: normalizePanelRate(
      value.public_ip_rpm,
      DEFAULT_PANEL_RATE_LIMIT_SETTINGS.public_ip_rpm,
    ),
  };
}
