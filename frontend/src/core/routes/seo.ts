import type { RouteLocationNormalizedLoaded } from 'vue-router'
import { i18n } from '@/core/i18n'
import { canonicalizeRoutePath } from '@/core/utils/routePath'
import { sanitizeUrl } from '@/core/utils/url'

const PUBLIC_INDEXABLE_EXACT_PATHS = new Set([
  '/',
  '/home',
  '/model-plaza',
  '/monitor/public',
  '/monitor/quality/public',
  '/key-usage',
])

const PUBLIC_INDEXABLE_PREFIXES = ['/legal/']

const DEFAULT_SEO_DESCRIPTION =
  'Enterprise AI API Gateway for Claude, GPT, and Gemini with unified billing, high-availability failover, and real-time monitoring.'

export function isIndexablePublicPath(path: string): boolean {
  const canonical = canonicalizeRoutePath(path)
  if (PUBLIC_INDEXABLE_EXACT_PATHS.has(canonical)) {
    return true
  }
  return PUBLIC_INDEXABLE_PREFIXES.some((prefix) => canonical.startsWith(prefix))
}

function upsertMetaTag(attr: 'name' | 'property', key: string, content: string): void {
  if (typeof document === 'undefined' || !document.head) return
  let el = document.head.querySelector(`meta[${attr}="${key}"]`) as HTMLMetaElement | null
  if (!el) {
    el = document.createElement('meta')
    el.setAttribute(attr, key)
    document.head.appendChild(el)
  }
  el.setAttribute('content', content)
}

function upsertCanonicalLink(href: string): void {
  if (typeof document === 'undefined' || !document.head) return
  let el = document.head.querySelector('link[rel="canonical"]') as HTMLLinkElement | null
  if (!el) {
    el = document.createElement('link')
    el.setAttribute('rel', 'canonical')
    document.head.appendChild(el)
  }
  el.setAttribute('href', href)
}

function syncHomeStructuredData(enabled: boolean, options: {
  siteName: string
  description: string
  url: string
}): void {
  if (typeof document === 'undefined' || !document.head) return
  const existing = document.head.querySelector('#app-seo-jsonld')
  if (!enabled) {
    existing?.remove()
    return
  }

  const payload = {
    '@context': 'https://schema.org',
    '@type': 'SoftwareApplication',
    name: options.siteName,
    applicationCategory: 'DeveloperApplication',
    operatingSystem: 'Web',
    url: options.url,
    description: options.description,
  }

  let script = existing as HTMLScriptElement | null
  if (!script) {
    script = document.createElement('script')
    script.id = 'app-seo-jsonld'
    script.type = 'application/ld+json'
    document.head.appendChild(script)
  }
  script.textContent = JSON.stringify(payload).replace(/</g, '\\u003c')
}

export interface RouteSeoSyncOptions {
  route: Pick<RouteLocationNormalizedLoaded, 'path' | 'meta'>
  title: string
  siteName?: string
  siteSubtitle?: string
  siteLogo?: string
  locale?: string
}

export function resolveRouteSeoDescription(
  route: Pick<RouteLocationNormalizedLoaded, 'meta'>,
  siteName?: string,
  siteSubtitle?: string,
): string {
  const descriptionKey = typeof route.meta?.descriptionKey === 'string' ? route.meta.descriptionKey.trim() : ''
  if (descriptionKey) {
    const translated = i18n.global.t(descriptionKey)
    if (translated && translated !== descriptionKey) {
      return translated
    }
  }
  const normalizedSubtitle = typeof siteSubtitle === 'string' ? siteSubtitle.trim() : ''
  if (normalizedSubtitle) {
    const normalizedSite = typeof siteName === 'string' && siteName.trim() ? siteName.trim() : 'Sub2API'
    return normalizedSubtitle.includes(normalizedSite)
      ? normalizedSubtitle
      : `${normalizedSite} - ${normalizedSubtitle}`
  }
  return DEFAULT_SEO_DESCRIPTION
}

export function syncRouteSeoMeta(options: RouteSeoSyncOptions): void {
  if (typeof document === 'undefined') return

  const normalizedSiteName =
    typeof options.siteName === 'string' && options.siteName.trim() ? options.siteName.trim() : 'Sub2API'
  const canonicalPath = canonicalizeRoutePath(options.route.path || '/home')
  const indexable = isIndexablePublicPath(canonicalPath)
  const description = resolveRouteSeoDescription(options.route, normalizedSiteName, options.siteSubtitle)
  const origin =
    typeof window !== 'undefined' && typeof window.location?.origin === 'string' && window.location.origin !== 'null'
      ? window.location.origin
      : ''
  const canonicalUrl = origin ? `${origin}${canonicalPath}` : canonicalPath
  const safeLogo = sanitizeUrl(options.siteLogo || '/logo.svg', { allowRelative: true }) || '/logo.svg'

  const locale = options.locale || String(i18n.global.locale.value || 'zh')
  if (document.documentElement) {
    document.documentElement.setAttribute('lang', locale === 'zh' ? 'zh-CN' : locale)
  }

  upsertMetaTag('name', 'description', description)
  upsertMetaTag('name', 'robots', indexable ? 'index, follow' : 'noindex, nofollow')
  upsertMetaTag('property', 'og:type', 'website')
  upsertMetaTag('property', 'og:site_name', normalizedSiteName)
  upsertMetaTag('property', 'og:title', options.title || normalizedSiteName)
  upsertMetaTag('property', 'og:description', description)
  upsertMetaTag('property', 'og:url', canonicalUrl)
  upsertMetaTag('property', 'og:image', safeLogo)
  upsertMetaTag('name', 'twitter:card', 'summary')
  upsertMetaTag('name', 'twitter:title', options.title || normalizedSiteName)
  upsertMetaTag('name', 'twitter:description', description)
  upsertCanonicalLink(canonicalUrl)

  syncHomeStructuredData(canonicalPath === '/home' || canonicalPath === '/', {
    siteName: normalizedSiteName,
    description,
    url: canonicalUrl,
  })
}
