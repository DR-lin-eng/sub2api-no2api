import { expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import VideoReadPolicy from '../presentation/widgets/VideoReadPolicy.vue'
import { readVideoReadMode, videoReadPatch, writeVideoReadMode } from '../presentation/videoReadPolicy'
vi.mock("vue-i18n", () => ({ useI18n: () => ({ t: (key: string) => key }) }))

it('preserves unrelated fields and clears nested and legacy aliases', () => {
  const extra = { codex_video_read_bridge_enabled: true, openai: { codex_video_read_bridge: false, other: 42 } }
  expect(readVideoReadMode(extra)).toBe('enabled')
  expect(readVideoReadMode({ ...extra, codex_video_read_bridge: null })).toBe('inherit')
  writeVideoReadMode(extra, 'disabled')
  expect(extra).toEqual({ codex_video_read_bridge: false, openai: { other: 42 } })
  writeVideoReadMode(extra, 'inherit')
  expect(extra).toEqual({ openai: { other: 42 } })
  expect(videoReadPatch('unchanged')).toEqual({})
  expect(videoReadPatch('inherit')).toEqual({ codex_video_read_bridge: null, codex_video_read_bridge_enabled: null })
  expect(videoReadPatch('enabled').codex_video_read_bridge).toBe(true)
})

it('offers unchanged only for bulk edits', async () => {
  const wrapper = mount(VideoReadPolicy, { props: { modelValue: 'inherit' } })
  expect(wrapper.findAll('button')).toHaveLength(3)
  await wrapper.get('[data-testid="codex-video-read-bridge-disabled"]').trigger('click')
  expect(wrapper.emitted('update:modelValue')).toEqual([['disabled']])
  await wrapper.setProps({ bulk: true })
  expect(wrapper.findAll('button')).toHaveLength(4)
  wrapper.unmount()
})
