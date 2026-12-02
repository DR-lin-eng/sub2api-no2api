import { describe, expect, it, vi } from 'vitest'
import { MEDIA_STUDIO_COOKIE_SESSION_TOKEN } from '@/features/media-studio/data/datasources/mediaStudioDatasource'
import { useMediaStudioController } from '@/features/media-studio/presentation/composables/useMediaStudioController'
import {
  formatMediaStudioImagePriceRange,
  formatMediaStudioImageTierBreakdown,
  formatMediaStudioMultiplierRange,
} from '@/features/media-studio/presentation/utils/mediaStudioFormatters'
import { renderMediaStudioMarkdown } from '@/features/media-studio/presentation/utils/mediaStudioMarkdown'

describe('media studio chat mode and cookie session', () => {
  it('establishes cookie-only session without api_key and streams multimodal chat with images', async () => {
    const streamChat = vi.fn(async (apiKey, payload, options) => {
      expect(apiKey).toBe(MEDIA_STUDIO_COOKIE_SESSION_TOKEN)
      expect(payload.model).toBe('gpt-4o')
      expect(payload.reasoning_effort).toBe('high')
      expect(payload.messages[0]).toEqual({ role: 'system', content: 'Be concise' })
      const userMsg = payload.messages[1]
      expect(userMsg.role).toBe('user')
      expect(Array.isArray(userMsg.content)).toBe(true)
      options?.onDelta?.({ reasoning: 'Inspecting image...' })
      options?.onDelta?.({ content: 'This is a **teal** icon.', usage: { promptTokens: 20, completionTokens: 8, totalTokens: 28 } })
      return {
        content: 'This is a **teal** icon.',
        reasoning: 'Inspecting image...',
        usage: { promptTokens: 20, completionTokens: 8, totalTokens: 28 },
      }
    })

    const controller = useMediaStudioController({
      ownerID: 7,
      getConfig: vi.fn(async () => ({
        groups: [
          { group_id: 10, group_name: 'OpenAI', platform: 'openai', media_type: 'image', models: ['gpt-image-2'] },
          { group_id: 10, group_name: 'OpenAI', platform: 'openai', media_type: 'chat', models: ['gpt-4o'] },
        ],
        storage_available: true,
      })),
      createSession: vi.fn(async (mediaType, groupId) => ({
        authenticated: true,
        group_id: groupId,
        media_type: mediaType,
      })),
      listModels: vi.fn(async (_key, mediaType) => ({
        object: 'list',
        data: mediaType === 'chat' ? [{ id: 'gpt-4o' }] : [{ id: 'gpt-image-2' }],
      })),
      estimateCost: vi.fn(),
      streamChat,
    })

    await controller.loadMediaGroups()
    await controller.selectMode('chat')

    expect(controller.selectedModeId.value).toBe('chat')
    expect(controller.model.value).toBe('gpt-4o')
    expect(controller.mediaStudioApiKey.value).toBe(MEDIA_STUDIO_COOKIE_SESSION_TOKEN)

    controller.chatSystemPrompt.value = 'Be concise'
    controller.chatReasoningEffort.value = 'high'
    const pngFile = new File([new Uint8Array([137, 80, 78, 71])], 'sample.png', { type: 'image/png' })
    await controller.addImageAttachments([pngFile])
    controller.prompt.value = 'Describe this image'

    expect(controller.canSubmit.value).toBe(true)
    await controller.submitPrompt()

    expect(streamChat).toHaveBeenCalledTimes(1)
    const assistant = controller.conversation.value.messages.find(m => m.role === 'assistant')
    expect(assistant?.mode).toBe('chat')
    expect(assistant?.status).toBe('completed')
    expect(assistant?.content).toBe('This is a **teal** icon.')
    expect(assistant?.reasoning).toBe('Inspecting image...')
    expect(assistant?.usage?.totalTokens).toBe(28)
    // Chat messages do not crowd the media job bar
    expect(controller.jobs.value).toHaveLength(0)
  })

  it('auto-matches a group with models on mode switch and auto-switches mode when selecting an image model', async () => {
    const controller = useMediaStudioController({
      ownerID: 9,
      getConfig: vi.fn(async () => ({
        groups: [
          { group_id: 1, group_name: 'Empty Chat Group', platform: 'openai', media_type: 'chat', models: [] },
          { group_id: 2, group_name: 'Chat Pro', platform: 'openai', media_type: 'chat', models: ['gpt-4o', 'gpt-4.1'] },
          { group_id: 3, group_name: 'Image Pro', platform: 'openai', media_type: 'image', models: ['gpt-image-2'] },
        ],
        storage_available: true,
      })),
      createSession: vi.fn(async (mediaType, groupId) => ({
        authenticated: true,
        group_id: groupId,
        media_type: mediaType,
      })),
      listModels: vi.fn(async (_key, mediaType, groupId) => ({
        object: 'list',
        data: mediaType === 'chat' && groupId === 2
          ? [{ id: 'gpt-4o' }, { id: 'gpt-4.1' }]
          : mediaType === 'image' && groupId === 3
            ? [{ id: 'gpt-image-2' }]
            : [],
      })),
      estimateCost: vi.fn(),
    })

    await controller.loadMediaGroups()
    expect(controller.selectedModeId.value).toBe('image')
    expect(controller.selectedGroupId.value).toBe(3)

    // Switch to chat: must skip empty group 1 and auto-select group 2 with models!
    await controller.selectMode('chat')
    expect(controller.selectedModeId.value).toBe('chat')
    expect(controller.selectedGroupId.value).toBe(2)
    expect(controller.model.value).toBe('gpt-4o')

    // User picks an image model from top-right switcher while in chat mode -> auto-switches to image mode!
    await controller.selectModelTarget({ groupId: 3, mediaType: 'image', modelId: 'gpt-image-2' })
    expect(controller.selectedModeId.value).toBe('image')
    expect(controller.selectedGroupId.value).toBe(3)
    expect(controller.model.value).toBe('gpt-image-2')
  })

  it('sanitizes markdown safely and renders code copy button', () => {
    const html = renderMediaStudioMarkdown('# Hello\n\n```ts\nconst x = 1\n```\n\n<script>alert(1)</script>\n\n[link](https://example.com)')
    expect(html).not.toContain('<script>')
    expect(html).toContain('data-copy-code="1"')
    expect(html).toContain('target="_blank"')
    expect(html).toContain('rel="noopener noreferrer"')
  })

  it('formats multiplier ranges and per-image tier pricing cleanly', () => {
    expect(formatMediaStudioMultiplierRange([1, 0.5, 1.5])).toBe('0.5x ~ 1.5x')
    expect(formatMediaStudioMultiplierRange([1, 1])).toBe('1x')
    expect(formatMediaStudioImagePriceRange([
      { price_1k: 0.02, price_2k: 0.04, price_4k: 0.06, min_price: 0.02, max_price: 0.06, currency: 'USD' },
      { price_1k: 0.04, price_2k: 0.08, price_4k: 0.12, min_price: 0.04, max_price: 0.12, currency: 'USD' },
    ], '/张')).toBe('$0.02~$0.12/张')
    expect(formatMediaStudioImageTierBreakdown({
      price_1k: 0.04,
      price_2k: 0.08,
      price_4k: 0.12,
      min_price: 0.04,
      max_price: 0.12,
      currency: 'USD',
    })).toBe('1K $0.04 · 2K $0.08 · 4K $0.12')
  })
})
