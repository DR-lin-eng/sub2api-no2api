import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import {
  buildPreservedRouteLocation,
  captureAffiliateReferralFromQuery,
  extractReferralCodeFromQuery,
  isCodeReservedPath,
  pickPreservedPromoQuery,
  readQueryRecord,
} from '@/core/utils/referralQuery'
import { clearAffiliateReferralCode, loadAffiliateReferralCode } from '@/core/utils/oauthAffiliate'

describe('referralQuery helpers', () => {
  const originalLocation = window.location

  beforeEach(() => {
    localStorage.clear()
    clearAffiliateReferralCode()
  })

  afterEach(() => {
    Object.defineProperty(window, 'location', {
      value: originalLocation,
      writable: true,
      configurable: true,
    })
  })

  it('extracts referral codes across aff, aff_code, ref, and code in priority order', () => {
    expect(extractReferralCodeFromQuery({ aff: 'AFF1', ref: 'REF1', code: 'C1' }, '/home')).toBe('AFF1')
    expect(extractReferralCodeFromQuery({ aff_code: 'AFF2', ref: 'REF1' }, '/home')).toBe('AFF2')
    expect(extractReferralCodeFromQuery({ ref: ' REF88 ', code: 'C1' }, '/home')).toBe('REF88')
    expect(extractReferralCodeFromQuery({ code: ' PROMOCODE ' }, '/home')).toBe('PROMOCODE')
  })

  it('ignores code parameter on OAuth callback and reset-password paths', () => {
    expect(isCodeReservedPath('/auth/callback')).toBe(true)
    expect(isCodeReservedPath('/auth/linuxdo/callback')).toBe(true)
    expect(isCodeReservedPath('/oauth/authorize')).toBe(true)
    expect(isCodeReservedPath('/reset-password')).toBe(true)
    expect(isCodeReservedPath('/home')).toBe(false)

    expect(extractReferralCodeFromQuery({ code: 'oauth_auth_code' }, '/auth/callback')).toBe('')
    expect(extractReferralCodeFromQuery({ code: 'reset_token' }, '/reset-password')).toBe('')
    expect(extractReferralCodeFromQuery({ ref: 'KEEP_REF', code: 'oauth_auth_code' }, '/auth/callback')).toBe('KEEP_REF')
  })

  it('captures referral code into 30-day storage when present', () => {
    expect(captureAffiliateReferralFromQuery({ ref: 'KOL_2026' }, '/home')).toBe('KOL_2026')
    expect(loadAffiliateReferralCode()).toBe('KOL_2026')
  })

  it('returns bare target path when no promo params exist, and preserves promo/utm params when present', () => {
    expect(buildPreservedRouteLocation('/login', {}, '/home')).toBe('/login')
    expect(buildPreservedRouteLocation('/register', { page: '2' }, '/home')).toBe('/register')

    const preserved = buildPreservedRouteLocation(
      '/register',
      {
        ref: 'AFF99',
        promo: 'WELCOME10',
        invitation_code: 'INV88',
        utm_source: 'x',
        unrelated: 'drop_me',
      },
      '/home',
    )
    expect(preserved).toEqual({
      path: '/register',
      query: {
        ref: 'AFF99',
        promo: 'WELCOME10',
        invitation_code: 'INV88',
        utm_source: 'x',
      },
    })

    expect(
      pickPreservedPromoQuery({ code: 'oauth_code', ref: 'REF1' }, '/auth/callback'),
    ).toEqual({ ref: 'REF1' })
  })

  it('falls back to window.location.search when route query is absent', () => {
    Object.defineProperty(window, 'location', {
      value: { ...originalLocation, search: '?ref=SEARCH_REF&promo=FALL26' },
      writable: true,
      configurable: true,
    })

    expect(readQueryRecord(undefined)).toEqual({
      ref: 'SEARCH_REF',
      promo: 'FALL26',
    })
  })

  it('root redirect preserves query and hash into /home', async () => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        {
          path: '/',
          redirect: (to) => ({ path: '/home', query: to.query, hash: to.hash }),
        },
        {
          path: '/home',
          component: { template: '<div />' },
        },
      ],
    })

    await router.push('/?ref=PARTNER77&promo=VIP50#models')
    expect(router.currentRoute.value.path).toBe('/home')
    expect(router.currentRoute.value.query).toEqual({
      ref: 'PARTNER77',
      promo: 'VIP50',
    })
    expect(router.currentRoute.value.hash).toBe('#models')
  })
})
