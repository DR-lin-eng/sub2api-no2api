import { beforeEach, describe, expect, it } from 'vitest'
import { isIndexablePublicPath, resolveRouteSeoDescription, syncRouteSeoMeta } from '@/core/routes/seo'

describe('route SEO helpers', () => {
  beforeEach(() => {
    document.head.innerHTML = ''
    document.documentElement.removeAttribute('lang')
  })

  it('classifies public pages as indexable and auth/app pages as noindex', () => {
    expect(isIndexablePublicPath('/')).toBe(true)
    expect(isIndexablePublicPath('/home')).toBe(true)
    expect(isIndexablePublicPath('/model-plaza')).toBe(true)
    expect(isIndexablePublicPath('/monitor/public')).toBe(true)
    expect(isIndexablePublicPath('/key-usage')).toBe(true)
    expect(isIndexablePublicPath('/legal/terms')).toBe(true)

    expect(isIndexablePublicPath('/login')).toBe(false)
    expect(isIndexablePublicPath('/register')).toBe(false)
    expect(isIndexablePublicPath('/dashboard')).toBe(false)
    expect(isIndexablePublicPath('/admin/settings')).toBe(false)
  })

  it('updates meta tags, canonical URL (without query params), robots, and /home JSON-LD', () => {
    syncRouteSeoMeta({
      route: {
        path: '/home',
        meta: {},
      },
      title: 'Sub2API Cloud - AI API Gateway',
      siteName: 'Sub2API Cloud',
      siteSubtitle: 'Claude & GPT Gateway',
      siteLogo: '/logo.svg',
      locale: 'zh',
    })

    expect(document.documentElement.getAttribute('lang')).toBe('zh-CN')
    expect(document.head.querySelector('meta[name="robots"]')?.getAttribute('content')).toBe('index, follow')
    expect(document.head.querySelector('meta[name="description"]')?.getAttribute('content')).toBe(
      'Sub2API Cloud - Claude & GPT Gateway',
    )
    expect(document.head.querySelector('meta[property="og:title"]')?.getAttribute('content')).toBe(
      'Sub2API Cloud - AI API Gateway',
    )
    expect(document.head.querySelector('meta[property="og:site_name"]')?.getAttribute('content')).toBe(
      'Sub2API Cloud',
    )
    const canonicalHref = document.head.querySelector('link[rel="canonical"]')?.getAttribute('href') || ''
    expect(canonicalHref.endsWith('/home')).toBe(true)
    expect(canonicalHref).not.toContain('?')

    const jsonLd = document.head.querySelector('#app-seo-jsonld')
    expect(jsonLd).not.toBeNull()
    expect(jsonLd?.textContent).toContain('SoftwareApplication')
    expect(jsonLd?.textContent).toContain('Sub2API Cloud')
  })

  it('marks private/admin routes noindex and removes home JSON-LD', () => {
    syncRouteSeoMeta({
      route: { path: '/home', meta: {} },
      title: 'Home - Sub2API',
      siteName: 'Sub2API',
    })
    expect(document.head.querySelector('#app-seo-jsonld')).not.toBeNull()

    syncRouteSeoMeta({
      route: { path: '/admin/settings', meta: {} },
      title: 'Settings - Sub2API',
      siteName: 'Sub2API',
      locale: 'en',
    })

    expect(document.documentElement.getAttribute('lang')).toBe('en')
    expect(document.head.querySelector('meta[name="robots"]')?.getAttribute('content')).toBe('noindex, nofollow')
    expect(document.head.querySelector('#app-seo-jsonld')).toBeNull()
  })

  it('uses siteSubtitle fallback without duplicating siteName', () => {
    expect(
      resolveRouteSeoDescription({ meta: {} }, 'AcmeAPI', 'AcmeAPI Enterprise Gateway'),
    ).toBe('AcmeAPI Enterprise Gateway')
  })
})
