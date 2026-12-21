import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createRouter, createMemoryHistory } from 'vue-router'
import {
  buildAdminNavigationSections,
  buildUserNavigationSections,
  filterNavigationSections,
  flattenNavigationForSearch,
  isNavItemActive,
  searchNavigationEntries,
  type BuildNavigationContext,
  type SidebarFeatureFlags,
} from '../sidebarNavigation'
import AppSidebar from '../AppSidebar.vue'
import { useAppStore } from '@/core/stores/appStore'
import type { AdminAccess } from '@/core/routes/adminPermissions'

const authMock = vi.hoisted(() => ({
  isAuthenticated: true,
  isAdmin: true,
  canAccessAdmin: true,
  isSimpleMode: false,
  hasPermission: vi.fn((_perm: string) => true),
}))

const adminSettingsMock = vi.hoisted(() => ({
  loaded: true,
  opsMonitoringEnabled: true,
  paymentEnabled: true,
  customMenuItems: [] as any[],
  fetch: vi.fn(),
}))

vi.mock('@/features/auth', () => ({
  useAuthStore: () => authMock,
}))

vi.mock('@/features/admin-settings/adminSettingsStore', () => ({
  useAdminSettingsStore: () => adminSettingsMock,
}))

vi.mock('@/features/batch-image/access', () => ({
  useBatchImageAccess: () => ({
    canUseBatchImage: { value: true },
    refreshBatchImageAccess: vi.fn(),
  }),
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})

const componentPath = resolve(process.cwd(), 'src/common/widgets/layout/AppSidebar.vue')
const componentSource = readFileSync(componentPath, 'utf8')
const stylePath = resolve(process.cwd(), 'src/core/themes/style.css')
const styleSource = readFileSync(stylePath, 'utf8')

function createFlags(overrides: Partial<Record<keyof SidebarFeatureFlags, boolean>> = {}): SidebarFeatureFlags {
  const defaults: Record<keyof SidebarFeatureFlags, boolean> = {
    flagChannelMonitor: true,
    flagPayment: true,
    flagAdminPayment: true,
    flagAvailableChannels: true,
    flagSupportChat: true,
    flagAffiliate: true,
    flagRiskControl: true,
    flagCustomModelConfig: true,
    flagOpsMonitoring: true,
    flagBatchImageAccess: true,
    flagMediaStudio: true,
    flagActivityCenter: true,
    flagSubscriptions: true,
    flagIPv6Egress: true,
    flagMCP: true,
    flagModelPlaza: true,
    ...overrides,
  }
  return Object.fromEntries(
    Object.entries(defaults).map(([k, v]) => [k, () => v]),
  ) as unknown as SidebarFeatureFlags
}

function createContext(overrides: Partial<BuildNavigationContext> = {}): BuildNavigationContext {
  const access: AdminAccess = overrides.access ?? {
    isAdmin: true,
    canAccessAdmin: true,
    hasPermission: () => true,
  }
  return {
    t: (key: string) => key,
    access,
    isSimpleMode: false,
    flags: createFlags(),
    customMenuItemsForUser: [],
    customMenuItemsForAdmin: [],
    ...overrides,
  }
}

describe('AppSidebar static style & scroll contracts', () => {
  it('does not override uploaded SVG fill or stroke colors', () => {
    expect(componentSource).toContain('.sidebar-svg-icon {')
    expect(componentSource).toContain('color: currentColor;')
    expect(componentSource).toContain('display: block;')
    expect(componentSource).not.toContain('stroke: currentColor;')
    expect(componentSource).not.toContain('fill: none;')
  })

  it('persists and restores sidebar scroll position across remounts', () => {
    expect(componentSource).toContain('ref="sidebarNavRef"')
    expect(componentSource).toContain('appStore.sidebarScrollTop')
    expect(componentSource).toContain('sidebarNavRef.value.scrollTop')
  })

  it('does not clip the version badge dropdown', () => {
    const sidebarHeaderBlockMatch = styleSource.match(/\.sidebar-header\s*\{[\s\S]*?\n {2}}/)
    const sidebarBrandBlockMatch = componentSource.match(/\.sidebar-brand\s*\{[\s\S]*?\n}/)
    expect(sidebarHeaderBlockMatch).not.toBeNull()
    expect(sidebarBrandBlockMatch).not.toBeNull()
    expect(sidebarHeaderBlockMatch?.[0]).not.toContain('@apply overflow-hidden;')
    expect(sidebarBrandBlockMatch?.[0]).not.toContain('overflow: hidden;')
  })
})

describe('sidebarNavigation model & filtering', () => {
  it('places admin My Account at the bottom as a default-collapsed section', () => {
    const sections = buildAdminNavigationSections(createContext())
    const last = sections[sections.length - 1]
    expect(last.id).toBe('admin-my-account')
    expect(last.collapsible).toBe(true)
    expect(last.defaultExpanded).toBe(false)
    expect(last.items.some((item) => item.path === '/keys' && item.tourId === 'sidebar-my-keys')).toBe(true)
  })

  it('drops empty security audit group instead of producing a dead 404 link', () => {
    const sections = buildAdminNavigationSections(
      createContext({
        isSimpleMode: true,
        flags: createFlags({ flagOpsMonitoring: false, flagRiskControl: false }),
      }),
    )
    const allPaths = sections.flatMap((s) =>
      s.items.flatMap((item) => (item.children ? [item.path, ...item.children.map((c) => c.path)] : [item.path])),
    )
    expect(allPaths).not.toContain('/admin/security-audit')
  })

  it('keeps public channel links visible in simple mode and applies each flag independently', () => {
    const sections = buildAdminNavigationSections(createContext({ isSimpleMode: true }))
    const simplePaths = sections.flatMap((section) => section.items.map((item) => item.path))
    expect(simplePaths).toContain('/available-channels')
    expect(simplePaths).toContain('/monitor')

    const availableOff = buildAdminNavigationSections(
      createContext({ isSimpleMode: true, flags: createFlags({ flagAvailableChannels: false }) }),
    )
    const availableOffPaths = availableOff.flatMap((section) => section.items.map((item) => item.path))
    expect(availableOffPaths).not.toContain('/available-channels')
    expect(availableOffPaths).toContain('/monitor')

    const monitorOff = buildAdminNavigationSections(
      createContext({ isSimpleMode: true, flags: createFlags({ flagChannelMonitor: false }) }),
    )
    const monitorOffPaths = monitorOff.flatMap((section) => section.items.map((item) => item.path))
    expect(monitorOffPaths).toContain('/available-channels')
    expect(monitorOffPaths).not.toContain('/monitor')
  })

  it('smart-flattens single-child groups (e.g. Network & Egress when IPv6 is off)', () => {
    const sections = buildAdminNavigationSections(
      createContext({ flags: createFlags({ flagIPv6Egress: false }) }),
    )
    const resources = sections.find((s) => s.id === 'admin-resources')!
    const networkGroup = resources.items.find((i) => i.id === 'admin-network-egress')
    const directProxies = resources.items.find((i) => i.path === '/admin/proxies')
    expect(networkGroup).toBeUndefined()
    expect(directProxies).toBeDefined()
    expect(directProxies?.children).toBeUndefined()
  })

  it('allows permission-group staff to access permitted children inside expandOnly groups', () => {
    const paymentStaff: AdminAccess = {
      isAdmin: false,
      canAccessAdmin: true,
      hasPermission: (p) => p === 'payment.manage',
    }
    const sections = buildAdminNavigationSections(createContext({ access: paymentStaff }))
    const commerce = sections.find((s) => s.id === 'admin-commerce')
    expect(commerce?.items.map((i) => i.path)).toEqual(['/admin/commerce', '/admin/orders'])
    expect(commerce?.items[1].children?.map((c) => c.path)).toEqual([
      '/admin/orders/dashboard',
      '/admin/orders',
      '/admin/orders/plans',
    ])

    const accountStaff: AdminAccess = {
      isAdmin: false,
      canAccessAdmin: true,
      hasPermission: (p) => p === 'accounts.manage',
    }
    const accountSections = buildAdminNavigationSections(createContext({ access: accountStaff }))
    const resources = accountSections.find((s) => s.id === 'admin-resources')
    expect(resources?.items.map((i) => i.id)).toEqual([
      'admin-accounts',
      'admin-account-diagnostics',
      'admin-network-egress',
    ])
  })

  it('matches nested campaign routes while keeping exact /admin/orders and sibling /activity-center rules', () => {
    expect(isNavItemActive({ path: '/admin/activity-center/campaigns' }, '/admin/activity-center/campaigns/new')).toBe(true)
    expect(isNavItemActive({ path: '/admin/orders', exact: true }, '/admin/orders/plans')).toBe(false)
    expect(isNavItemActive({ path: '/admin/orders', exact: true }, '/admin/orders')).toBe(true)
    expect(
      isNavItemActive(
        { path: '/activity-center', excludePrefixes: ['/activity-center/records'] },
        '/activity-center/records',
      ),
    ).toBe(false)
    expect(
      isNavItemActive(
        { path: '/activity-center', excludePrefixes: ['/activity-center/records'] },
        '/activity-center/42',
      ),
    ).toBe(true)
  })

  it('filters inline sections and flattens entries for Cmd+K quick search', () => {
    const sections = buildAdminNavigationSections(createContext())
    const filtered = filterNavigationSections(sections, 'state')
    expect(filtered.some((s) => s.id === 'admin-resources')).toBe(true)
    const diagnostics = filtered
      .find((s) => s.id === 'admin-resources')
      ?.items.find((i) => i.id === 'admin-account-diagnostics')
    expect(diagnostics?.children?.map((c) => c.path)).toEqual(['/admin/state-diagnostics'])

    const entries = flattenNavigationForSearch(sections)
    const matched = searchNavigationEntries(entries, 'ipv6')
    expect(matched.map((e) => e.path)).toEqual(['/admin/egress'])
  })

  it('includes support user unread badge on regular user navigation', () => {
    const userSections = buildUserNavigationSections(createContext())
    const accountSection = userSections.find((s) => s.id === 'user-account')
    const supportItem = accountSection?.items.find((i) => i.path === '/support')
    expect(supportItem?.badge).toBe('supportUser')
  })

  it('hides subscription navigation items and renames /purchase when subscriptions are disabled', () => {
    const flags = createFlags({ flagSubscriptions: false, flagAdminPayment: false })
    const userSections = buildUserNavigationSections(createContext({ flags }))
    const userBilling = userSections.find((s) => s.id === 'user-billing')!
    expect(userBilling.items.some((i) => i.path === '/subscriptions')).toBe(false)
    const purchaseItem = userBilling.items.find((i) => i.path === '/purchase')
    expect(purchaseItem?.label).toBe('nav.rechargeBalance')

    const adminSections = buildAdminNavigationSections(createContext({ flags }))
    const commerce = adminSections.find((s) => s.id === 'admin-commerce')!
    expect(commerce.items.some((i) => i.path === '/admin/commerce')).toBe(true)
    expect(commerce.items.some((i) => i.path === '/admin/subscriptions')).toBe(false)
    const personal = adminSections.find((s) => s.id === 'admin-my-account')!
    expect(personal.items.some((i) => i.path === '/subscriptions')).toBe(false)
  })
})

describe('AppSidebar mounted interactions', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    authMock.isAuthenticated = true
    authMock.isAdmin = true
    authMock.canAccessAdmin = true
    authMock.isSimpleMode = false
    authMock.hasPermission.mockImplementation(() => true)
    adminSettingsMock.loaded = true
    adminSettingsMock.opsMonitoringEnabled = true
    adminSettingsMock.paymentEnabled = true
    adminSettingsMock.customMenuItems = []
    adminSettingsMock.fetch.mockReset()
  })

  async function mountSidebar(initialPath = '/admin/dashboard') {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/:pathMatch(.*)*', component: { template: '<div />' } },
      ],
    })
    await router.push(initialPath)
    await router.isReady()

    const wrapper = mount(AppSidebar, {
      global: {
        plugins: [router],
        stubs: {
          VersionBadge: { template: '<span />' },
          Teleport: true,
        },
      },
    })
    return { wrapper, router }
  }

  it('keeps Admin My Account collapsed by default and toggles on click with persistence', async () => {
    const appStore = useAppStore()
    const { wrapper } = await mountSidebar('/admin/dashboard')

    const toggle = wrapper.get('[data-testid="sidebar-section-toggle-admin-my-account"]')
    expect(toggle.attributes('aria-expanded')).toBe('false')
    expect(wrapper.find('[data-tour="sidebar-my-keys"]').exists()).toBe(false)

    await toggle.trigger('click')
    expect(toggle.attributes('aria-expanded')).toBe('true')
    expect(wrapper.find('[data-tour="sidebar-my-keys"]').exists()).toBe(true)
    expect(appStore.sidebarGroupExpanded['admin-my-account']).toBe(true)

    wrapper.unmount()
  })

  it('renders the unread support badge dot for regular users', async () => {
    authMock.isAdmin = false
    authMock.canAccessAdmin = false
    const appStore = useAppStore()
    appStore.cachedPublicSettings = { support_chat_enabled: true } as any
    appStore.publicSettingsLoaded = true
    appStore.setSupportUserUnread(true)

    const { wrapper } = await mountSidebar('/dashboard')
    expect(wrapper.find('[data-testid="sidebar-badge-expanded"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('opens collapsed flyout submenu when clicking a group while sidebar is collapsed', async () => {
    const appStore = useAppStore()
    appStore.setSidebarCollapsed(true)

    const { wrapper } = await mountSidebar('/admin/dashboard')
    await wrapper.get('[data-testid="sidebar-group-admin-account-diagnostics"]').trigger('click')
    expect(wrapper.find('[role="menu"]').exists()).toBe(true)
    expect(wrapper.find('[role="menu"]').text()).toContain('nav.stateDiagnostics')
    wrapper.unmount()
  })

  it('opens Cmd+K quick jump palette via keyboard shortcut and filters results', async () => {
    const { wrapper } = await mountSidebar('/admin/dashboard')
    expect(wrapper.find('[data-testid="command-palette-input"]').exists()).toBe(false)

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'k', metaKey: true }))
    await wrapper.vm.$nextTick()

    const input = wrapper.get('[data-testid="command-palette-input"]')
    await input.setValue('state')
    expect(wrapper.text()).toContain('nav.stateDiagnostics')
    wrapper.unmount()
  })

  it('never renders mobile drawer in 72px desktop-collapsed width', async () => {
    const appStore = useAppStore()
    appStore.setSidebarCollapsed(true)
    appStore.setMobileOpen(true)

    const { wrapper } = await mountSidebar('/admin/dashboard')
    const aside = wrapper.get('aside')
    expect(aside.classes()).toContain('w-64')
    expect(aside.classes()).not.toContain('w-[72px]')
    wrapper.unmount()
  })
})
