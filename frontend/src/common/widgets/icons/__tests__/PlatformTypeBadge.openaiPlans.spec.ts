import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import PlatformTypeBadge from '../PlatformTypeBadge.vue'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})

const mountBadge = (platform: string, planType: string) => mount(PlatformTypeBadge, {
  props: { platform, type: 'oauth', planType } as any,
  global: { stubs: { PlatformIcon: true, Icon: true, GrokFreeIcon: true } }
})

describe('PlatformTypeBadge OpenAI plan SKUs', () => {
  it.each([
    ['prolite', 'Pro 100', 'bg-violet-100'],
    ['chatgpt_pro', 'Pro 200', 'bg-violet-100'],
    ['promax', 'Pro 500', 'bg-violet-100'],
    ['team', 'Business', 'bg-indigo-100'],
    ['self_serve_business_prolite', 'Business Premium', 'bg-indigo-100'],
    ['enterprise_cbp_automation', 'Enterprise (Automation)', 'bg-indigo-100'],
    ['edu_plus', 'Edu Plus', 'bg-indigo-100'],
    ['plus', 'Plus', 'bg-sky-100'],
  ])('renders OpenAI %s as %s', (planType, label, colour) => {
    const wrapper = mountBadge('openai', planType)
    expect(wrapper.text()).toContain(label)
    expect(wrapper.html()).toContain(colour)
  })

  it('keeps provider-specific labels for non-OpenAI platforms', () => {
    expect(mountBadge('antigravity', 'pro').text()).toContain('Pro')
    expect(mountBadge('antigravity', 'pro').text()).not.toContain('Pro 200')
    expect(mountBadge('antigravity', 'team').text()).toContain('Team')
  })

  it('falls back to the raw value for an unknown OpenAI SKU', () => {
    expect(mountBadge('openai', 'mystery_plan').text()).toContain('mystery_plan')
  })

  it.each([
    ['command_code', 'Command Code', 'bg-sky-100'],
    ['cline', 'Cline', 'bg-stone-100'],
    ['typesafe', 'TypeSafe / Jev', 'bg-sky-100'],
  ])('renders %s with dedicated label and palette instead of falling back to Gemini', (platform, label, colour) => {
    const wrapper = mount(PlatformTypeBadge, {
      props: { platform, type: 'apikey' } as any,
      global: { stubs: { PlatformIcon: true, Icon: true, GrokFreeIcon: true } }
    })
    expect(wrapper.text()).toContain(label)
    expect(wrapper.text()).not.toContain('Gemini')
    expect(wrapper.html()).toContain(colour)
  })
})
