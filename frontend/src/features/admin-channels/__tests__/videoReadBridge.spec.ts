import { expect, it } from 'vitest'
import { buildChannelAPIFields, channelToPlatformSections } from '../presentation/channelFormCodec'
import type { Channel } from '../data/datasources/adminChannelsDatasource'

it.each([false, true])('round trips scalar and per-platform video policy %s', enabled => {
  for (const source of [enabled, { openai: enabled }]) {
    const config = { codex_video_read_bridge: source, other: true }
    const sections = channelToPlatformSections({ model_mapping: { openai: {} }, features_config: config } as unknown as Channel, [])
    expect(sections[0].codex_video_read_bridge).toBe(enabled ? 'enabled' : 'disabled')
    expect(buildChannelAPIFields(sections, config).features_config).toMatchObject({ codex_video_read_bridge: { openai: enabled }, other: true })
    sections[0].codex_video_read_bridge = 'inherit'
    expect(buildChannelAPIFields(sections, config).features_config).not.toHaveProperty('codex_video_read_bridge')
  }
})
