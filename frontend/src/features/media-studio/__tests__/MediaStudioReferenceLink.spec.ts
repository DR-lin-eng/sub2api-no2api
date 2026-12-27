import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import MediaStudioReferenceLink from '../presentation/widgets/MediaStudioReferenceLink.vue'
import type { MediaStudioReferenceLimits } from '../presentation/composables/useMediaStudioAttachments'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

const limits: MediaStudioReferenceLimits = {
  enabled: ['image', 'audio'],
  mimeTypes: { image: undefined, video: undefined, audio: undefined, chat: undefined },
  maxFiles: { image: 1, video: 0, audio: 1, chat: 0 },
  maxFileSizeMB: { image: 20, video: 20, audio: 20, chat: 0 },
  maxTotalFiles: 70,
  maxTotalFileSizeMB: 32,
}

describe('video provider reference link', () => {
  it('offers a fixed external file host only for images and videos and never sends the draft', async () => {
    const wrapper = mount(MediaStudioReferenceLink, {
      props: { limits: { ...limits, enabled: ['image', 'video', 'audio'] }, attachments: [] },
    })
    await wrapper.get('input').setValue('https://media.example.com/clip?draft=private')
    for (const type of ['image', 'video']) {
      await wrapper.get('select').setValue(type)
      expect(wrapper.get('a').attributes()).toMatchObject({
        href: 'https://file.sang.pub/',
        target: '_blank',
        rel: 'noopener noreferrer',
      })
    }
    await wrapper.get('select').setValue('audio')
    expect(wrapper.find('a').exists()).toBe(false)
    expect(wrapper.emitted('add')).toBeUndefined()
  })

  it('adds an allowed link without loading an external preview', async () => {
    const wrapper = mount(MediaStudioReferenceLink, { props: { limits, attachments: [] } })
    expect(wrapper.findAll('option')).toHaveLength(2)
    await wrapper.get('select').setValue('audio')
    await wrapper.get('input').setValue('https://cdn.example/sound.mp3?sig=123')
    await wrapper.get('button').trigger('click')
    expect(wrapper.emitted('add')?.[0][0]).toMatchObject({
      kind: 'audio', mimeType: 'text/uri-list', name: 'cdn.example', url: 'https://cdn.example/sound.mp3?sig=123', previewUrl: '',
    })
    expect(wrapper.find('img,video,audio').exists()).toBe(false)
    expect(wrapper.get('input').element.value).toBe('')
  })

  it('allows the tenth link but rejects a format mismatch and a mixed total overflow', async () => {
    const attachments = Array.from({ length: 9 }, (_, i) => ({
      id: String(i), kind: 'image' as const, name: 'cdn.example', mimeType: 'text/uri-list', size: 0, previewUrl: '',
      url: 'https://cdn.example/img' + i + '.png', status: 'ready' as const, error: '',
    }))
    const wrapper = mount(MediaStudioReferenceLink, { props: { limits: {
      ...limits, maxTotalFiles: 10, maxFiles: { ...limits.maxFiles, image: 30 },
    }, attachments } })
    await wrapper.get('input').setValue('https://cdn.example/clip.mp4?name=pic.jpg')
    await wrapper.get('button').trigger('click')
    expect(wrapper.get('[role="alert"]').text()).toContain('wrongFormat')
    await wrapper.get('input').setValue('https://cdn.example/img10.png')
    await wrapper.get('button').trigger('click')
    expect(wrapper.emitted('add')).toHaveLength(1)
    await wrapper.setProps({ attachments: [...attachments, { ...attachments[0], id: '10' }] })
    await wrapper.get('select').setValue('audio')
    await wrapper.get('input').setValue('https://cdn.example/a.mp3')
    await wrapper.get('button').trigger('click')
    expect(wrapper.get('[role="alert"]').text()).toContain('count')
    expect(wrapper.emitted('add')).toHaveLength(1)
  })

  it.each(['data:text/plain,hi', 'http://localhost/clip', 'https://user:pass@example.org/file', '/private'])('rejects %s', async link => {
    const wrapper = mount(MediaStudioReferenceLink, { props: { limits, attachments: [] } })
    await wrapper.get('input').setValue(link)
    await wrapper.get('button').trigger('click')
    expect(wrapper.emitted('add')).toBeUndefined()
    expect(wrapper.get('[role="alert"]').text()).toContain('link.invalid')
  })
})
