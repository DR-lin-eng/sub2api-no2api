import type { SettingsNavGroup } from "./types";

export const OPERATIONS_NAV_GROUPS: readonly SettingsNavGroup[] = [
  {
    id: "payment-main",
    tab: "payment",
    labelKey: "admin.settings.sectionNav.groups.payment",
    items: [
      {
        id: "payment-basic",
        tab: "payment",
        labelKey: "admin.settings.sectionNav.items.paymentBasic",
        keywords: ["payment", "amount", "limit", "fee", "rate", "支付", "限额", "汇率", "手续费"],
      },
      {
        id: "payment-methods",
        tab: "payment",
        labelKey: "admin.settings.sectionNav.items.paymentMethods",
        keywords: ["alipay", "wxpay", "stripe", "easypay", "airwallex", "help", "支付方式", "支付宝", "微信"],
        visible: (ctx) => Boolean(ctx.form.payment_enabled),
      },
      {
        id: "payment-recharge-bonus",
        tab: "payment",
        labelKey: "admin.settings.payment.rechargeBonus.label",
        keywords: ["bonus", "tier", "recharge", "充值", "优惠", "赠送"],
        visible: (ctx) => Boolean(ctx.form.payment_enabled),
      },
      {
        id: "payment-providers",
        tab: "payment",
        labelKey: "admin.settings.sectionNav.items.paymentProviders",
        keywords: ["provider", "merchant", "渠道", "服务商"],
        saveMode: "independent",
        visible: (ctx) => Boolean(ctx.form.payment_enabled),
      },
    ],
  },
  {
    id: "email-main",
    tab: "email",
    labelKey: "admin.settings.sectionNav.groups.email",
    items: [
      {
        id: "email-smtp",
        tab: "email",
        labelKey: "admin.settings.smtp.title",
        keywords: ["smtp", "tls", "host", "port", "邮件服务器"],
        visible: (ctx) => Boolean(ctx.form.email_verify_enabled),
      },
      {
        id: "email-test",
        tab: "email",
        labelKey: "admin.settings.testEmail.title",
        keywords: ["test email", "测试邮件"],
        visible: (ctx) => Boolean(ctx.form.email_verify_enabled),
      },
      {
        id: "email-subscription-expiry",
        tab: "email",
        labelKey: "admin.settings.subscriptionExpiryNotify.title",
        keywords: ["subscription", "expiry", "订阅到期"],
      },
      {
        id: "email-templates",
        tab: "email",
        labelKey: "admin.settings.emailTemplates.title",
        keywords: ["template", "html", "邮件模板"],
        saveMode: "independent",
      },
      {
        id: "email-balance-notify",
        tab: "email",
        labelKey: "admin.settings.balanceNotify.title",
        keywords: ["balance", "low", "余额不足"],
      },
      {
        id: "email-quota-notify",
        tab: "email",
        labelKey: "admin.settings.quotaNotify.title",
        keywords: ["quota", "notify", "账号配额"],
      },
    ],
  },
  {
    id: "backup-main",
    tab: "backup",
    labelKey: "admin.settings.sectionNav.groups.backup",
    items: [
      {
        id: "backup-s3",
        tab: "backup",
        labelKey: "admin.backup.s3.title",
        selector: '[data-settings-panel="backup"] > .space-y-6 > .card:nth-of-type(1)',
        keywords: ["s3", "r2", "bucket", "storage", "对象存储"],
        saveMode: "independent",
      },
      {
        id: "backup-image-storage",
        tab: "backup",
        labelKey: "admin.backup.imageStorage.title",
        selector: '[data-settings-panel="backup"] > .space-y-6 > .card:nth-of-type(2)',
        keywords: ["image", "storage", "图片存储"],
        saveMode: "independent",
      },
      {
        id: "backup-schedule",
        tab: "backup",
        labelKey: "admin.backup.schedule.title",
        selector: '[data-settings-panel="backup"] > .space-y-6 > .card:nth-of-type(3)',
        keywords: ["schedule", "cron", "archive", "monthly", "定时备份", "月度归档", "归档"],
        saveMode: "independent",
      },
      {
        id: "backup-operations",
        tab: "backup",
        labelKey: "admin.backup.operations.title",
        selector: '[data-settings-panel="backup"] > .space-y-6 > .card:nth-of-type(4)',
        keywords: ["backup", "restore", "migration", "备份", "恢复", "迁移"],
        saveMode: "independent",
      },
    ],
  },
];
