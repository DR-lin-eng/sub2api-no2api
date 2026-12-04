import { flushPromises, shallowMount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { reactive } from 'vue'
import ModelPlazaPage from '../presentation/pages/ModelPlazaPage.vue'
import ModelPlazaContent from '../presentation/widgets/ModelPlazaContent.vue'
import {
  getModelPlaza,
  getModelPlazaHealth,
  type PlazaHealthSnapshot
} from '../data/datasources/modelPlazaDatasource'

vi.mock('vue-router', () => ({ useRoute: () => ({ query: {} }) }))
vi.mock('@/core/stores/appStore', () => ({ useAppStore: () => ({ fetchPublicSettings: vi.fn() }) }))
vi.mock('@/features/auth', () => ({ useAuthStore: () => viewer }))
vi.mock('@/common/widgets/layout/AppLayout.vue', () => ({ default: {} }))
vi.mock('../presentation/widgets/PlazaNavBar.vue', () => ({ default: {} }))
vi.mock('../presentation/widgets/ModelPlazaContent.vue', () => ({
  default: { props: ['response', 'health', 'loading', 'error'], template: '<div />' }
}))
vi.mock('../data/datasources/modelPlazaDatasource', () => ({
  getModelPlaza: vi.fn(),
  getModelPlazaHealth: vi.fn()
}))

const viewer = reactive({ isAuthenticated: true, user: { id: 1 } })
const prices = vi.mocked(getModelPlaza)
const health = vi.mocked(getModelPlazaHealth)
const snapshot: PlazaHealthSnapshot = { updated_at: '2026-12-04T00:00:00Z', groups: {} }

afterEach(() => {
  vi.resetAllMocks()
  vi.useRealTimers()
  viewer.user = { id: 1 }
})

describe('Model Plaza price and health loading', () => {
  it('keeps the pricing page working against an older or disabled server', async () => {
    const catalog = { description: 'Previous API', groups: [] }
    prices.mockResolvedValue(catalog)
    health.mockRejectedValue(new Error('health endpoint is unavailable'))
    const page = shallowMount(ModelPlazaPage)
    try {
      await flushPromises()
      expect(page.findComponent(ModelPlazaContent).props('response')).toEqual(catalog)
      expect(health).toHaveBeenCalledTimes(1)
      expect(page.findComponent(ModelPlazaContent).props('health')).toBeNull()
    } finally {
      page.unmount()
    }
  })

  it('drops an old user response and refreshes health for the current user', async () => {
    vi.useFakeTimers()
    prices.mockResolvedValue({ description: '', groups: [], health_enabled: true })
    let finishPrevious: (value: PlazaHealthSnapshot) => void = () => undefined
    health
      .mockImplementationOnce(() => new Promise(resolve => { finishPrevious = resolve }))
      .mockResolvedValueOnce(snapshot)
      .mockRejectedValueOnce(new Error('temporary failure'))

    const page = shallowMount(ModelPlazaPage)
    try {
      await flushPromises()
      expect(health).toHaveBeenCalledTimes(1)
      viewer.user = { id: 2 }
      await flushPromises()
      expect(health.mock.calls[0][0]?.signal?.aborted).toBe(true)
      finishPrevious({ ...snapshot, updated_at: '2026-12-03T00:00:00Z' })
      await flushPromises()
      expect(page.findComponent(ModelPlazaContent).props('health')).toEqual(snapshot)

      await vi.advanceTimersByTimeAsync(60_000)
      expect(health).toHaveBeenCalledTimes(3)
      expect(page.findComponent(ModelPlazaContent).props('health')).toBeNull()
      expect(page.findComponent(ModelPlazaContent).props('response')).toBeTruthy()
    } finally {
      page.unmount()
    }
  })
})
