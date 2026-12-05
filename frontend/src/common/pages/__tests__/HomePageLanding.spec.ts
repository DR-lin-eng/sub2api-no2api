import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { routeLocationKey } from 'vue-router'
import { loadAffiliateReferralCode } from '@/core/utils/oauthAffiliate'

import HomePage from '../HomePage.vue'

const { appStore, authStore } = vi.hoisted(() => ({
  appStore: {
    cachedPublicSettings: {} as Record<string, unknown>,
    siteName: 'Sub2API',
    siteLogo: '',
    docUrl: '',
    publicSettingsLoaded: true,
    fetchPublicSettings: vi.fn(),
  },
  authStore: {
    isAuthenticated: false,
    isAdmin: false,
    user: null as { email?: string } | null,
  },
}))

vi.mock('@/core/stores/appStore', () => ({
  useAppStore: () => appStore,
}))

vi.mock('@/features/auth/presentation/stores/authStore', () => ({
  useAuthStore: () => authStore,
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key }),
  }
})

function mountDefaultHome(settings: Record<string, unknown> = {}) {
  appStore.cachedPublicSettings = {
    site_name: 'Sub2API Cloud',
    site_subtitle: 'All-in-One AI Gateway',
    api_base_url: 'https://gateway.example.com/',
    registration_enabled: true,
    payment_enabled: true,
    model_plaza_enabled: true,
    channel_monitor_public_share_enabled: true,
    support_chat_enabled: true,
    doc_url: 'https://docs.example.com',
    contact_info: 'support@example.com',
    login_agreement_documents: [
      { id: 'terms', title: 'Terms of Service', content_md: '# Terms' },
      { id: 'privacy', title: 'Privacy Policy', content_md: '# Privacy' },
    ],
    ...settings,
  }

  return mount(HomePage, {
    global: {
      stubs: {
        RouterLink: RouterLinkStub,
        LocaleSwitcher: { template: '<div data-testid="locale-switcher" />' },
        Icon: {
          props: ['name'],
          template: '<span data-testid="icon" :data-icon="name" />',
        },
      },
    },
  })
}

describe('HomePage default landing redesign', () => {
  beforeEach(() => {
    authStore.isAuthenticated = false
    authStore.isAdmin = false
    authStore.user = null
    localStorage.clear()
    vi.spyOn(window, 'matchMedia').mockReturnValue({ matches: false } as MediaQueryList)
  })

  it('renders promo banner and dismisses it on close click', async () => {
    const wrapper = mountDefaultHome()
    expect(wrapper.find('[data-testid="home-promo-banner"]').exists()).toBe(true)

    await wrapper.get('[data-testid="close-promo-banner"]').trigger('click')
    expect(wrapper.find('[data-testid="home-promo-banner"]').exists()).toBe(false)
  })

  it('toggles mobile navigation drawer cleanly', async () => {
    const wrapper = mountDefaultHome()
    expect(wrapper.find('[data-testid="home-mobile-menu"]').exists()).toBe(false)

    await wrapper.get('[data-testid="home-mobile-menu-btn"]').trigger('click')
    expect(wrapper.find('[data-testid="home-mobile-menu"]').exists()).toBe(true)

    await wrapper.get('[data-testid="home-mobile-menu"] a[href="#models"]').trigger('click')
    expect(wrapper.find('[data-testid="home-mobile-menu"]').exists()).toBe(false)
  })

  it('switches interactive code tabs, injects api_base_url, and copies snippet', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(window, 'isSecureContext', { value: true, configurable: true })
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    })

    const wrapper = mountDefaultHome()
    expect(wrapper.get('[data-testid="hero-code-display"]').text()).toContain('https://gateway.example.com')

    await wrapper.get('[data-testid="hero-code-tab-codex"]').trigger('click')
    expect(wrapper.get('[data-testid="hero-code-display"]').text()).toContain('https://gateway.example.com/v1')
    expect(wrapper.get('[data-testid="hero-code-display"]').text()).toContain('model_provider = "sub2api"')

    await wrapper.get('[data-testid="hero-code-tab-python"]').trigger('click')
    expect(wrapper.get('[data-testid="hero-code-display"]').text()).toContain('from openai import OpenAI')

    await wrapper.get('[data-testid="hero-code-tab-image"]').trigger('click')
    expect(wrapper.get('[data-testid="hero-code-display"]').text()).toContain('/v1/images/generations')

    await wrapper.get('[data-testid="hero-code-copy"]').trigger('click')
    await flushPromises()
    expect(writeText).toHaveBeenCalledWith(expect.stringContaining('/v1/images/generations'))
    expect(wrapper.get('[data-testid="hero-code-copy"]').text()).toContain('home.landing.codePreview.copied')
  })

  it('filters model showcase cards across categories', async () => {
    const wrapper = mountDefaultHome()
    expect(wrapper.findAll('[data-testid="home-model-card"]')).toHaveLength(6)

    await wrapper.get('[data-testid="model-filter-coding"]').trigger('click')
    expect(wrapper.findAll('[data-testid="home-model-card"]')).toHaveLength(2)

    await wrapper.get('[data-testid="model-filter-media"]').trigger('click')
    expect(wrapper.findAll('[data-testid="home-model-card"]')).toHaveLength(2)

    await wrapper.get('[data-testid="model-filter-fast"]').trigger('click')
    expect(wrapper.findAll('[data-testid="home-model-card"]')).toHaveLength(2)

    await wrapper.get('[data-testid="model-filter-all"]').trigger('click')
    expect(wrapper.findAll('[data-testid="home-model-card"]')).toHaveLength(6)
  })

  it('wires feature-flag-aware routes and removes GitHub repository link from footer', () => {
    const wrapper = mountDefaultHome()
    const links = wrapper.findAllComponents(RouterLinkStub).map((link) => link.props('to'))

    expect(links).toContain('/register')
    expect(links).toContain('/login')
    expect(links).toContain('/model-plaza')
    expect(links).toContain('/monitor/public')
    expect(links).toContain('/key-usage')
    expect(links).toContain('/support')
    expect(links).toContain('/legal/terms')
    expect(links).toContain('/legal/privacy')
    expect(wrapper.find('a[href*="github.com"]').exists()).toBe(false)

    const closingLogin = wrapper.findAllComponents(RouterLinkStub).find(
      (link) => link.attributes('data-testid') === 'closing-login-cta',
    )
    expect(closingLogin?.props('to')).toBe('/login')
    expect(closingLogin?.text()).toBe('home.landing.closing.secondaryLogin')

    const closedReg = mountDefaultHome({
      registration_enabled: false,
      model_plaza_enabled: false,
      channel_monitor_public_share_enabled: false,
      support_chat_enabled: false,
    })
    const closedLinks = closedReg.findAllComponents(RouterLinkStub).map((link) => link.props('to'))
    expect(closedLinks).not.toContain('/register')
    expect(closedLinks).not.toContain('/model-plaza')
    expect(closedLinks).not.toContain('/monitor/public')
    expect(closedLinks).not.toContain('/support')
    expect(closedReg.find('[data-testid="closing-login-cta"]').exists()).toBe(false)
    expect(closedReg.getComponent(RouterLinkStub)).toBeTruthy()
    const heroPrimary = closedReg.findAllComponents(RouterLinkStub).find(
      (link) => link.attributes('data-testid') === 'hero-primary-cta',
    )
    expect(heroPrimary?.props('to')).toBe('/login')
  })

  it('forwards referral and promo query params to /register and /login and persists referral code', () => {
    appStore.cachedPublicSettings = {
      site_name: 'Sub2API Cloud',
      registration_enabled: true,
    }
    const wrapper = mount(HomePage, {
      global: {
        provide: {
          [routeLocationKey as symbol]: {
            path: '/home',
            query: { ref: 'PROMO88', promo: 'WELCOME' },
          },
        },
        stubs: {
          RouterLink: RouterLinkStub,
          LocaleSwitcher: { template: '<div data-testid="locale-switcher" />' },
          Icon: {
            props: ['name'],
            template: '<span data-testid="icon" :data-icon="name" />',
          },
        },
      },
    })

    const heroPrimary = wrapper.findAllComponents(RouterLinkStub).find(
      (link) => link.attributes('data-testid') === 'hero-primary-cta',
    )
    expect(heroPrimary?.props('to')).toEqual({
      path: '/register',
      query: { ref: 'PROMO88', promo: 'WELCOME' },
    })

    const allTargets = wrapper.findAllComponents(RouterLinkStub).map((link) => link.props('to'))
    expect(allTargets).toContainEqual({
      path: '/login',
      query: { ref: 'PROMO88', promo: 'WELCOME' },
    })
    const closingLogin = wrapper.findAllComponents(RouterLinkStub).find(
      (link) => link.attributes('data-testid') === 'closing-login-cta',
    )
    expect(closingLogin?.props('to')).toEqual({
      path: '/login',
      query: { ref: 'PROMO88', promo: 'WELCOME' },
    })
    expect(loadAffiliateReferralCode()).toBe('PROMO88')
  })

  it('does not persist referral query params into localStorage when already authenticated', () => {
    authStore.isAuthenticated = true
    appStore.cachedPublicSettings = {
      site_name: 'Sub2API Cloud',
      registration_enabled: true,
    }

    mount(HomePage, {
      global: {
        provide: {
          [routeLocationKey as symbol]: {
            path: '/home',
            query: { ref: 'SHOULD_NOT_SAVE' },
          },
        },
        stubs: {
          RouterLink: RouterLinkStub,
          LocaleSwitcher: { template: '<div data-testid="locale-switcher" />' },
          Icon: {
            props: ['name'],
            template: '<span data-testid="icon" :data-icon="name" />',
          },
        },
      },
    })

    expect(loadAffiliateReferralCode()).toBe('')
  })
})
