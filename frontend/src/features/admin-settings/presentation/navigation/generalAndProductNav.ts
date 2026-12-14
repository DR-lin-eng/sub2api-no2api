import type { SettingsNavGroup } from "./types";

export const GENERAL_AND_PRODUCT_NAV_GROUPS: readonly SettingsNavGroup[] = [
  {
    id: "general-main",
    tab: "general",
    labelKey: "admin.settings.sectionNav.groups.general",
    items: [
      {
        id: "site-basic",
        tab: "general",
        labelKey: "admin.settings.sectionNav.items.siteBasic",
        keywords: ["site", "name", "subtitle", "backend", "api", "站点", "名称", "后台模式"],
      },
      {
        id: "site-table-endpoints",
        tab: "general",
        labelKey: "admin.settings.sectionNav.items.siteTableEndpoints",
        keywords: ["table", "page", "endpoint", "表格", "分页", "端点"],
      },
      {
        id: "site-display",
        tab: "general",
        labelKey: "admin.settings.sectionNav.items.siteDisplay",
        keywords: ["logo", "home", "doc", "contact", "compact", "ccs", "首页", "文档", "联系"],
      },
      {
        id: "frontend-assets",
        tab: "general",
        labelKey: "admin.settings.site.assets.title",
        keywords: ["cdn", "edgeone", "github pages", "静态", "资源", "加速"],
        visible: (ctx) => ctx.isAdmin && !!ctx.form.frontend_assets,
        enabled: (ctx) => !!ctx.form.frontend_assets?.enabled,
      },
      {
        id: "custom-menu",
        tab: "general",
        labelKey: "admin.settings.customMenu.title",
        keywords: ["menu", "sidebar", "navigation", "菜单", "导航"],
      },
    ],
  },
  {
    id: "agreement-main",
    tab: "agreement",
    labelKey: "admin.settings.tabs.agreement",
    items: [
      {
        id: "login-agreement",
        tab: "agreement",
        labelKey: "admin.settings.tabs.agreement",
        keywords: ["legal", "terms", "privacy", "agreement", "条款", "协议", "隐私"],
      },
    ],
  },
  {
    id: "features-channels",
    tab: "features",
    labelKey: "admin.settings.sectionNav.groups.featuresChannels",
    items: [
      {
        id: "feature-channel-monitor",
        tab: "features",
        labelKey: "admin.settings.features.channelMonitor.title",
        keywords: ["monitor", "health", "status", "监控", "渠道状态"],
        enabled: (ctx) => Boolean(ctx.form.channel_monitor_enabled),
      },
      {
        id: "feature-available-channels",
        tab: "features",
        labelKey: "admin.settings.features.availableChannels.title",
        keywords: ["channels", "pricing", "可用渠道", "定价"],
        enabled: (ctx) => Boolean(ctx.form.available_channels_enabled),
      },
      {
        id: "feature-model-plaza",
        tab: "features",
        labelKey: "admin.settings.features.modelPlaza.title",
        keywords: ["plaza", "models", "模型广场"],
        enabled: (ctx) => Boolean(ctx.form.model_plaza_enabled),
      },
    ],
  },
  {
    id: "features-commerce",
    tab: "features",
    labelKey: "admin.settings.sectionNav.groups.featuresCommerce",
    items: [
      {
        id: "feature-subscriptions",
        tab: "features",
        labelKey: "admin.settings.features.subscriptions.title",
        keywords: ["subscription", "plan", "订阅", "套餐"],
        enabled: (ctx) => Boolean(ctx.form.subscriptions_enabled),
      },
      {
        id: "feature-activity-center",
        tab: "features",
        labelKey: "admin.settings.features.activityCenter.title",
        keywords: ["activity", "campaign", "reward", "活动中心", "抽奖"],
        enabled: (ctx) => Boolean(ctx.form.activity_center_enabled),
      },
      {
        id: "feature-affiliate",
        tab: "features",
        labelKey: "admin.settings.features.affiliate.title",
        keywords: ["affiliate", "rebate", "invite", "邀请", "返利"],
        enabled: (ctx) => Boolean(ctx.form.affiliate_enabled),
      },
      {
        id: "feature-support-chat",
        tab: "features",
        labelKey: "admin.settings.features.supportChat.title",
        keywords: ["support", "chat", "客服", "在线客服"],
        enabled: (ctx) => Boolean(ctx.form.support_chat_enabled),
      },
    ],
  },
  {
    id: "features-governance",
    tab: "features",
    labelKey: "admin.settings.sectionNav.groups.featuresGovernance",
    items: [
      {
        id: "feature-media-studio",
        tab: "features",
        labelKey: "admin.settings.features.mediaStudio.title",
        keywords: ["media", "image", "video", "studio", "媒体工坊", "生图"],
        enabled: (ctx) => Boolean(ctx.form.media_studio_enabled),
      },
      {
        id: "feature-custom-model-config",
        tab: "features",
        labelKey: "admin.settings.features.customModelConfig.title",
        keywords: ["custom model", "multimodal", "自定义模型"],
        enabled: (ctx) => Boolean(ctx.form.custom_model_config_enabled),
      },
      {
        id: "feature-ipv6-egress",
        tab: "features",
        labelKey: "admin.settings.features.ipv6Egress.title",
        keywords: ["ipv6", "egress", "出口"],
        enabled: (ctx) => Boolean(ctx.form.ipv6_egress_ui_enabled),
      },
      {
        id: "feature-risk-control",
        tab: "features",
        labelKey: "admin.settings.features.riskControl.title",
        keywords: ["risk", "audit", "cyber", "moderation", "allowlist", "session", "风控", "内容审计", "可信用户", "白名单"],
        enabled: (ctx) => Boolean(ctx.form.risk_control_enabled),
      },
    ],
  },
  {
    id: "users-main",
    tab: "users",
    labelKey: "admin.settings.sectionNav.groups.users",
    items: [
      {
        id: "users-defaults",
        tab: "users",
        labelKey: "admin.settings.defaults.title",
        keywords: ["balance", "concurrency", "rpm", "quota", "subscription", "余额", "并发", "配额"],
      },
      {
        id: "users-auth-source-defaults",
        tab: "users",
        labelKey: "admin.settings.authSourceDefaults.title",
        keywords: ["auth source", "oauth", "linuxdo", "wechat", "登录来源", "渠道默认"],
      },
    ],
  },
  {
    id: "permission-groups-main",
    tab: "permission-groups",
    labelKey: "admin.settings.permissionGroups.title",
    items: [
      {
        id: "permission-groups-card",
        tab: "permission-groups",
        labelKey: "admin.settings.permissionGroups.title",
        keywords: ["rbac", "role", "permission", "support", "权限组", "角色", "客服"],
        saveMode: "independent",
        visible: (ctx) => ctx.isAdmin,
      },
    ],
  },
];
