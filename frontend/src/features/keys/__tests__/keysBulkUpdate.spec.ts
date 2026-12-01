import { beforeEach, describe, expect, it, vi } from 'vitest'

const { put } = vi.hoisted(() => ({ put: vi.fn() }))

vi.mock('@/core/networks/client', () => ({
  apiClient: { put },
}))

import { bulkUpdate } from '../data/datasources/keysDatasource'

describe('keys datasource bulkUpdate', () => {
  beforeEach(() => {
    put.mockReset()
  })

  it('deduplicates ids, caps concurrency at five, and reports per-key failures', async () => {
    let inFlight = 0
    let peak = 0
    put.mockImplementation(async (url: string) => {
      inFlight++
      peak = Math.max(peak, inFlight)
      await new Promise(resolve => setTimeout(resolve, 1))
      inFlight--
      if (url === '/keys/3') throw new Error('forbidden')
      return { data: {} }
    })

    const ids = [1, 2, 3, 4, 5, 6, 7, 1]
    const result = await bulkUpdate(ids, id => ({ status: id % 2 ? 'inactive' : 'active' }))

    expect(put).toHaveBeenCalledTimes(7)
    expect(peak).toBeLessThanOrEqual(5)
    expect(put).toHaveBeenCalledWith('/keys/2', { status: 'active' })
    expect(result.succeededIds).toEqual([1, 2, 4, 5, 6, 7])
    expect(result.failures).toHaveLength(1)
    expect(result.failures[0].id).toBe(3)
  })
})
