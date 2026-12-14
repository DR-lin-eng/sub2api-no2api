import type { SettingsForm } from "../composables/settingsForm";

export type SettingsTabKey =
  | "general"
  | "agreement"
  | "features"
  | "security"
  | "users"
  | "permission-groups"
  | "gateway"
  | "performance"
  | "payment"
  | "email"
  | "notifications"
  | "backup";

export interface SettingsNavVisibilityContext {
  form: Pick<
    SettingsForm,
    | "frontend_assets"
    | "channel_monitor_enabled"
    | "subscriptions_enabled"
    | "activity_center_enabled"
    | "media_studio_enabled"
    | "custom_model_config_enabled"
    | "ipv6_egress_ui_enabled"
    | "support_chat_enabled"
    | "available_channels_enabled"
    | "model_plaza_enabled"
    | "risk_control_enabled"
    | "affiliate_enabled"
    | "payment_enabled"
    | "email_verify_enabled"
  >;
  isAdmin: boolean;
}

export interface SettingsNavItem {
  id: string;
  tab: SettingsTabKey;
  labelKey: string;
  selector?: string;
  keywords?: readonly string[];
  saveMode?: "global" | "independent";
  visible?: (ctx: SettingsNavVisibilityContext) => boolean;
  enabled?: (ctx: SettingsNavVisibilityContext) => boolean;
}

export interface SettingsNavGroup {
  id: string;
  tab: SettingsTabKey;
  labelKey: string;
  items: readonly SettingsNavItem[];
}

export const SETTINGS_TAB_LABEL_KEYS: Record<SettingsTabKey, string> = {
  general: "admin.settings.tabs.general",
  agreement: "admin.settings.tabs.agreement",
  features: "admin.settings.tabs.features",
  security: "admin.settings.tabs.security",
  users: "admin.settings.tabs.users",
  "permission-groups": "admin.settings.tabs.permission-groups",
  gateway: "admin.settings.tabs.gateway",
  performance: "admin.settings.tabs.performance",
  payment: "admin.settings.tabs.payment",
  email: "admin.settings.tabs.email",
  notifications: "admin.settings.tabs.notifications",
  backup: "admin.settings.tabs.backup",
};
