import { describe, expect, it } from 'vitest'

import type { LocaleCode } from '@/core/i18n'
import { messagesForRoute, type Messages } from '@/core/i18n/__tests__/routeMessages'
import { formatImageSizeSource } from '@/core/utils/imageUsage'
import {
  usageBillingCostLineLabel,
  usageBillingCostLineValues,
  usageErrorCategoryLabel,
} from '@/core/utils/usageLocale'
import type { UsageLog } from '@/types'

function translator(locale: LocaleCode, routePath: string) {
  const messages = messagesForRoute(locale, routePath)
  return (key: string): string => {
    const value = key.split('.').reduce<unknown>((current, segment) => {
      if (!current || typeof current !== 'object') return undefined
      return (current as Messages)[segment]
    }, messages)
    return typeof value === 'string' ? value : key
  }
}

describe('shared usage locale contract', () => {
  const imageSources = ['output', 'input', 'default', 'legacy'] as const
  const expected = {
    en: {
      sources: ['Upstream output', 'Request input', 'Default billing tier', 'Legacy record'],
      costLines: ['Text input', 'Image input', 'Text output', 'Image output', 'Cache creation', 'Cache read', 'Per request', 'Image generation', 'Video generation', 'Voice conversation'],
      missing: 'Not recorded',
      legacy: 'Legacy record',
      unknown: 'Unknown',
      errorCategory: 'Invalid request',
    },
    zh: {
      sources: ['上游输出', '请求输入', '默认计费档位', '历史记录'],
      costLines: ['文本输入', '图片输入', '文本输出', '图片输出', '缓存创建', '缓存读取', '按次请求', '图片生成', '视频生成', '语音通话'],
      missing: '未记录',
      legacy: '历史记录',
      unknown: '未知',
      errorCategory: '参数错误',
    },
  } as const

  it.each(['/usage', '/admin/usage'])('maps every image source and cost line on %s', (routePath) => {
    for (const locale of ['en', 'zh'] as const) {
      const t = translator(locale, routePath)
      const sourceLabels = imageSources.map((image_size_source) => formatImageSizeSource({
        image_size: '1K',
        image_size_source,
      } as UsageLog, t))
      const costLabels = usageBillingCostLineValues.map((key) => (
        usageBillingCostLineLabel(t, key)
      ))

      expect(sourceLabels).toEqual(expected[locale].sources)
      expect(costLabels).toEqual(expected[locale].costLines)
      expect([...sourceLabels, ...costLabels].join(' ')).not.toMatch(/usage\.[A-Za-z0-9_.-]+/)
      expect(usageErrorCategoryLabel(t, 'invalid_request')).toBe(expected[locale].errorCategory)
    }
  })

  it.each(['en', 'zh'] as const)('uses localized fallbacks for unknown values in %s', (locale) => {
    const t = translator(locale, '/usage')

    expect(formatImageSizeSource({ image_size: '1K', image_size_source: 'future' } as UsageLog, t))
      .toBe(expected[locale].legacy)
    expect(formatImageSizeSource({ image_size: '', image_size_source: 'future' } as UsageLog, t))
      .toBe(expected[locale].missing)
    expect(usageBillingCostLineLabel(t, 'future')).toBe(expected[locale].unknown)
    expect(usageErrorCategoryLabel(t, 'future')).toBe(expected[locale].unknown)
  })
})
