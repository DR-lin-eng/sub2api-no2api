import type { IconName } from '@/common/widgets/icons/iconPaths'
import { canAccessAdminPage, type AdminAccess } from '@/core/routes/adminPermissions'
import type { CustomMenuItem } from '@/types'

export type NavBadgeType = 'supportInbox' | 'supportUser'

export interface NavItem {
  id: string
  path: string
  query?: Record<string, string>
  label: string
  keywords?: string[]
  icon?: IconName
  iconSvg?: string
  hideInSimpleMode?: boolean
  adminOnly?: boolean
  children?: NavItem[]
  /** When true, clicking toggles expand/collapse only and never navigates to `path`. */
  expandOnly?: boolean
  /** Exact route match only (e.g. /admin/orders should not match /admin/orders/plans). */
  exact?: boolean
  /** Prefix exclusions when computing active state (e.g. /activity-center excludes /activity-center/records). */
  excludePrefixes?: string[]
  /** Feature flag getter; returning false hides the item. */
  featureFlag?: () => boolean | undefined
  badge?: NavBadgeType
  domId?: string
  tourId?: string
  externalHref?: string
}

export interface NavSection {
  id: string
  title?: string
  /** Renders the section itself as a collapsible accordion (e.g. Admin's bottom "My Account"). */
  collapsible?: boolean
  /** Initial expanded state when `collapsible` is true and no user override exists. */
  defaultExpanded?: boolean
  icon?: IconName
  items: NavItem[]
}

export interface SearchableNavEntry {
  id: string
  path: string
  query?: Record<string, string>
  label: string
  sectionTitle: string
  groupLabel?: string
  icon?: IconName
  iconSvg?: string
  badge?: NavBadgeType
  externalHref?: string
  searchText: string
}

export interface SidebarFeatureFlags {
  flagChannelMonitor: () => boolean | undefined
  flagPayment: () => boolean | undefined
  flagAdminPayment: () => boolean | undefined
  flagAvailableChannels: () => boolean | undefined
  flagSupportChat: () => boolean | undefined
  flagAffiliate: () => boolean | undefined
  flagRiskControl: () => boolean | undefined
  flagCustomModelConfig: () => boolean | undefined
  flagOpsMonitoring: () => boolean | undefined
  flagBatchImageAccess: () => boolean | undefined
  flagMediaStudio: () => boolean | undefined
  flagActivityCenter: () => boolean | undefined
  flagSubscriptions: () => boolean | undefined
  flagIPv6Egress: () => boolean | undefined
  flagMCP: () => boolean | undefined
  flagModelPlaza: () => boolean | undefined
}

export interface BuildNavigationContext {
  t: (key: string) => string
  access: AdminAccess
  isSimpleMode: boolean
  flags: SidebarFeatureFlags
  customMenuItemsForUser: CustomMenuItem[]
  customMenuItemsForAdmin: CustomMenuItem[]
  docUrl?: string
}

export function isNavItemActive(item: Pick<NavItem, 'path' | 'exact' | 'excludePrefixes'>, currentPath: string): boolean {
  if (item.exact) {
    return currentPath === item.path
  }
  if (item.excludePrefixes?.some((prefix) => currentPath === prefix || currentPath.startsWith(`${prefix}/`))) {
    return false
  }
  return currentPath === item.path || currentPath.startsWith(`${item.path}/`)
}

export function isNavGroupActive(item: NavItem, currentPath: string): boolean {
  if (!item.children?.length) return false
  return item.children.some((child) => isNavItemActive(child, currentPath))
}

export function isNavSectionActive(section: NavSection, currentPath: string): boolean {
  return section.items.some((item) =>
    item.children?.length ? isNavGroupActive(item, currentPath) : isNavItemActive(item, currentPath),
  )
}

export function applyFeatureFlags(items: NavItem[]): NavItem[] {
  const out: NavItem[] = []
  for (const item of items) {
    if (item.featureFlag && item.featureFlag() === false) continue
    if (item.children) {
      const children = applyFeatureFlags(item.children)
      if (children.length === 0) continue
      out.push({ ...item, children })
    } else {
      out.push(item)
    }
  }
  return out
}

export function applySimpleMode(items: NavItem[]): NavItem[] {
  const out: NavItem[] = []
  for (const item of items) {
    if (item.hideInSimpleMode) continue
    if (item.children) {
      const children = applySimpleMode(item.children)
      if (children.length === 0) continue
      out.push({ ...item, children })
    } else {
      out.push(item)
    }
  }
  return out
}

export function applyPermissions(items: NavItem[], access: AdminAccess): NavItem[] {
  const out: NavItem[] = []
  for (const item of items) {
    if (item.adminOnly && !access.isAdmin) continue
    if (item.children) {
      const children = applyPermissions(item.children, access)
      if (children.length === 0) continue
      out.push({ ...item, children })
    } else {
      if (access.isAdmin || !item.path.startsWith('/admin') || canAccessAdminPage(access, item.path)) {
        out.push(item)
      }
    }
  }
  return out
}

/**
 * Promote single-child `expandOnly` groups into direct links so users never
 * have to expand a folder that only contains one reachable destination.
 */
export function flattenSingleChildGroups(items: NavItem[]): NavItem[] {
  const out: NavItem[] = []
  for (const item of items) {
    if (item.expandOnly && item.children) {
      if (item.children.length === 0) continue
      if (item.children.length === 1) {
        out.push(item.children[0])
        continue
      }
    }
    out.push(item)
  }
  return out
}

function finalizeAdminItems(items: NavItem[], access: AdminAccess, isSimpleMode: boolean): NavItem[] {
  const flagged = applyFeatureFlags(items)
  const permitted = applyPermissions(flagged, access)
  const modeFiltered = isSimpleMode ? applySimpleMode(permitted) : permitted
  return flattenSingleChildGroups(modeFiltered)
}

function finalizeSelfItems(items: NavItem[], isSimpleMode: boolean): NavItem[] {
  const flagged = applyFeatureFlags(items)
  const modeFiltered = isSimpleMode ? applySimpleMode(flagged) : flagged
  return flattenSingleChildGroups(modeFiltered)
}

function mapCustomItems(items: CustomMenuItem[], prefix: string): NavItem[] {
  return items.map((item) => ({
    id: `${prefix}-${item.id}`,
    path: `/custom/${item.id}`,
    label: item.label,
    keywords: [item.label, 'custom'],
    iconSvg: item.icon_svg,
  }))
}

export function buildAdminNavigationSections(ctx: BuildNavigationContext): NavSection[] {
  const { t, access, isSimpleMode, flags, customMenuItemsForAdmin, customMenuItemsForUser } = ctx

  const rawAdminSections: NavSection[] = [
    {
      id: 'admin-overview',
      title: t('nav.sectionOverview'),
      items: [
        {
          id: 'admin-dashboard',
          path: '/admin/dashboard',
          label: t('nav.dashboard'),
          keywords: ['dashboard', 'overview', 'stats'],
          icon: 'grid',
        },
        {
          id: 'admin-usage',
          path: '/admin/usage',
          label: t('nav.usage'),
          keywords: ['usage', 'logs', 'billing', 'records'],
          icon: 'chartBar',
        },
        {
          id: 'admin-ops',
          path: '/admin/ops',
          label: t('nav.ops'),
          keywords: ['ops', 'monitoring', 'metrics', 'alerts'],
          icon: 'pulse',
          featureFlag: flags.flagOpsMonitoring,
        },
      ],
    },
    {
      id: 'admin-resources',
      title: t('nav.sectionResources'),
      items: [
        {
          id: 'admin-accounts',
          path: '/admin/accounts',
          label: t('nav.accounts'),
          keywords: ['accounts', 'upstream', 'oauth', 'pool'],
          icon: 'globe',
          domId: 'sidebar-channel-manage',
        },
        {
          id: 'admin-account-diagnostics',
          path: '/admin/account-diagnostics',
          label: t('nav.accountDiagnostics'),
          keywords: ['diagnostics', 'inspection', 'quality', 'state'],
          icon: 'beaker',
          expandOnly: true,
          children: [
            {
              id: 'admin-account-inspection',
              path: '/admin/account-inspection',
              label: t('nav.accountInspection'),
              keywords: ['inspection', 'health', 'probe'],
              icon: 'clipboard',
            },
            {
              id: 'admin-account-quality',
              path: '/admin/account-quality',
              label: t('nav.accountQuality'),
              keywords: ['quality', 'degraded', 'model'],
              icon: 'pulse',
            },
            {
              id: 'admin-state-diagnostics',
              path: '/admin/state-diagnostics',
              label: t('nav.stateDiagnostics'),
              keywords: ['state', 'turn', 'codex', 'diagnostics'],
              icon: 'cpu',
            },
          ],
        },
        {
          id: 'admin-network-egress',
          path: '/admin/network-egress',
          label: t('nav.networkEgress'),
          keywords: ['proxy', 'ip', 'ipv6', 'egress', 'network'],
          icon: 'server',
          expandOnly: true,
          children: [
            {
              id: 'admin-proxies',
              path: '/admin/proxies',
              label: t('nav.proxies'),
              keywords: ['proxies', 'ip'],
              icon: 'server',
            },
            {
              id: 'admin-egress',
              path: '/admin/egress',
              label: t('nav.ipv6Egress'),
              keywords: ['ipv6', 'egress', 'tunnel'],
              icon: 'globe',
              featureFlag: flags.flagIPv6Egress,
            },
          ],
        },
        {
          id: 'admin-groups',
          path: '/admin/groups',
          label: t('nav.groups'),
          keywords: ['groups', 'routing', 'rate'],
          icon: 'folder',
          hideInSimpleMode: true,
          domId: 'sidebar-group-manage',
        },
        {
          id: 'admin-channels',
          path: '/admin/channels',
          label: t('nav.channelsAndModels'),
          keywords: ['channels', 'pricing', 'monitor', 'models'],
          icon: 'layers',
          expandOnly: true,
          children: [
            {
              id: 'admin-channels-pricing',
              path: '/admin/channels/pricing',
              label: t('nav.channelPricing'),
              keywords: ['channel', 'pricing'],
              icon: 'tag',
              hideInSimpleMode: true,
            },
            {
              id: 'admin-channels-monitor',
              path: '/admin/channels/monitor',
              label: t('nav.channelMonitor'),
              keywords: ['channel', 'monitor', 'uptime'],
              icon: 'signal',
              featureFlag: flags.flagChannelMonitor,
            },
            {
              id: 'admin-custom-model-config',
              path: '/admin/custom-model-config',
              label: t('nav.customModelConfig'),
              keywords: ['custom', 'model', 'config', 'mapping'],
              icon: 'sliders',
              featureFlag: flags.flagCustomModelConfig,
            },
          ],
        },
      ],
    },
    {
      id: 'admin-commerce',
      title: t('nav.sectionCommerce'),
      items: [
        {
          id: 'admin-commerce-overview',
          path: '/admin/commerce',
          label: t('nav.commerceOverview'),
          keywords: ['commerce', 'business', 'revenue', 'orders', 'completion', 'redeem', 'recharge'],
          icon: 'chart',
          hideInSimpleMode: true,
        },
        {
          id: 'admin-users',
          path: '/admin/users',
          label: t('nav.users'),
          keywords: ['users', 'members', 'balance'],
          icon: 'users',
          hideInSimpleMode: true,
        },
        {
          id: 'admin-subscriptions',
          path: '/admin/subscriptions',
          label: t('nav.subscriptions'),
          keywords: ['subscriptions', 'quota', 'plan'],
          icon: 'creditCard',
          hideInSimpleMode: true,
          featureFlag: flags.flagSubscriptions,
        },
        {
          id: 'admin-orders-group',
          path: '/admin/orders',
          label: t('nav.orderManagement'),
          keywords: ['orders', 'payment', 'billing', 'plans'],
          icon: 'receipt',
          hideInSimpleMode: true,
          expandOnly: true,
          featureFlag: flags.flagAdminPayment,
          children: [
            {
              id: 'admin-orders-dashboard',
              path: '/admin/orders/dashboard',
              label: t('nav.paymentDashboard'),
              keywords: ['payment', 'dashboard', 'revenue'],
              icon: 'chart',
            },
            {
              id: 'admin-orders-list',
              path: '/admin/orders',
              label: t('nav.orderManagement'),
              keywords: ['orders', 'transactions'],
              icon: 'receipt',
              exact: true,
            },
            {
              id: 'admin-orders-plans',
              path: '/admin/orders/plans',
              label: t('nav.paymentPlans'),
              keywords: ['plans', 'pricing', 'packages'],
              icon: 'creditCard',
              featureFlag: flags.flagSubscriptions,
            },
          ],
        },
        {
          id: 'admin-promotions',
          path: '/admin/promotions',
          label: t('nav.promotionsAndCodes'),
          keywords: ['redeem', 'promo', 'activity', 'campaigns', 'coupon'],
          icon: 'gift',
          expandOnly: true,
          children: [
            {
              id: 'admin-redeem',
              path: '/admin/redeem',
              label: t('nav.redeemCodes'),
              keywords: ['redeem', 'codes', 'cards'],
              icon: 'ticket',
              hideInSimpleMode: true,
              domId: 'sidebar-wallet',
            },
            {
              id: 'admin-promo-codes',
              path: '/admin/promo-codes',
              label: t('nav.promoCodes'),
              keywords: ['promo', 'discount', 'coupon'],
              icon: 'tag',
              hideInSimpleMode: true,
            },
            {
              id: 'admin-activity-center',
              path: '/admin/activity-center/campaigns',
              label: t('nav.activityCenterAdmin'),
              keywords: ['activity', 'campaigns', 'lottery', 'events'],
              icon: 'megaphone',
            },
          ],
        },
        {
          id: 'admin-affiliates',
          path: '/admin/affiliates',
          label: t('nav.affiliateManagement'),
          keywords: ['affiliate', 'invite', 'rebate', 'referral'],
          icon: 'users',
          hideInSimpleMode: true,
          expandOnly: true,
          featureFlag: flags.flagAffiliate,
          children: [
            {
              id: 'admin-affiliates-dashboard',
              path: '/admin/affiliates/dashboard',
              label: t('nav.affiliateDashboard'),
              keywords: ['affiliate', 'dashboard', 'analytics', 'overview', 'rebate'],
              icon: 'chart',
            },
            {
              id: 'admin-affiliates-invites',
              path: '/admin/affiliates/invites',
              label: t('nav.affiliateInviteRecords'),
              keywords: ['invites', 'referrals'],
              icon: 'userPlus',
            },
            {
              id: 'admin-affiliates-rebates',
              path: '/admin/affiliates/rebates',
              label: t('nav.affiliateRebateRecords'),
              keywords: ['rebates', 'commission'],
              icon: 'dollar',
            },
            {
              id: 'admin-affiliates-transfers',
              path: '/admin/affiliates/transfers',
              label: t('nav.affiliateTransferRecords'),
              keywords: ['transfers', 'withdraw'],
              icon: 'creditCard',
            },
            {
              id: 'admin-affiliates-settings',
              path: '/admin/affiliates/settings',
              label: t('nav.affiliateSettings'),
              keywords: ['affiliate', 'settings', 'rate', 'rebate', 'custom'],
              icon: 'cog',
            },
          ],
        },
      ],
    },
    {
      id: 'admin-operations',
      title: t('nav.sectionOperations'),
      items: [
        {
          id: 'admin-support',
          path: '/admin/support',
          label: t('nav.supportInbox'),
          keywords: ['support', 'chat', 'inbox', 'ticket'],
          icon: 'headset',
          featureFlag: flags.flagSupportChat,
          badge: 'supportInbox',
        },
        {
          id: 'admin-announcements',
          path: '/admin/announcements',
          label: t('nav.announcements'),
          keywords: ['announcements', 'notice', 'broadcast'],
          icon: 'bell',
        },
      ],
    },
    {
      id: 'admin-system',
      title: t('nav.sectionSystem'),
      items: [
        {
          id: 'admin-security-audit',
          path: '/admin/security-audit',
          label: t('nav.securityAudit'),
          keywords: ['security', 'risk', 'audit', 'waf', 'moderation'],
          icon: 'shield',
          expandOnly: true,
          children: [
            {
              id: 'admin-ingress-risk',
              path: '/admin/security-audit/ingress',
              label: t('nav.ingressRisk'),
              keywords: ['ingress', 'cloudflare', 'waf', 'ban'],
              icon: 'shieldExclamation',
              hideInSimpleMode: true,
              featureFlag: flags.flagOpsMonitoring,
            },
            {
              id: 'admin-risk-control',
              path: '/admin/risk-control',
              label: t('nav.contentModeration'),
              keywords: ['risk', 'moderation', 'content'],
              icon: 'shield',
              featureFlag: flags.flagRiskControl,
            },
            {
              id: 'admin-prompt-audit',
              path: '/admin/prompt-audit',
              label: t('nav.promptAudit'),
              keywords: ['prompt', 'audit', 'dlp'],
              icon: 'documentSearch',
              featureFlag: flags.flagRiskControl,
            },
            {
              id: 'admin-audit-logs',
              path: '/admin/audit-logs',
              label: t('nav.auditLogs'),
              keywords: ['audit', 'logs', 'history'],
              icon: 'clipboard',
              hideInSimpleMode: true,
            },
          ],
        },
        {
          id: 'admin-system-ops',
          path: '/admin/system-ops',
          label: t('nav.systemOps'),
          keywords: ['cluster', 'multi-instance', 'migration', 'deploy'],
          icon: 'server',
          expandOnly: true,
          children: [
            {
              id: 'admin-multi-instance',
              path: '/admin/multi-instance',
              label: t('nav.multiInstance'),
              keywords: ['cluster', 'nodes', 'multi-instance', 'rollout'],
              icon: 'server',
            },
            {
              id: 'admin-site-migration',
              path: '/admin/site-migration',
              label: t('nav.siteMigration'),
              keywords: ['migration', 'transfer', 'sync'],
              icon: 'swap',
              adminOnly: true,
            },
          ],
        },
        ...(isSimpleMode
          ? [
              {
                id: 'simple-mode-available-channels',
                path: '/available-channels',
                label: t('nav.availableChannels'),
                keywords: ['channels', 'models', 'available'],
                icon: 'layers' as IconName,
                featureFlag: flags.flagAvailableChannels,
              },
              {
                id: 'simple-mode-channel-monitor',
                path: '/monitor',
                label: t('nav.channelStatus'),
                keywords: ['monitor', 'status', 'uptime'],
                icon: 'signal' as IconName,
                featureFlag: flags.flagChannelMonitor,
              },
              {
                id: 'simple-mode-keys',
                path: '/keys',
                label: t('nav.apiKeys'),
                keywords: ['api', 'keys', 'token'],
                icon: 'key' as IconName,
                tourId: 'sidebar-my-keys',
              },
            ]
          : []),
        {
          id: 'admin-settings',
          path: '/admin/settings',
          label: t('nav.settings'),
          keywords: ['settings', 'config', 'system'],
          icon: 'cog',
        },
        ...(access.isAdmin ? mapCustomItems(customMenuItemsForAdmin, 'admin-custom') : []),
      ],
    },
  ]

  const sections: NavSection[] = []
  for (const section of rawAdminSections) {
    const items = finalizeAdminItems(section.items, access, isSimpleMode)
    if (items.length > 0) {
      sections.push({ ...section, items })
    }
  }

  // Admin's personal "My Account" section stays at the bottom as a default-collapsed group.
  if (!isSimpleMode) {
    const personalItems = finalizeSelfItems(
      buildPersonalFlatItems(t, flags, customMenuItemsForUser),
      false,
    )
    if (personalItems.length > 0) {
      sections.push({
        id: 'admin-my-account',
        title: t('nav.myAccount'),
        collapsible: true,
        defaultExpanded: false,
        icon: 'userCircle',
        items: personalItems,
      })
    }
  }

  return sections
}

function buildPersonalFlatItems(
  t: (key: string) => string,
  flags: SidebarFeatureFlags,
  customMenuItemsForUser: CustomMenuItem[],
): NavItem[] {
  return [
    {
      id: 'personal-keys',
      path: '/keys',
      label: t('nav.apiKeys'),
      keywords: ['api', 'keys', 'token'],
      icon: 'key',
      tourId: 'sidebar-my-keys',
    },
    {
      id: 'personal-usage',
      path: '/usage',
      label: t('nav.usage'),
      keywords: ['usage', 'logs', 'cost'],
      icon: 'chartBar',
      hideInSimpleMode: true,
    },
    {
      id: 'personal-available-channels',
      path: '/available-channels',
      label: t('nav.availableChannels'),
      keywords: ['channels', 'models', 'available'],
      icon: 'layers',
      featureFlag: flags.flagAvailableChannels,
    },
    {
      id: 'personal-monitor',
      path: '/monitor',
      label: t('nav.channelStatus'),
      keywords: ['monitor', 'status', 'uptime'],
      icon: 'signal',
      featureFlag: flags.flagChannelMonitor,
    },
    {
      id: 'personal-model-plaza',
      path: '/model-plaza',
      query: { embedded: '1' },
      label: t('nav.modelPlaza'),
      keywords: ['model', 'plaza', 'pricing'],
      icon: 'grid',
      featureFlag: flags.flagModelPlaza,
    },
    {
      id: 'personal-media-studio',
      path: '/media-studio',
      label: t('nav.mediaStudio'),
      keywords: ['media', 'studio', 'image', 'video'],
      icon: 'sparkles',
      hideInSimpleMode: true,
      featureFlag: flags.flagMediaStudio,
    },
    {
      id: 'personal-batch-image',
      path: '/batch-image',
      label: t('nav.batchImage'),
      keywords: ['batch', 'image', 'gemini'],
      icon: 'camera',
      hideInSimpleMode: true,
      featureFlag: flags.flagBatchImageAccess,
    },
    {
      id: 'personal-mcp',
      path: '/settings/mcp',
      label: t('nav.mcp'),
      keywords: ['mcp', 'oauth', 'tools'],
      icon: 'mcp',
      featureFlag: flags.flagMCP,
    },
    {
      id: 'personal-purchase',
      path: '/purchase',
      label: flags.flagSubscriptions() === false ? t('nav.rechargeBalance') : t('nav.buySubscription'),
      keywords: ['purchase', 'recharge', 'topup', 'pay'],
      icon: 'wallet',
      hideInSimpleMode: true,
      featureFlag: flags.flagPayment,
    },
    {
      id: 'personal-subscriptions',
      path: '/subscriptions',
      label: t('nav.mySubscriptions'),
      keywords: ['subscriptions', 'quota'],
      icon: 'creditCard',
      hideInSimpleMode: true,
      featureFlag: flags.flagSubscriptions,
    },
    {
      id: 'personal-orders',
      path: '/orders',
      label: t('nav.myOrders'),
      keywords: ['orders', 'billing'],
      icon: 'receipt',
      hideInSimpleMode: true,
      featureFlag: flags.flagPayment,
    },
    {
      id: 'personal-redeem',
      path: '/redeem',
      label: t('nav.redeem'),
      keywords: ['redeem', 'code', 'gift'],
      icon: 'ticket',
      hideInSimpleMode: true,
    },
    {
      id: 'personal-activity-center',
      path: '/activity-center',
      label: t('nav.activityCenter'),
      keywords: ['activity', 'events', 'lottery'],
      icon: 'gift',
      featureFlag: flags.flagActivityCenter,
      excludePrefixes: ['/activity-center/records'],
    },
    {
      id: 'personal-activity-records',
      path: '/activity-center/records',
      label: t('nav.activityRecords'),
      keywords: ['activity', 'records', 'history'],
      icon: 'clipboard',
      featureFlag: flags.flagActivityCenter,
    },
    {
      id: 'personal-affiliate',
      path: '/affiliate',
      label: t('nav.affiliate'),
      keywords: ['affiliate', 'invite', 'rebate'],
      icon: 'users',
      hideInSimpleMode: true,
      featureFlag: flags.flagAffiliate,
    },
    {
      id: 'personal-profile',
      path: '/profile',
      label: t('nav.profile'),
      keywords: ['profile', 'account', 'password', '2fa', 'passkey'],
      icon: 'user',
    },
    ...mapCustomItems(customMenuItemsForUser, 'personal-custom'),
  ]
}

export function buildUserNavigationSections(ctx: BuildNavigationContext): NavSection[] {
  const { t, isSimpleMode, flags, customMenuItemsForUser } = ctx

  const rawUserSections: NavSection[] = [
    {
      id: 'user-workspace',
      title: t('nav.sectionWorkspace'),
      items: [
        {
          id: 'user-dashboard',
          path: '/dashboard',
          label: t('nav.dashboard'),
          keywords: ['dashboard', 'home', 'overview'],
          icon: 'grid',
        },
        {
          id: 'user-keys',
          path: '/keys',
          label: t('nav.apiKeys'),
          keywords: ['api', 'keys', 'token'],
          icon: 'key',
          tourId: 'sidebar-my-keys',
        },
        {
          id: 'user-usage',
          path: '/usage',
          label: t('nav.usage'),
          keywords: ['usage', 'logs', 'cost'],
          icon: 'chartBar',
          hideInSimpleMode: true,
        },
        {
          id: 'user-channels',
          path: '/user-channels',
          label: t('nav.servicesAndChannels'),
          keywords: ['channels', 'models', 'status', 'plaza'],
          icon: 'layers',
          expandOnly: true,
          children: [
            {
              id: 'user-available-channels',
              path: '/available-channels',
              label: t('nav.availableChannels'),
              keywords: ['available', 'channels'],
              icon: 'layers',
              featureFlag: flags.flagAvailableChannels,
            },
            {
              id: 'user-monitor',
              path: '/monitor',
              label: t('nav.channelStatus'),
              keywords: ['channel', 'status', 'monitor'],
              icon: 'signal',
              featureFlag: flags.flagChannelMonitor,
            },
            {
              id: 'user-model-plaza',
              path: '/model-plaza',
              query: { embedded: '1' },
              label: t('nav.modelPlaza'),
              keywords: ['model', 'plaza', 'pricing'],
              icon: 'grid',
              featureFlag: flags.flagModelPlaza,
            },
          ],
        },
      ],
    },
    {
      id: 'user-tools',
      title: t('nav.sectionTools'),
      items: [
        {
          id: 'user-media-studio',
          path: '/media-studio',
          label: t('nav.mediaStudio'),
          keywords: ['media', 'studio', 'image', 'video'],
          icon: 'sparkles',
          hideInSimpleMode: true,
          featureFlag: flags.flagMediaStudio,
        },
        {
          id: 'user-batch-image',
          path: '/batch-image',
          label: t('nav.batchImage'),
          keywords: ['batch', 'image'],
          icon: 'camera',
          hideInSimpleMode: true,
          featureFlag: flags.flagBatchImageAccess,
        },
        {
          id: 'user-mcp',
          path: '/settings/mcp',
          label: t('nav.mcp'),
          keywords: ['mcp', 'oauth', 'tools'],
          icon: 'mcp',
          featureFlag: flags.flagMCP,
        },
      ],
    },
    {
      id: 'user-billing',
      title: t('nav.sectionBilling'),
      items: [
        {
          id: 'user-purchase',
          path: '/purchase',
          label: flags.flagSubscriptions() === false ? t('nav.rechargeBalance') : t('nav.buySubscription'),
          keywords: ['purchase', 'recharge', 'pay'],
          icon: 'wallet',
          hideInSimpleMode: true,
          featureFlag: flags.flagPayment,
        },
        {
          id: 'user-subscriptions',
          path: '/subscriptions',
          label: t('nav.mySubscriptions'),
          keywords: ['subscriptions', 'quota'],
          icon: 'creditCard',
          hideInSimpleMode: true,
          featureFlag: flags.flagSubscriptions,
        },
        {
          id: 'user-orders',
          path: '/orders',
          label: t('nav.myOrders'),
          keywords: ['orders', 'billing'],
          icon: 'receipt',
          hideInSimpleMode: true,
          featureFlag: flags.flagPayment,
        },
        {
          id: 'user-rewards',
          path: '/user-rewards',
          label: t('nav.rewardsAndActivities'),
          keywords: ['redeem', 'activity', 'affiliate', 'rewards'],
          icon: 'gift',
          expandOnly: true,
          children: [
            {
              id: 'user-redeem',
              path: '/redeem',
              label: t('nav.redeem'),
              keywords: ['redeem', 'code'],
              icon: 'ticket',
              hideInSimpleMode: true,
            },
            {
              id: 'user-activity-center',
              path: '/activity-center',
              label: t('nav.activityCenter'),
              keywords: ['activity', 'events'],
              icon: 'gift',
              featureFlag: flags.flagActivityCenter,
              excludePrefixes: ['/activity-center/records'],
            },
            {
              id: 'user-activity-records',
              path: '/activity-center/records',
              label: t('nav.activityRecords'),
              keywords: ['activity', 'records'],
              icon: 'clipboard',
              featureFlag: flags.flagActivityCenter,
            },
            {
              id: 'user-affiliate',
              path: '/affiliate',
              label: t('nav.affiliate'),
              keywords: ['affiliate', 'invite', 'rebate'],
              icon: 'users',
              hideInSimpleMode: true,
              featureFlag: flags.flagAffiliate,
            },
          ],
        },
      ],
    },
    {
      id: 'user-account',
      title: t('nav.sectionAccount'),
      items: [
        {
          id: 'user-support',
          path: '/support',
          label: t('nav.support'),
          keywords: ['support', 'chat', 'help'],
          icon: 'headset',
          featureFlag: flags.flagSupportChat,
          badge: 'supportUser',
        },
        {
          id: 'user-profile',
          path: '/profile',
          label: t('nav.profile'),
          keywords: ['profile', 'account', 'security', '2fa'],
          icon: 'user',
        },
        ...mapCustomItems(customMenuItemsForUser, 'user-custom'),
      ],
    },
  ]

  const sections: NavSection[] = []
  for (const section of rawUserSections) {
    const items = finalizeSelfItems(section.items, isSimpleMode)
    if (items.length > 0) {
      sections.push({ ...section, items })
    }
  }
  return sections
}

function matchesSearchTokens(haystack: string, tokens: string[]): boolean {
  return tokens.every((token) => haystack.includes(token))
}

function buildItemHaystack(item: NavItem, extraTerms: string[] = []): string {
  return [item.label, item.path, ...(item.keywords ?? []), ...extraTerms]
    .join(' ')
    .toLowerCase()
}

/**
 * Filter navigation sections for inline sidebar menu filtering.
 * Keeps parent groups if either the group title or any child matches.
 */
export function filterNavigationSections(sections: NavSection[], query: string): NavSection[] {
  const tokens = query.trim().toLowerCase().split(/\s+/).filter(Boolean)
  if (tokens.length === 0) return sections

  const filteredSections: NavSection[] = []
  for (const section of sections) {
    const sectionTerms = section.title ? [section.title] : []
    const matchedItems: NavItem[] = []
    for (const item of section.items) {
      if (item.children?.length) {
        const matchedChildren = item.children.filter((child) =>
          matchesSearchTokens(buildItemHaystack(child, [...sectionTerms, item.label]), tokens),
        )
        if (matchedChildren.length > 0) {
          matchedItems.push({ ...item, children: matchedChildren })
          continue
        }
        const parentHaystack = buildItemHaystack(item, sectionTerms)
        if (matchesSearchTokens(parentHaystack, tokens)) {
          matchedItems.push(item)
        }
      } else if (matchesSearchTokens(buildItemHaystack(item, sectionTerms), tokens)) {
        matchedItems.push(item)
      }
    }
    if (matchedItems.length > 0) {
      filteredSections.push({ ...section, items: matchedItems })
    }
  }
  return filteredSections
}

/**
 * Flatten navigation sections into directly navigable entries for the Cmd/Ctrl+K command palette.
 */
export function flattenNavigationForSearch(sections: NavSection[]): SearchableNavEntry[] {
  const entries: SearchableNavEntry[] = []
  const seen = new Set<string>()

  const pushEntry = (
    item: NavItem,
    sectionTitle: string,
    groupLabel?: string,
  ) => {
    const dedupeKey = `${item.path}?${JSON.stringify(item.query ?? {})}`
    if (seen.has(dedupeKey)) return
    seen.add(dedupeKey)
    entries.push({
      id: item.id,
      path: item.path,
      query: item.query,
      label: item.label,
      sectionTitle,
      groupLabel,
      icon: item.icon,
      iconSvg: item.iconSvg,
      badge: item.badge,
      externalHref: item.externalHref,
      searchText: buildItemHaystack(item, [sectionTitle, ...(groupLabel ? [groupLabel] : [])]),
    })
  }

  for (const section of sections) {
    const sectionTitle = section.title || ''
    for (const item of section.items) {
      if (item.children?.length) {
        for (const child of item.children) {
          pushEntry(child, sectionTitle, item.label)
        }
      } else {
        pushEntry(item, sectionTitle)
      }
    }
  }
  return entries
}

export function searchNavigationEntries(
  entries: SearchableNavEntry[],
  query: string,
): SearchableNavEntry[] {
  const tokens = query.trim().toLowerCase().split(/\s+/).filter(Boolean)
  if (tokens.length === 0) return entries
  return entries.filter((entry) => matchesSearchTokens(entry.searchText, tokens))
}
