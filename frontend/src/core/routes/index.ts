/**
 * Vue Router configuration for Sub2API frontend
 * Defines all application routes with lazy loading and navigation guards
 */

import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import { adminLandingPath, canAccessAdminPage } from './adminPermissions'
import { useAuthStore } from '@/features/auth'
import { useAppStore } from '@/core/stores/appStore'
import { useAdminSettingsStore } from '@/features/admin-settings/presentation/stores/adminSettingsStore'
import { useAdminComplianceStore } from '@/features/admin-settings/presentation/stores/adminComplianceStore'
import { useNavigationLoadingState } from '@/common/composables/useNavigationLoading'
import { useRoutePrefetch } from '@/common/composables/useRoutePrefetch'
import { getSetupStatus } from '@/features/setup/data/datasources/setupDatasource'
import { resolveCompletedSetupRedirectPath } from './setupRedirect'
import { resolveRouteDocumentTitle } from './title'
import { syncRouteSeoMeta } from './seo'
import { isOpaqueDocument } from '@/core/utils/embedded-url'
import { canonicalizeRoutePath } from '@/core/utils/routePath'
import { captureAffiliateReferralFromQuery, buildPreservedRouteLocation } from '@/core/utils/referralQuery'
import { loadRouteLocaleMessages } from '@/core/i18n'
import { handleAssetNavigationError, isAssetLoadError } from '@/core/services/frontendAssets'
import { safeSessionStorage } from '@/core/utils/safeStorage'

/**
 * Route definitions with lazy loading
 */
const routes: RouteRecordRaw[] = [
  // ==================== Setup Routes ====================
  {
    path: '/setup',
    name: 'Setup',
    component: () => import('@/features/setup/presentation/pages/SetupWizardPage.vue'),
    meta: {
      requiresAuth: false,
      title: 'Setup'
    }
  },

  // ==================== Public Routes ====================
  {
    path: '/home',
    name: 'Home',
    component: () => import('@/common/pages/HomePage.vue'),
    meta: {
      requiresAuth: false,
      title: 'Home',
      titleKey: 'home.landing.seo.title',
      descriptionKey: 'home.landing.seo.description',
    }
  },
  {
    path: '/login',
    name: 'Login',
    component: () => import('@/features/auth/presentation/pages/LoginPage.vue'),
    meta: {
      requiresAuth: false,
      title: 'Login',
      titleKey: 'home.login'
    }
  },
  {
    path: '/register',
    name: 'Register',
    component: () => import('@/features/auth/presentation/pages/RegisterPage.vue'),
    meta: {
      requiresAuth: false,
      title: 'Register',
      titleKey: 'auth.createAccount'
    }
  },
  {
    path: '/email-verify',
    name: 'EmailVerify',
    component: () => import('@/features/auth/presentation/pages/EmailVerifyPage.vue'),
    meta: {
      requiresAuth: false,
      title: 'Verify Email'
    }
  },
  {
    path: '/auth/callback',
    name: 'OAuthCallback',
    alias: '/auth/oauth/callback',
    component: () => import('@/features/auth/presentation/pages/OAuthCallbackPage.vue'),
    meta: {
      requiresAuth: false,
      title: 'OAuth Callback',
      titleKey: 'auth.oauthCallbackPageTitle'
    }
  },
  {
    path: '/auth/linuxdo/callback',
    name: 'LinuxDoOAuthCallback',
    component: () => import('@/features/auth/presentation/pages/LinuxDoCallbackPage.vue'),
    meta: {
      requiresAuth: false,
      title: 'LinuxDo OAuth Callback',
      titleKey: 'auth.linuxdoCallbackPageTitle'
    }
  },
  {
    path: '/auth/wechat/callback',
    name: 'WeChatOAuthCallback',
    component: () => import('@/features/auth/presentation/pages/WechatCallbackPage.vue'),
    meta: {
      requiresAuth: false,
      title: 'WeChat OAuth Callback',
      titleKey: 'auth.wechatCallbackPageTitle'
    }
  },
  {
    path: '/auth/wechat/payment/callback',
    name: 'WeChatPaymentOAuthCallback',
    component: () => import('@/features/billing/presentation/pages/WechatPaymentCallbackPage.vue'),
    meta: {
      requiresAuth: false,
      title: 'WeChat Payment Callback',
      titleKey: 'auth.wechatPaymentCallbackPageTitle'
    }
  },
  {
    path: '/auth/dingtalk/callback',
    name: 'DingTalkOAuthCallback',
    component: () => import('@/features/auth/presentation/pages/DingTalkCallbackPage.vue'),
    meta: {
      requiresAuth: false,
      title: 'DingTalk OAuth Callback',
      titleKey: 'auth.dingtalkCallbackPageTitle'
    }
  },
  {
    path: '/auth/dingtalk/email-completion',
    name: 'dingtalk-email-completion',
    component: () => import('@/features/auth/presentation/pages/DingTalkEmailCompletionPage.vue'),
    meta: {
      requiresAuth: false,
      title: 'DingTalk Email Completion'
    }
  },
  {
    path: '/auth/oidc/callback',
    name: 'OIDCOAuthCallback',
    component: () => import('@/features/auth/presentation/pages/OidcCallbackPage.vue'),
    meta: {
      requiresAuth: false,
      title: 'OIDC OAuth Callback',
      titleKey: 'auth.oidcCallbackPageTitle'
    }
  },
  {
    path: '/oauth/mcp/authorize', name: 'MCPOAuthAuthorize',
    component: () => import('@/features/mcp/presentation/pages/MCPOAuthAuthorizePage.vue'),
    meta: { requiresAuth: true, requiresMCP: true, title: 'MCP Authorization', titleKey: 'mcp.consentTitle' }
  },
  {
    path: '/settings/mcp', name: 'MCPConnections',
    component: () => import('@/features/mcp/presentation/pages/MCPConnectionsPage.vue'),
    meta: { requiresAuth: true, requiresMCP: true, title: 'MCP Connection', titleKey: 'mcp.title' }
  },
  {
    path: '/oauth/authorize',
    name: 'OAuth2Authorize',
    component: () => import('@/features/auth/presentation/pages/OAuth2AuthorizePage.vue'),
    meta: {
      requiresAuth: true,
      title: 'Authorize application',
      titleKey: 'oauth2Consent.pageTitle'
    }
  },
  {
    path: '/forgot-password',
    name: 'ForgotPassword',
    component: () => import('@/features/auth/presentation/pages/ForgotPasswordPage.vue'),
    meta: {
      requiresAuth: false,
      title: 'Forgot Password',
      titleKey: 'auth.forgotPasswordTitle'
    }
  },
  {
    path: '/reset-password',
    name: 'ResetPassword',
    component: () => import('@/features/auth/presentation/pages/ResetPasswordPage.vue'),
    meta: {
      requiresAuth: false,
      title: 'Reset Password'
    }
  },
  {
    path: '/key-usage',
    name: 'KeyUsage',
    component: () => import('@/features/keys/presentation/pages/KeyUsagePage.vue'),
    meta: {
      requiresAuth: false,
      title: 'Key Usage',
    }
  },
  {
    path: '/legal/:documentId',
    name: 'LegalDocument',
    component: () => import('@/common/pages/LegalDocumentPage.vue'),
    meta: {
      requiresAuth: false,
      title: 'Legal Document'
    }
  },
  {
    path: '/model-plaza',
    name: 'ModelPlaza',
    component: () => import('@/features/model-plaza/presentation/pages/ModelPlazaPage.vue'),
    meta: {
      requiresAuth: false,
      title: 'Model Plaza',
      titleKey: 'modelPlaza.title'
    }
  },
  {
    path: '/monitor/public',
    name: 'ChannelStatusShare',
    component: () => import('@/features/channel-monitor-user/presentation/pages/ChannelStatusSharePage.vue'),
    meta: {
      requiresAuth: false,
      title: 'Channel Status',
      titleKey: 'nav.channelStatus'
    }
  },
  {
    path: '/monitor/quality/public',
    name: 'AccountQualityShare',
    component: () => import('@/features/account-quality/presentation/pages/AccountQualitySharePage.vue'),
    meta: {
      requiresAuth: false,
      title: 'Account Quality',
    },
  },

  // ==================== User Routes ====================
  {
    path: '/',
    redirect: (to) => ({
      path: '/home',
      query: to.query,
      hash: to.hash,
    }),
  },
  {
    path: '/dashboard',
    name: 'Dashboard',
    component: () => import('@/features/dashboard-user/presentation/pages/DashboardPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Dashboard',
      titleKey: 'dashboard.title',
      descriptionKey: 'dashboard.welcomeMessage'
    }
  },
  {
    path: '/activity-center',
    name: 'ActivityCenter',
    component: () => import('@/features/activity-center/presentation/pages/ActivityCenterPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Activity Center',
      titleKey: 'activityCenter.title',
      descriptionKey: 'activityCenter.description',
      requiresActivityCenter: true
    }
  },
  {
    path: '/activity-center/:id',
    name: 'ActivityCenterDetail',
    component: () => import('@/features/activity-center/presentation/pages/ActivityCenterDetailPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Activity Detail',
      titleKey: 'activityCenter.detail.title',
      requiresActivityCenter: true
    }
  },
  {
    path: '/activity-center/records',
    name: 'ActivityCenterRecords',
    component: () => import('@/features/activity-center/presentation/pages/ActivityRecordsPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      requiresActivityCenter: true,
      title: 'Activity Records',
      titleKey: 'activityCenter.records.title'
    }
  },
  {
    path: '/keys',
    name: 'Keys',
    component: () => import('@/features/keys/presentation/pages/KeysPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'API Keys',
      titleKey: 'keys.title',
      descriptionKey: 'keys.description'
    }
  },
  {
    path: '/batch-image',
    name: 'BatchImageGuide',
    alias: '/docs/batch-image',
    component: () => import('@/features/batch-image/presentation/pages/BatchImageGuidePage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Batch Image Guide',
      titleKey: 'batchImageGuide.title',
      descriptionKey: 'batchImageGuide.description'
    }
  },
  {
    path: '/media-studio',
    name: 'MediaStudio',
    component: () => import('@/features/media-studio/presentation/pages/MediaStudioPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Media Studio',
      titleKey: 'mediaStudio.title',
      descriptionKey: 'mediaStudio.description',
      requiresMediaStudio: true
    }
  },
  {
    path: '/usage',
    name: 'Usage',
    component: () => import('@/features/usage/presentation/pages/UsagePage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Usage Records',
      titleKey: 'usage.title',
      descriptionKey: 'usage.description'
    }
  },
  {
    path: '/redeem',
    name: 'Redeem',
    component: () => import('@/features/billing/presentation/pages/RedeemPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Redeem Code',
      titleKey: 'redeem.title',
      descriptionKey: 'redeem.description'
    }
  },
  {
    path: '/affiliate',
    name: 'Affiliate',
    component: () => import('@/features/affiliate/presentation/pages/AffiliatePage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Affiliate',
      titleKey: 'affiliate.title',
      descriptionKey: 'affiliate.description'
    }
  },
  {
    path: '/available-channels',
    name: 'UserAvailableChannels',
    component: () => import('@/features/channels-user/presentation/pages/AvailableChannelsPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Available Channels',
      titleKey: 'availableChannels.title',
      descriptionKey: 'availableChannels.description'
    }
  },
  {
    path: '/profile',
    name: 'Profile',
    component: () => import('@/features/profile/presentation/pages/ProfilePage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Profile',
      titleKey: 'profile.title',
      descriptionKey: 'profile.description'
    }
  },
  {
    path: '/subscriptions',
    name: 'Subscriptions',
    component: () => import('@/features/subscriptions/presentation/pages/SubscriptionsPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      requiresSubscriptions: true,
      title: 'My Subscriptions',
      titleKey: 'userSubscriptions.title',
      descriptionKey: 'userSubscriptions.description'
    }
  },
  {
    path: '/support',
    name: 'SupportChat',
    component: () => import('@/features/support-chat/presentation/pages/SupportChatPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      requiresSupportChat: true,
      title: 'Support',
      titleKey: 'supportChat.title',
      descriptionKey: 'supportChat.description'
    }
  },
  {
    path: '/purchase',
    name: 'PurchaseSubscription',
    component: () => import('@/features/billing/presentation/pages/PaymentPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Purchase Subscription',
      titleKey: 'nav.buySubscription',
      descriptionKey: 'purchase.description',
      requiresPayment: true
    }
  },
  {
    path: '/orders',
    name: 'OrderList',
    component: () => import('@/features/billing/presentation/pages/UserOrdersPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'My Orders',
      titleKey: 'nav.myOrders',
      requiresPayment: true
    }
  },
  {
    path: '/payment/qrcode',
    name: 'PaymentQRCode',
    component: () => import('@/features/billing/presentation/pages/PaymentQRCodePage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Payment',
      titleKey: 'payment.qr.scanToPay',
      requiresPayment: true
    }
  },
  {
    path: '/payment/result',
    name: 'PaymentResult',
    component: () => import('@/features/billing/presentation/pages/PaymentResultPage.vue'),
    meta: {
      requiresAuth: false,
      requiresAdmin: false,
      title: 'Payment Result',
      titleKey: 'payment.result.success',
      requiresPayment: false
    }
  },
  {
    path: '/payment/stripe',
    name: 'StripePayment',
    component: () => import('@/features/billing/presentation/pages/StripePaymentPage.vue'),
    meta: {
      requiresAuth: false,
      requiresAdmin: false,
      title: 'Stripe Payment',
      titleKey: 'payment.stripePay',
      requiresPayment: false
    }
  },
  {
    path: '/payment/airwallex',
    name: 'AirwallexPayment',
    component: () => import('@/features/billing/presentation/pages/AirwallexPaymentPage.vue'),
    meta: {
      requiresAuth: false,
      requiresAdmin: false,
      title: 'Airwallex Payment',
      titleKey: 'payment.airwallexPay',
      requiresPayment: false
    }
  },
  {
    path: '/payment/stripe-popup',
    name: 'StripePopup',
    component: () => import('@/features/billing/presentation/pages/StripePopupPage.vue'),
    meta: {
      requiresAuth: false,
      requiresAdmin: false,
      title: 'Payment',
      requiresPayment: false
    }
  },
  {
    path: '/custom/:id',
    name: 'CustomPage',
    component: () => import('@/features/channels-user/presentation/pages/CustomLandingPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Custom Page',
      titleKey: 'customPage.title',
    }
  },

  // ==================== Admin Routes ====================
  {
    path: '/admin',
    redirect: '/admin/dashboard',
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
    },
  },
  {
    path: '/admin/dashboard',
    name: 'AdminDashboard',
    component: () => import('@/features/admin-dashboard/presentation/pages/DashboardPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Admin Dashboard',
      titleKey: 'admin.dashboard.title',
      descriptionKey: 'admin.dashboard.description'
    }
  },
  {
    path: '/admin/ops',
    name: 'AdminOps',
    component: () => import('@/features/admin-ops/presentation/pages/OpsDashboardPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Ops Monitoring',
      titleKey: 'admin.ops.title',
      descriptionKey: 'admin.ops.description'
    }
  },
  {
    path: '/admin/audit-logs',
    name: 'AdminAuditLogs',
    component: () => import('@/features/admin-audit/presentation/pages/AuditLogPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Audit Logs',
      titleKey: 'admin.audit.title',
      descriptionKey: 'admin.audit.description'
    }
  },
  {
    path: '/admin/multi-instance',
    name: 'AdminMultiInstance',
    component: () => import('@/features/admin-cluster/presentation/pages/MultiInstancePage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Multi-instance Deployment',
      titleKey: 'admin.cluster.title',
      descriptionKey: 'admin.cluster.description'
    }
  },
  {
    path: '/admin/users',
    name: 'AdminUsers',
    component: () => import('@/features/admin-users/presentation/pages/UsersPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'User Management',
      titleKey: 'admin.users.title',
      descriptionKey: 'admin.users.description'
    }
  },
  {
    path: '/admin/groups',
    name: 'AdminGroups',
    component: () => import('@/features/admin-groups/presentation/pages/GroupsPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Group Management',
      titleKey: 'admin.groups.title',
      descriptionKey: 'admin.groups.description'
    }
  },
  {
    path: '/admin/channels',
    redirect: '/admin/channels/pricing',
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
    },
  },
  {
    path: '/admin/channels/pricing',
    name: 'AdminChannels',
    component: () => import('@/features/admin-channels/presentation/pages/ChannelsPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Channel Management',
      titleKey: 'admin.channels.title',
      descriptionKey: 'admin.channels.description'
    }
  },
  {
    path: '/admin/channels/monitor',
    name: 'AdminChannelMonitor',
    component: () => import('@/features/admin-channel-monitor/presentation/pages/ChannelMonitorPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Channel Monitor',
      titleKey: 'admin.channelMonitor.title',
      descriptionKey: 'admin.channelMonitor.description'
    }
  },
  {
    path: '/admin/custom-model-config',
    name: 'AdminCustomModelConfig',
    component: () => import('@/features/custom-model-config/presentation/pages/CustomModelConfigPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Custom Model Config',
      titleKey: 'admin.customModelConfig.title',
      descriptionKey: 'admin.customModelConfig.description'
    }
  },
  {
    path: '/monitor',
    name: 'ChannelStatus',
    component: () => import('@/features/channels-user/presentation/pages/ChannelStatusPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Channel Status',
      titleKey: 'nav.channelStatus'
    }
  },
  {
    path: '/admin/subscriptions',
    name: 'AdminSubscriptions',
    component: () => import('@/features/admin-subscriptions/presentation/pages/SubscriptionsPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Subscription Management',
      titleKey: 'admin.subscriptions.title',
      descriptionKey: 'admin.subscriptions.description'
    }
  },
  {
    path: '/admin/accounts',
    name: 'AdminAccounts',
    component: () => import('@/features/admin-accounts/presentation/pages/AccountsPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Account Management',
      titleKey: 'admin.accounts.title',
      descriptionKey: 'admin.accounts.description'
    }
  },
  {
    path: '/admin/account-inspection',
    name: 'AdminAccountInspection',
    component: () => import('@/features/admin-account-inspection/presentation/pages/AccountInspectionPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Account Inspection',
      titleKey: 'admin.accountInspection.title',
      descriptionKey: 'admin.accountInspection.description'
    }
  },
  {
    path: '/admin/account-quality',
    name: 'AdminAccountQuality',
    component: () => import('@/features/admin-account-quality/presentation/pages/AccountQualityPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Account Quality Monitoring',
      titleKey: 'admin.accountQuality.title',
      descriptionKey: 'admin.accountQuality.description'
    }
  },
  {
    path: '/admin/state-diagnostics',
    name: 'AdminStateDiagnostics',
    component: () => import('@/features/admin-state-diagnostics/presentation/pages/StateDiagnosticsPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'State Diagnostics',
      titleKey: 'admin.stateDiagnostics.title',
      descriptionKey: 'admin.stateDiagnostics.description'
    }
  },
  {
    path: '/admin/announcements',
    name: 'AdminAnnouncements',
    component: () => import('@/features/announcements/presentation/pages/AnnouncementsPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Announcements',
      titleKey: 'admin.announcements.title',
      descriptionKey: 'admin.announcements.description'
    }
  },
  {
    path: '/admin/activity-center/campaigns',
    name: 'AdminActivityCenterCampaigns',
    component: () => import('@/features/activity-center/presentation/pages/AdminActivityCenterPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Activity Center',
      titleKey: 'admin.activityCenter.title',
      descriptionKey: 'admin.activityCenter.description'
    }
  },
  {
    path: '/admin/activity-center/campaigns/new',
    name: 'AdminActivityCenterCampaignCreate',
    component: () => import('@/features/activity-center/presentation/pages/AdminActivityCenterPage.vue'),
    meta: { requiresAuth: true, requiresAdmin: true, title: 'Create Activity', titleKey: 'admin.activityCenter.createCampaign' }
  },
  {
    path: '/admin/activity-center/campaigns/:id/edit',
    name: 'AdminActivityCenterCampaignEdit',
    component: () => import('@/features/activity-center/presentation/pages/AdminActivityCenterPage.vue'),
    meta: { requiresAuth: true, requiresAdmin: true, title: 'Edit Activity', titleKey: 'admin.activityCenter.editCampaign' }
  },
  {
    path: '/admin/support',
    name: 'AdminSupportChat',
    component: () => import('@/features/support-chat/presentation/pages/AdminSupportChatPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      requiresSupportChat: true,
      title: 'Support Inbox',
      titleKey: 'supportChat.adminTitle',
      descriptionKey: 'supportChat.adminDescription'
    }
  },
  {
    path: '/admin/proxies',
    name: 'AdminProxies',
    component: () => import('@/features/admin-proxies/presentation/pages/ProxiesPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Proxy Management',
      titleKey: 'admin.proxies.title',
      descriptionKey: 'admin.proxies.description'
    }
  },
  {
    path: '/admin/egress',
    name: 'AdminIPv6Egress',
    component: () => import('@/features/admin-egress/presentation/pages/EgressPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      requiresIPv6Egress: true,
      title: 'IPv6 Egress',
      titleKey: 'admin.egress.title',
      descriptionKey: 'admin.egress.description'
    }
  },
  {
    path: '/admin/redeem',
    name: 'AdminRedeem',
    component: () => import('@/features/admin-redeem/presentation/pages/RedeemPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Redeem Code Management',
      titleKey: 'admin.redeem.title',
      descriptionKey: 'admin.redeem.description'
    }
  },
  {
    path: '/admin/promo-codes',
    name: 'AdminPromoCodes',
    component: () => import('@/features/admin-promo/presentation/pages/PromoCodesPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Promo Code Management',
      titleKey: 'admin.promo.title',
      descriptionKey: 'admin.promo.description'
    }
  },
  {
    path: '/admin/site-migration',
    name: 'AdminSiteMigration',
    component: () => import('@/features/admin-backup/presentation/pages/SiteMigrationPage.vue'),
    meta: { requiresAuth: true, requiresAdmin: true, title: 'Site migration', titleKey: 'admin.migration.title', descriptionKey: 'admin.migration.description' }
  },
  {
    path: '/admin/settings',
    name: 'AdminSettings',
    component: () => import('@/features/admin-settings/presentation/pages/SettingsPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'System Settings',
      titleKey: 'admin.settings.title',
      descriptionKey: 'admin.settings.description'
    }
  },
  {
    path: '/admin/security-audit/ingress',
    name: 'AdminIngressRisk',
    component: () => import('@/features/admin-risk-control/presentation/pages/IngressRiskPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Ingress Protection',
      titleKey: 'admin.ingressRisk.title',
      descriptionKey: 'admin.ingressRisk.description'
    }
  },
  {
    path: '/admin/risk-control',
    name: 'AdminRiskControl',
    component: () => import('@/features/admin-risk-control/presentation/pages/RiskControlPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Risk Control',
      titleKey: 'admin.riskControl.title',
      descriptionKey: 'admin.riskControl.description',
      requiresRiskControl: true
    }
  },
  {
    path: '/admin/prompt-audit',
    name: 'AdminPromptAudit',
    component: () => import('@/features/prompt-audit/presentation/pages/PromptAuditPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Prompt Audit',
      titleKey: 'admin.promptAudit.title',
      descriptionKey: 'admin.promptAudit.description',
      requiresRiskControl: true
    }
  },
  {
    path: '/admin/usage',
    name: 'AdminUsage',
    component: () => import('@/features/admin-usage/presentation/pages/UsagePage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Usage Records',
      titleKey: 'admin.usage.title',
      descriptionKey: 'admin.usage.description'
    }
  },
  {
    path: '/admin/affiliates',
    redirect: '/admin/affiliates/dashboard',
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
    },
  },
  {
    path: '/admin/affiliates/dashboard',
    name: 'AdminAffiliateDashboard',
    component: () => import('@/features/affiliate/presentation/pages/AdminAffiliateDashboardPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Affiliate Dashboard',
      titleKey: 'nav.affiliateDashboard',
      descriptionKey: 'admin.affiliates.dashboardDescription'
    }
  },
  {
    path: '/admin/affiliates/invites',
    name: 'AdminAffiliateInvites',
    component: () => import('@/features/affiliate/presentation/pages/AdminAffiliateInvitesPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Affiliate Invite Records',
      titleKey: 'nav.affiliateInviteRecords',
      descriptionKey: 'admin.affiliates.invitesDescription'
    }
  },
  {
    path: '/admin/affiliates/rebates',
    name: 'AdminAffiliateRebates',
    component: () => import('@/features/affiliate/presentation/pages/AdminAffiliateRebatesPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Affiliate Rebate Records',
      titleKey: 'nav.affiliateRebateRecords',
      descriptionKey: 'admin.affiliates.rebatesDescription'
    }
  },
  {
    path: '/admin/affiliates/transfers',
    name: 'AdminAffiliateTransfers',
    component: () => import('@/features/affiliate/presentation/pages/AdminAffiliateTransfersPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Affiliate Transfer Records',
      titleKey: 'nav.affiliateTransferRecords',
      descriptionKey: 'admin.affiliates.transfersDescription'
    }
  },
  {
    path: '/admin/affiliates/settings',
    name: 'AdminAffiliateSettings',
    component: () => import('@/features/affiliate/presentation/pages/AdminAffiliateSettingsPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Affiliate Settings',
      titleKey: 'nav.affiliateSettings',
      descriptionKey: 'admin.affiliates.settingsDescription'
    }
  },


  // ==================== Payment Admin Routes ====================
  {
    path: '/admin/commerce',
    name: 'AdminCommerceOverview',
    component: () => import('@/features/admin-orders/presentation/pages/AdminCommerceOverviewPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Commerce Overview',
      titleKey: 'nav.commerceOverview',
      descriptionKey: 'admin.commerce.description',
    }
  },
  {
    path: '/admin/orders/dashboard',
    name: 'AdminPaymentDashboard',
    component: () => import('@/features/admin-orders/presentation/pages/AdminPaymentDashboardPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Payment Dashboard',
      titleKey: 'nav.paymentDashboard',
      requiresPayment: true
    }
  },
  {
    path: '/admin/orders',
    name: 'AdminOrders',
    component: () => import('@/features/admin-orders/presentation/pages/AdminOrdersPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Order Management',
      titleKey: 'nav.orderManagement',
      requiresPayment: true
    }
  },
  {
    path: '/admin/orders/plans',
    name: 'AdminPaymentPlans',
    component: () => import('@/features/admin-orders/presentation/pages/AdminPaymentPlansPage.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Subscription Plans',
      titleKey: 'nav.paymentPlans',
      requiresPayment: true
    }
  },

  // ==================== 404 Not Found ====================
  {
    path: '/:pathMatch(.*)*',
    name: 'NotFound',
    component: () => import('@/common/pages/NotFoundPage.vue'),
    meta: {
      title: '404 Not Found'
    }
  }
]

/**
 * Create router instance
 */
const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes,
  scrollBehavior(_to, _from, savedPosition) {
    // Scroll to saved position when using browser back/forward
    if (savedPosition) {
      return savedPosition
    }
    // Scroll to top for new routes
    return { top: 0 }
  }
})

/**
 * Navigation guard: Authentication check
 */
let authInitialized = false

// 初始化导航加载状态和预加载
const navigationLoading = useNavigationLoadingState()
// 延迟初始化预加载，传入 router 实例
let routePrefetch: ReturnType<typeof useRoutePrefetch> | null = null
const BACKEND_MODE_ALLOWED_PATHS = ['/login', '/key-usage', '/setup', '/payment/result', '/payment/airwallex', '/legal', '/monitor/quality/public', '/oauth/authorize']
const BACKEND_MODE_CALLBACK_PATHS = [
  '/auth/callback',
  '/auth/linuxdo/callback',
  '/auth/dingtalk/callback',
  '/auth/dingtalk/email-completion',
  '/auth/oidc/callback',
  '/auth/wechat/callback',
  '/auth/wechat/payment/callback',
]
const BACKEND_MODE_PENDING_AUTH_PATHS = ['/register', '/email-verify']

function isBackendModePublicRouteAllowed(path: string, hasPendingAuthSession: boolean): boolean {
  if (BACKEND_MODE_ALLOWED_PATHS.some((allowedPath) => path === allowedPath || path.startsWith(allowedPath))) {
    return true
  }

  if (BACKEND_MODE_CALLBACK_PATHS.some((callbackPath) => path === callbackPath)) {
    return true
  }

  if (hasPendingAuthSession && BACKEND_MODE_PENDING_AUTH_PATHS.some((allowedPath) => path === allowedPath)) {
    return true
  }

  return false
}

router.beforeEach(async (to, _from, next) => {
  window.__S2A_ASSETS__?.loading(false)
  const loadPage = () => {
    window.__S2A_ASSETS__?.loading(true)
    next()
  }
  // Vue Router matches paths case-insensitively by default. Redirecting before
  // auth/i18n work keeps the address bar canonical and ensures an uppercase
  // variant such as `/ADMIN/dashboard` loads the admin locale scope.
  const canonicalPath = canonicalizeRoutePath(to.path)
  if (canonicalPath !== to.path) {
    next({
      path: canonicalPath,
      query: to.query,
      hash: to.hash,
      replace: true,
    })
    return
  }

  // 开始导航加载状态
  navigationLoading.startNavigation()

  const authStore = useAuthStore()

  // Restore the in-memory access token from the HttpOnly refresh cookie before
  // evaluating route permissions. Without awaiting this, reloads race the guard.
  if (!authInitialized) {
    if (!isOpaqueDocument()) {
      await authStore.checkAuth()
    }
    authInitialized = true
  }

  if (!authStore.isAuthenticated) {
    captureAffiliateReferralFromQuery(to.query, to.path)
  }

  const requiresAuth = to.meta.requiresAuth !== false // Default to true
  const requiresAdmin = to.meta.requiresAdmin === true
  const canEnterRequestedScope =
    (!requiresAuth || authStore.isAuthenticated) &&
    (!requiresAdmin || canAccessAdminPage(authStore, to.path))
  if (canEnterRequestedScope) {
    // Resolve the route's messages before rendering or resolving translated titles.
    const delivery = window.__S2A_ASSETS__
    delivery?.loading(true)
    try {
      await loadRouteLocaleMessages(to.path)
    } finally {
      delivery?.loading(false)
    }
  }

  // Set page title
  const appStore = useAppStore()
  if (authStore.canAccessAdmin && !authStore.isAdmin && !appStore.publicSettingsLoaded) {
    try { await appStore.fetchPublicSettings() } catch { /* unknown means no chat landing */ }
  }
  const landingPath = () => adminLandingPath(authStore, appStore.cachedPublicSettings?.support_chat_enabled === true)
  const adminSettingsStore = useAdminSettingsStore()
  const customMenuItems = [
    ...(appStore.cachedPublicSettings?.custom_menu_items ?? []),
    ...(authStore.isAdmin ? adminSettingsStore.customMenuItems : []),
  ]
  const pageTitle = resolveRouteDocumentTitle(to, appStore.siteName, customMenuItems)
  document.title = pageTitle
  syncRouteSeoMeta({
    route: to,
    title: pageTitle,
    siteName: appStore.siteName,
    siteSubtitle: appStore.cachedPublicSettings?.site_subtitle,
    siteLogo: appStore.siteLogo,
  })

  // Check if route requires authentication
  if (to.path === '/setup') {
    try {
      const status = await getSetupStatus()
      if (!status.needs_setup) {
        next(authStore.isAuthenticated ? landingPath() : resolveCompletedSetupRedirectPath(false, false))
        return
      }
    } catch {
      // If setup status cannot be determined, keep the setup page reachable.
    }
  }

  // If route doesn't require auth, allow access
  if (!requiresAuth) {
    // If already authenticated and trying to access login/register, redirect to appropriate dashboard
    if (authStore.isAuthenticated && (to.path === '/login' || to.path === '/register')) {
      // In backend mode, non-admin users should NOT be redirected away from login
      // (they are blocked from all protected routes, so redirecting would cause a loop)
      if (appStore.backendModeEnabled && !authStore.canAccessAdmin) {
        loadPage()
        return
      }
      // Admin users go to admin dashboard, regular users go to user dashboard
      next(landingPath())
      return
    }
    // Model Plaza / Channel Status Share:公开路由但受「启用开关 + 可选强制登录」
    // 双重控制(后端同口径 fail-closed)
    if (to.path === '/model-plaza' || to.path === '/monitor/public') {
      if (!appStore.publicSettingsLoaded) {
        try {
          await appStore.fetchPublicSettings()
        } catch (error) {
          console.warn('Failed to load public settings in route guard', error)
        }
      }
      const publicSettings = appStore.cachedPublicSettings
      if (to.path === '/model-plaza') {
        // 仅在设置成功加载且明确为 false 时拦截(瞬时加载失败视为未知,由后端 404 兜底)
        if (appStore.publicSettingsLoaded && publicSettings?.model_plaza_enabled === false) {
          next(
            authStore.isAuthenticated
              ? authStore.isAdmin
                ? '/admin/dashboard'
                : '/dashboard'
              : '/home'
          )
          return
        }
        if (publicSettings?.model_plaza_require_auth === true && !authStore.isAuthenticated) {
          next({ path: '/login', query: { redirect: to.fullPath } })
          return
        }
        // Backend mode:登录的非管理员也不可见(匿名由下方公共拦截处理,广场不在白名单)
        if (appStore.backendModeEnabled && authStore.isAuthenticated && !authStore.canAccessAdmin) {
          next('/login')
          return
        }
      } else {
        if (
          appStore.publicSettingsLoaded &&
          (
            publicSettings?.channel_monitor_enabled === false ||
            publicSettings?.channel_monitor_public_share_enabled !== true
          )
        ) {
          next(
            authStore.isAuthenticated
              ? authStore.isAdmin
                ? '/admin/dashboard'
                : '/dashboard'
              : '/home'
          )
          return
        }
        if (publicSettings?.channel_monitor_public_share_require_auth === true && !authStore.isAuthenticated) {
          next({ path: '/login', query: { redirect: to.fullPath } })
          return
        }
      }
    }
    // Backend mode: block public pages for unauthenticated users (except login, key-usage, setup)
    if (appStore.backendModeEnabled && !authStore.isAuthenticated) {
      const isAllowed = isBackendModePublicRouteAllowed(to.path, authStore.hasPendingAuthSession)
      if (!isAllowed) {
        next(buildPreservedRouteLocation('/login', to.query, to.path))
        return
      }
    }
    loadPage()
    return
  }

  // Route requires authentication
  if (!authStore.isAuthenticated) {
    // Not authenticated, redirect to login
    next({
      path: '/login',
      query: { redirect: to.fullPath } // Save intended destination
    })
    return
  }

  if (to.path === '/dashboard' && authStore.canAccessAdmin && !authStore.isAdmin) {
    next(landingPath())
    return
  }

  // Check admin requirement
  if (requiresAdmin && !canAccessAdminPage(authStore, to.path)) {
    // Redirect staff to an allowed page, never a dashboard they cannot read.
    next(landingPath())
    return
  }

  if (requiresAdmin && authStore.canAccessAdmin) {
    const adminComplianceStore = useAdminComplianceStore()
    if (!adminComplianceStore.initialized) {
      try {
        await adminComplianceStore.fetchStatus()
      } catch (error) {
        const err = error as { status?: number; code?: string; metadata?: Record<string, string> }
        if (err.status === 423 && err.code === 'ADMIN_COMPLIANCE_ACK_REQUIRED') {
          adminComplianceStore.requireAcknowledgement(err.metadata)
        }
      }
    }
  }


  // 公共设置可能尚未加载（App.vue 的 onMounted 异步拉取晚于首次导航，且纯静态部署
  // 无 __APP_CONFIG__ 注入）。此时 cachedPublicSettings 为空会把 payment/risk_control
  // 误判为“未启用”而错误拦截，故这里先确保设置加载完成。
  if ((to.meta.requiresMCP || to.meta.requiresPayment || to.meta.requiresSubscriptions || to.meta.requiresRiskControl || to.meta.requiresSupportChat || to.meta.requiresMediaStudio || to.meta.requiresActivityCenter || to.meta.requiresIPv6Egress) && !appStore.publicSettingsLoaded) {
    try {
      await appStore.fetchPublicSettings()
    } catch (error) {
      console.warn('Failed to load public settings in route guard', error)
    }
  }

  if (to.meta.requiresMCP && (!appStore.publicSettingsLoaded || appStore.cachedPublicSettings?.mcp_enabled !== true)) {
    next(landingPath())
    return
  }
	if (to.meta.requiresMCP && appStore.backendModeEnabled && !authStore.isAdmin) {
		next(landingPath())
		return
	}

  // Only an explicit value from successfully loaded settings can disable a route.
  // A transient settings failure is unknown state, not a confirmed feature toggle.
  if (
    to.meta.requiresPayment &&
    appStore.publicSettingsLoaded &&
    appStore.cachedPublicSettings?.payment_enabled === false
  ) {
    next(landingPath())
    return
  }

  if (
    to.meta.requiresSubscriptions &&
    appStore.publicSettingsLoaded &&
    appStore.cachedPublicSettings?.subscriptions_enabled === false
  ) {
    next(landingPath())
    return
  }

  if (
    to.meta.requiresRiskControl &&
    appStore.publicSettingsLoaded &&
    appStore.cachedPublicSettings?.risk_control_enabled === false
  ) {
    next(authStore.isAdmin ? '/admin/settings' : landingPath())
    return
  }

  if (
    to.meta.requiresSupportChat &&
    (!appStore.publicSettingsLoaded || appStore.cachedPublicSettings?.support_chat_enabled !== true)
  ) {
    next(landingPath())
    return
  }

  if (
    to.meta.requiresMediaStudio &&
    (!appStore.publicSettingsLoaded || appStore.cachedPublicSettings?.media_studio_enabled !== true)
  ) {
    next(authStore.isAdmin ? '/admin/settings' : landingPath())
    return
  }

  if (
    to.meta.requiresActivityCenter &&
    (!appStore.publicSettingsLoaded || appStore.cachedPublicSettings?.activity_center_enabled !== true)
  ) {
    next(authStore.isAdmin ? '/admin/settings' : landingPath())
    return
  }

  if (
    to.meta.requiresIPv6Egress &&
    (!appStore.publicSettingsLoaded || appStore.cachedPublicSettings?.ipv6_egress_ui_enabled !== true)
  ) {
    next(authStore.isAdmin ? '/admin/settings' : landingPath())
    return
  }

  // 简易模式下限制访问某些页面
  if (authStore.isSimpleMode) {
    const restrictedPaths = [
      '/admin/users',
      '/admin/groups',
      '/admin/channels',
      '/admin/subscriptions',
      '/admin/redeem',
      '/admin/promo-codes',
      '/admin/affiliates',
      '/admin/commerce',
      '/admin/orders',
      '/admin/audit-logs',
      '/admin/security-audit/ingress',
      '/subscriptions',
      '/redeem',
      '/purchase',
      '/orders',
      '/affiliate',
      '/usage',
      '/available-channels',
      '/batch-image',
      '/media-studio',
    ]

    if (restrictedPaths.some((path) => to.path.startsWith(path))) {
      // 简易模式下访问受限页面,重定向到仪表板
      next(landingPath())
      return
    }
  }

  // Backend mode: admin gets full access, non-admin blocked
  if (appStore.backendModeEnabled) {
    if (authStore.isAuthenticated && authStore.canAccessAdmin) {
      loadPage()
      return
    }
    const isAllowed = isBackendModePublicRouteAllowed(to.path, authStore.hasPendingAuthSession)
    if (!isAllowed) {
      next(buildPreservedRouteLocation('/login', to.query, to.path))
      return
    }
  }

  // All checks passed, allow navigation
  loadPage()
})

/**
 * Navigation guard: End loading and trigger prefetch
 */
router.afterEach((to) => {
  window.__S2A_ASSETS__?.loading(false)
  // 结束导航加载状态
  navigationLoading.endNavigation()

  // 懒初始化预加载（首次导航时创建，传入 router 实例）
  if (!routePrefetch) {
    routePrefetch = useRoutePrefetch(router)
  }
  // 触发路由预加载（在浏览器空闲时执行）
  if (!window.__S2A_ASSETS__?.localRetry) routePrefetch.triggerPrefetch(to)
})

/**
 * Navigation guard: Error handling
 * Handles dynamic import failures caused by deployment updates
 */
router.onError((error, to) => {
  window.__S2A_ASSETS__?.loading(false)
  console.error('Router error:', error)

  if (isAssetLoadError(error)) {
    if (handleAssetNavigationError(to?.fullPath)) return
    // Avoid infinite reload loop by checking sessionStorage
    const reloadKey = 'chunk_reload_attempted'
    const lastReload = safeSessionStorage.getItem(reloadKey)
    const now = Date.now()

    // Allow reload if never attempted or more than 10 seconds ago
    if (!lastReload || now - parseInt(lastReload) > 10000) {
      safeSessionStorage.setItem(reloadKey, now.toString())
      console.warn('Chunk load error detected, reloading page to fetch latest version...')
      window.location.reload()
    } else {
      console.error('Chunk load error persists after reload. Please clear browser cache.')
    }
  }
})

export default router
