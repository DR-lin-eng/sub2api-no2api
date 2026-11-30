import { beforeEach, describe, expect, it, vi } from 'vitest'

const get = vi.fn()
vi.mock('@/core/networks/client', () => ({ apiClient: { get: (...args: unknown[]) => get(...args) } }))

import { getHistory } from '@/features/billing/data/datasources/redeemDatasource'

describe('redeem history datasource', () => {
  beforeEach(() => get.mockReset())

  it('requests one page through the shared client', async () => {
    const page = { items: [{ id: 1 }], total: 41, page: 3, page_size: 20, pages: 3 }
    get.mockResolvedValue({ data: page })
    await expect(getHistory(3, 20)).resolves.toEqual(page)
    expect(get).toHaveBeenCalledWith('/redeem/history', { params: { page: 3, page_size: 20 } })
  })

  it('defaults to the first page of 20', async () => {
    get.mockResolvedValue({ data: { items: [], total: 0, page: 1, page_size: 20, pages: 0 } })
    await getHistory()
    expect(get).toHaveBeenCalledWith('/redeem/history', { params: { page: 1, page_size: 20 } })
  })
})
