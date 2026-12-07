import { describe, expect, it, vi } from 'vitest'
const { get } = vi.hoisted(() => ({ get: vi.fn() }))
vi.mock('@/core/networks/client', () => ({ apiClient: { get } }))
import { buildCodexModelsManifestUrl, fetchCodexModelsManifest } from '../data/datasources/codexCatalogDatasource'

describe('automatic Codex catalog', () => {
  it('uses automatic identity unless a client explicitly negotiates a version', () => {
    expect(buildCodexModelsManifestUrl('https://gateway.example/v1/')).toBe('https://gateway.example/v1/models?format=codex')
    expect(buildCodexModelsManifestUrl('https://gateway.example', '0.200.0')).toContain('client_version=0.200.0')
  })
  it('uses the gateway key without browser session cookies and preserves unknown catalog fields', async () => {
    get.mockResolvedValueOnce({ data: '{"models":[{"slug":"future","future_capability":true}]}' })
    const text = await fetchCodexModelsManifest('https://gateway.example', 'sk-user-test')
    expect(JSON.parse(text).models[0].future_capability).toBe(true)
    expect(get).toHaveBeenLastCalledWith(expect.stringContaining('format=codex'), expect.objectContaining({
      gatewayCredential: true, withCredentials: false, headers: expect.objectContaining({ Authorization: 'Bearer sk-user-test' }),
    }))
  })
  it('rejects error envelopes instead of downloading them', async () => {
    get.mockResolvedValueOnce({ data: '{"error":{"message":"unavailable"}}' })
    await expect(fetchCodexModelsManifest('https://gateway.example', 'sk-user-test')).rejects.toThrow('Invalid model catalog')
  })
})
