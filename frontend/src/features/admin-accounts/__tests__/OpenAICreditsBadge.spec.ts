import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import OpenAICreditsBadge from '../presentation/widgets/OpenAICreditsBadge.vue'
import { readOpenAICredits } from '../presentation/openAICredits'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})

const mountBadge = (extra: Record<string, unknown>, usage?: unknown) =>
  mount(OpenAICreditsBadge, {
    props: { account: { id: 1, platform: 'openai', type: 'oauth', extra } as any, usage: usage as any },
  })

describe('OpenAICreditsBadge', () => {
  it('parses only well-formed credit payloads', () => {
    expect(readOpenAICredits({ has_credits: true, unlimited: false, balance: '12.50' })?.balance).toBe('12.50')
    expect(readOpenAICredits({ has_credits: true, unlimited: false, balance: 3 })?.balance).toBe('3')
    expect(readOpenAICredits({ balance: '1' })).toBeNull()
    expect(readOpenAICredits(null)).toBeNull()
  })

  it('stays hidden when no balance is known', () => {
    expect(mountBadge({}).find('[data-testid="openai-codex-credits"]').exists()).toBe(false)
  })

  it('shows the cached decimal balance unchanged', () => {
    const wrapper = mountBadge({
      codex_credits_snapshot: { credits: { has_credits: true, unlimited: false, balance: '12.50' }, fetched_at: 1700000000 },
    })
    expect(wrapper.get('[data-testid="openai-codex-credits"]').text()).toContain('12.50')
  })

  it('prefers the live query result and renders unlimited and empty states', () => {
    const cached = { codex_credits_snapshot: { credits: { has_credits: true, unlimited: false, balance: '5' }, fetched_at: 1 } }
    const live = mountBadge(cached, { source: 'active', fetched_at: 2, credits: { has_credits: true, unlimited: true, balance: null } })
    expect(live.text()).toContain('admin.accounts.openaiQuotaReset.pointsUnlimited')
    const empty = mountBadge(cached, { source: 'active', fetched_at: 2, credits: { has_credits: false, unlimited: false, balance: null } })
    expect(empty.text()).toContain('0')
    const unknown = mountBadge(cached, { source: 'active', fetched_at: 2 })
    expect(unknown.find('[data-testid="openai-codex-credits"]').exists()).toBe(false)
  })
})
