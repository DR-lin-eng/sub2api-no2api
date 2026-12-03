import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'
import { useMediaStudioPreview } from '@/features/media-studio/presentation/composables/useMediaStudioPreview'

const currentDir = dirname(fileURLToPath(import.meta.url))

describe('media studio shell', () => {
  it('enables image, video, and chat modes', () => {
    const { modes } = useMediaStudioPreview()
    expect(modes.map(mode => mode.id)).toEqual(['image', 'video', 'chat'])
    expect(modes.every(mode => mode.available)).toBe(true)
  })

  it('uses protected blob video previews with cookie session auth', () => {
    const datasource = readFileSync(resolve(currentDir, '../data/datasources/mediaStudioDatasource.ts'), 'utf8')
    const messageList = readFileSync(resolve(currentDir, '../presentation/widgets/MediaStudioMessageList.vue'), 'utf8')

    expect(datasource).toContain('getVideoGenerationContent')
    expect(datasource).toContain("credentials: 'include'")
    expect(datasource).toContain('headers: authHeaders(apiKey)')
    expect(messageList).toContain('<video')
    expect(messageList).toContain('preload="metadata"')
  })

  it('keeps the modular image parameter controls and native 2.6 output formats', () => {
    const composer = readFileSync(resolve(currentDir, '../presentation/widgets/MediaStudioComposer.vue'), 'utf8')
    const advanced = readFileSync(resolve(currentDir, '../presentation/widgets/MediaStudioAdvancedParamsPopover.vue'), 'utf8')
    const outputFields = readFileSync(resolve(currentDir, '../../../common/widgets/forms/GPTImageOutputFields.vue'), 'utf8')

    expect(composer).toContain('imageAspectRatio')
    expect(composer).toContain('imageResolution')
    expect(composer).toContain("imageOutput?.output_format === 'svg'")
    expect(advanced).toContain('GPTImageOutputFields')
    expect(outputFields).toContain('data-testid="image-output-format"')
    expect(composer).not.toContain("imageOutput?.output_format !== 'gif'")
  })
})
