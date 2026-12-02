import { beforeEach, describe, expect, it, vi } from 'vitest'

const { get, post, put } = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
  put: vi.fn()
}))

vi.mock('@/core/networks/client', () => ({
  apiClient: { get, post, put }
}))

import {
  getUpstreamBillingProbeSettings,
  setUpstreamBillingProbeEnabled,
  updateUpstreamBillingProbeSettings
} from '@/features/admin-accounts/data/datasources/adminAccountsDatasource'
import { getUpstreamBillingRatesWithEtag } from '@/features/admin-accounts/data/datasources/adminAccountQueries'
import {
  previewUpstreamGroup,
  probeUpstreamBilling,
  probeUpstreamBillingBatch,
  queryUpstreamQuota
} from '@/features/admin-accounts/data/datasources/adminAccountActions'

describe('admin account upstream billing probe API', () => {
  beforeEach(() => {
    get.mockReset()
    post.mockReset()
    put.mockReset()
  })

  it('reads and updates global settings', async () => {
    const settings = { enabled: true, interval_minutes: 30 }
    get.mockResolvedValueOnce({ data: settings })
    put.mockResolvedValueOnce({ data: settings })

    await expect(getUpstreamBillingProbeSettings()).resolves.toEqual(settings)
    await expect(updateUpstreamBillingProbeSettings(settings)).resolves.toEqual(settings)
    expect(get).toHaveBeenCalledWith('/admin/accounts/upstream-billing-probe/settings')
    expect(put).toHaveBeenCalledWith('/admin/accounts/upstream-billing-probe/settings', settings)
  })

  it('uses dedicated account and batch endpoints', async () => {
    const result = { account_id: 7, snapshot: { status: 'unsupported' } }
    put.mockResolvedValueOnce({ data: {} })
    post.mockResolvedValueOnce({ data: result })
    post.mockResolvedValueOnce({ data: { results: [result] } })

    await setUpstreamBillingProbeEnabled(7, true)
    await expect(probeUpstreamBilling(7)).resolves.toEqual(result)
    await expect(probeUpstreamBillingBatch([7])).resolves.toEqual([result])

    expect(put).toHaveBeenCalledWith('/admin/accounts/7/upstream-billing-probe', { enabled: true })
    expect(post).toHaveBeenNthCalledWith(1, '/admin/accounts/7/upstream-billing-probe')
    expect(post).toHaveBeenNthCalledWith(
      2,
      '/admin/accounts/upstream-billing-probe/batch',
      { account_ids: [7] },
      { timeout: 120000 }
    )
  })

  it('queries transient upstream quota through its dedicated command', async () => {
    const result = {
      account_id: 7,
      observed_at: '2026-07-17T00:00:00Z',
      quota: { provider: 'sub2api', mode: 'balance', unit: 'USD', remaining: 80 }
    }
    post.mockResolvedValueOnce({ data: result })

    await expect(queryUpstreamQuota(7)).resolves.toEqual(result)
    expect(post).toHaveBeenCalledWith('/admin/accounts/7/upstream-quota/query')
  })

  it('reads only persisted rate snapshots and supports ETag revalidation', async () => {
    const data = { items: [{ account_id: 7, snapshot: { status: 'ok' } }], total: 1, page: 1, page_size: 20 }
    get.mockResolvedValueOnce({ status: 200, headers: { etag: '"rate-v1"' }, data })

    await expect(getUpstreamBillingRatesWithEtag(1, 20, { sort_by: 'name', sort_order: 'asc', excel_bps: 'enabled' })).resolves.toEqual({
      notModified: false,
      etag: '"rate-v1"',
      data
    })
    expect(get).toHaveBeenCalledWith('/admin/accounts/upstream-billing-rates', expect.objectContaining({
      params: expect.objectContaining({ page: 1, page_size: 20, sort_by: 'name', sort_order: 'asc', excel_bps: 'enabled' }),
      validateStatus: expect.any(Function)
    }))

    get.mockResolvedValueOnce({ status: 304, headers: { etag: '"rate-v1"' }, data: '' })
    await expect(getUpstreamBillingRatesWithEtag(1, 20, undefined, { etag: '"rate-v1"' })).resolves.toEqual({
      notModified: true,
      etag: '"rate-v1"',
      data: null
    })
    expect(get).toHaveBeenNthCalledWith(2, '/admin/accounts/upstream-billing-rates', expect.objectContaining({
      headers: { 'If-None-Match': '"rate-v1"' }
    }))
  })

  it('previews upstream group using either a saved account ID or draft credentials', async () => {
    const preview = { group_name: 'VIP Group', group_description: 'Low latency tier' }
    post
      .mockResolvedValueOnce({ data: preview })
      .mockResolvedValueOnce({ data: preview })
      .mockResolvedValueOnce({ data: preview })

    await expect(previewUpstreamGroup(7)).resolves.toEqual(preview)
    await expect(
      previewUpstreamGroup({
        platform: 'openai',
        base_url: 'https://relay.example.com',
        api_key: 'sk-draft',
        proxy_id: null,
      })
    ).resolves.toEqual(preview)
    await expect(
      previewUpstreamGroup({
        platform: 'openai',
        base_url: 'https://relay.example.com',
        api_key: 'sk-draft',
        proxy_id: 5,
      })
    ).resolves.toEqual(preview)

    expect(post).toHaveBeenNthCalledWith(
      1,
      '/admin/accounts/upstream-billing-probe/group-preview',
      { account_id: 7 }
    )
    expect(post).toHaveBeenNthCalledWith(
      2,
      '/admin/accounts/upstream-billing-probe/group-preview',
      { platform: 'openai', base_url: 'https://relay.example.com', api_key: 'sk-draft' }
    )
    expect(post).toHaveBeenNthCalledWith(
      3,
      '/admin/accounts/upstream-billing-probe/group-preview',
      { platform: 'openai', base_url: 'https://relay.example.com', api_key: 'sk-draft', proxy_id: 5 }
    )
  })
})
