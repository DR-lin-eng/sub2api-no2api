import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

const currentDir = dirname(fileURLToPath(import.meta.url))
const homePageSource = readFileSync(resolve(currentDir, '../HomePage.vue'), 'utf8')
const heroCodePreviewSource = readFileSync(
  resolve(currentDir, '../../widgets/home/HomeHeroCodePreview.vue'),
  'utf8',
)

describe('HomePage responsive layout', () => {
  it('guards the default home page against horizontal overflow on narrow viewports', () => {
    expect(homePageSource).toContain('overflow-x-hidden')
    expect(homePageSource).toContain('flex w-full min-w-0 justify-center lg:col-span-6 lg:justify-end')
    expect(homePageSource).toContain('<div class="overflow-x-auto">')
  })

  it('lets the hero code preview terminal shrink and scroll horizontally within mobile bounds', () => {
    expect(heroCodePreviewSource).toContain('class="terminal-container w-full min-w-0 max-w-full lg:max-w-[560px]"')
    expect(heroCodePreviewSource).toContain('class="terminal-window w-full overflow-hidden rounded-2xl')
    expect(heroCodePreviewSource).toContain('class="overflow-x-auto p-4 font-mono')
  })
})
