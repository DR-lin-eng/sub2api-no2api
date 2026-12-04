import { beforeEach, describe, expect, it, vi } from 'vitest'

const { get, post } = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }))

vi.mock('@/core/networks/client', () => ({
  apiClient: {
    get,
    post,
  },
}))

import { create, getClientIp } from '../data/datasources/keysDatasource'

describe('keys datasource', () => {
  beforeEach(() => {
    get.mockReset()
    post.mockReset()
    post.mockResolvedValue({ data: {} })
  })

  it('sends ordered group bindings together with the legacy primary group', async () => {
    const groupBindings = [
      { group_id: 7, max_rate_multiplier: 1.2 },
      { group_id: 8, max_rate_multiplier: null },
    ]

    await create('routing key', 7, undefined, [], [], 0, undefined, undefined, groupBindings)

    expect(post).toHaveBeenCalledWith('/keys', {
      name: 'routing key',
      group_id: 7,
      group_bindings: groupBindings,
    })
  })

  it('includes concurrency_limit in create payload when positive', async () => {
    await create('concurrent key', 7, undefined, [], [], 50, undefined, undefined, [{ group_id: 7, max_rate_multiplier: null }], 5)

    expect(post).toHaveBeenCalledWith('/keys', {
      name: 'concurrent key',
      group_id: 7,
      group_bindings: [{ group_id: 7, max_rate_multiplier: null }],
      quota: 50,
      concurrency_limit: 5,
    })
  })

  it('fetches current client IP from /keys/client-ip', async () => {
    const { signal } = new AbortController()
    get.mockResolvedValueOnce({ data: { ip: ' 203.0.113.42 ' } })
    await expect(getClientIp(signal)).resolves.toBe('203.0.113.42')
    expect(get).toHaveBeenCalledWith('/keys/client-ip', { signal })
  })
})
