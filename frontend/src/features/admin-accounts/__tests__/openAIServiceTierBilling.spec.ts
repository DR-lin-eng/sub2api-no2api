import { describe, expect, it } from 'vitest'
import { isCustomOpenAIBaseUrl } from '../presentation/openAIServiceTierBilling'

describe('isCustomOpenAIBaseUrl', () => {
  it.each([
    ['https://relay.example/v1', true],
    ['HTTP://relay.example/v1', true],
    ['https://api.openai.com/v1', false],
    ['https://API.OPENAI.COM./v1', false],
    ['https://api.openai.com.evil.example/v1', true],
    ['file:///tmp/api', false],
    ['', false],
    [null, false],
  ])('classifies %s', (url, expected) => {
    expect(isCustomOpenAIBaseUrl(url)).toBe(expected)
  })
})
