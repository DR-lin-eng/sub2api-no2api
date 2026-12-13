import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { describe, expect, it } from 'vitest'

import { getLocaleScopesForRoute, type LocaleCode } from '@/core/i18n'
import { messagesForRoute, type Messages } from '@/core/i18n/__tests__/routeMessages'
import OrderStatusBadge from '@/features/billing/orderStatusBadge'

function toRuntimeMessages(value: unknown): unknown {
  if (typeof value === 'string') return () => value
  if (Array.isArray(value)) return value.map(toRuntimeMessages)
  if (!value || typeof value !== 'object') return value
  return Object.fromEntries(
    Object.entries(value).map(([key, child]) => [key, toRuntimeMessages(child)]),
  )
}

function mountForRoute(locale: LocaleCode, routePath: string) {
  const scopes = getLocaleScopesForRoute(routePath)
  const messages = messagesForRoute(locale, routePath)
  const i18n = createI18n({
    legacy: false,
    locale,
    fallbackLocale: false,
    missingWarn: false,
    fallbackWarn: false,
    messages: { [locale]: toRuntimeMessages(messages) as Messages },
  })
  const wrapper = mount(OrderStatusBadge, {
    props: { status: 'COMPLETED' },
    global: { plugins: [i18n] },
  })
  return { i18n, scopes, wrapper }
}

describe('shared payment component locale scopes', () => {
  const cases = [
    { locale: 'en', routePath: '/orders', permission: 'user', expected: 'Completed' },
    { locale: 'zh', routePath: '/orders', permission: 'user', expected: '已完成' },
    { locale: 'en', routePath: '/admin/orders', permission: 'admin', expected: 'Completed' },
    { locale: 'zh', routePath: '/admin/orders', permission: 'admin', expected: '已完成' },
  ] as const

  it.each(cases)(
    'renders $permission/$locale with only the route-owned vocabularies',
    ({ expected, locale, permission, routePath }) => {
      const { i18n, scopes, wrapper } = mountForRoute(locale, routePath)

      expect(wrapper.text()).toBe(expected)
      expect(wrapper.text()).not.toContain('payment.status.completed')
      expect(i18n.global.te('payment.status.completed')).toBe(true)
      expect(scopes.includes('admin')).toBe(permission === 'admin')
      expect(i18n.global.te('admin.groups.rateLabel')).toBe(permission === 'admin')
    },
  )
})
