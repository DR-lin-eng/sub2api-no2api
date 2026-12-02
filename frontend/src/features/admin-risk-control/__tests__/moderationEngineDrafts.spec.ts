import { reactive } from 'vue'
import { describe, expect, it, vi } from 'vitest'

import type { ContentModerationConfig } from '../data/datasources/adminRiskControlDatasource'
import { useModerationEngineDrafts } from '../presentation/composables/moderationEngineDrafts'

const form = () => reactive({
  engine: 'openai' as 'openai' | 'typesafe',
  base_url: 'https://api.openai.com', model: 'omni-moderation-latest', proxy_id: null as number | null,
  timeout_ms: 3000, retry_count: 2, thresholds: { harassment: 0.5 } as Record<string, number>,
  api_keys_text: '', api_key_configured: true, api_key_masked: 'sk-***', api_key_count: 1,
  api_key_masks: ['sk-***'], api_key_statuses: [],
})

const helpers = (onSwitch = vi.fn()) => ({
  normalizeThresholds: (raw: Record<string, number> | undefined) => ({ ...(raw || {}) }),
  parseKeys: (text: string) => text.split('\n').map((v) => v.trim()).filter(Boolean),
  buildThresholds: (raw: Record<string, number>) => ({ ...raw }),
  onSwitch,
})

describe('useModerationEngineDrafts', () => {
  it('keeps both engine drafts and only saves an edited inactive engine', () => {
    const state = form()
    const onSwitch = vi.fn()
    const drafts = useModerationEngineDrafts(state, helpers(onSwitch))
    drafts.loadEngineDrafts({
      engine: 'openai', base_url: 'https://api.openai.com', model: 'omni-moderation-latest',
      engine_configs: { typesafe: { base_url: 'https://ts.example', model: 'jev-latest', api_key_count: 2 } },
    } as unknown as ContentModerationConfig)
    expect(drafts.inactiveEnginePayload()).toBeUndefined()

    drafts.switchEngine('typesafe')
    expect(state.engine).toBe('typesafe')
    expect(state.base_url).toBe('https://ts.example')
    expect(state.api_key_count).toBe(2)
    expect(onSwitch).toHaveBeenCalledOnce()

    state.model = 'jev-2'
    drafts.switchEngine('openai')
    expect(state.base_url).toBe('https://api.openai.com')
    expect(drafts.inactiveEnginePayload()?.typesafe?.model).toBe('jev-2')
    expect(drafts.savedEngine.value).toBe('openai')
  })

  it('uses engine defaults when an older backend omits engine_configs', () => {
    const state = form()
    const drafts = useModerationEngineDrafts(state, helpers())
    drafts.loadEngineDrafts({ engine: 'openai' } as unknown as ContentModerationConfig)
    drafts.switchEngine('typesafe')
    expect(state.base_url).toBe('https://api.typesafe.ai')
    expect(state.model).toBe('jev-latest')
  })

  it('resets clear_api_key and api_keys_mode when switching engines', () => {
    const state = reactive({
      ...form(),
      clear_api_key: true,
      api_keys_mode: 'replace' as 'append' | 'replace',
    })
    const drafts = useModerationEngineDrafts(state, helpers())
    drafts.loadEngineDrafts({ engine: 'openai' } as unknown as ContentModerationConfig)
    drafts.switchEngine('typesafe')
    expect(state.clear_api_key).toBe(false)
    expect(state.api_keys_mode).toBe('append')
  })
})
