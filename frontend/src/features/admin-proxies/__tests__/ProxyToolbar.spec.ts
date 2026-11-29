import { beforeEach, describe, expect, it, vi } from 'vitest'
import { computed } from 'vue'
import { mount } from '@vue/test-utils'
import ProxyToolbar from '../presentation/widgets/ProxyToolbar.vue'
import { useProxyColumnPreferences } from '../presentation/composables/useProxyColumnPreferences'
import type { Column } from '@/common/types/uiTypes'

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params?: Record<string, unknown>) =>
        params?.count != null ? `${key}:${params.count}` : key,
    }),
  }
})

const sampleColumns: Column[] = [
  { key: 'select', label: '', sortable: false },
  { key: 'name', label: 'Name', sortable: true },
  { key: 'protocol', label: 'Protocol', sortable: true },
  { key: 'address', label: 'Address', sortable: false },
  { key: 'auth', label: 'Auth', sortable: false },
  { key: 'created_at', label: 'Created', sortable: true },
  { key: 'actions', label: 'Actions', sortable: false },
]

describe('useProxyColumnPreferences', () => {
  beforeEach(() => {
    localStorage.clear()
  })

  it('hides auth and created_at by default and persists toggles', () => {
    const allCols = computed(() => sampleColumns)
    const prefs = useProxyColumnPreferences(allCols)

    expect(prefs.visibleColumns.value.map((c) => c.key)).toEqual([
      'select',
      'name',
      'protocol',
      'address',
      'actions',
    ])
    expect(prefs.isColumnVisible('auth')).toBe(false)
    expect(prefs.isColumnVisible('created_at')).toBe(false)

    prefs.toggleColumn('auth')
    expect(prefs.isColumnVisible('auth')).toBe(true)
    expect(JSON.parse(localStorage.getItem('proxy-hidden-columns')!)).toEqual(['created_at'])
  })
})

describe('ProxyToolbar', () => {
  const mountToolbar = (selectedCount: number) =>
    mount(ProxyToolbar, {
      props: {
        searchQuery: '',
        protocol: '',
        status: '',
        protocolOptions: [{ value: '', label: 'All' }],
        statusOptions: [{ value: '', label: 'All' }],
        loading: false,
        batchTesting: false,
        batchQualityChecking: false,
        autoAssignmentLoading: false,
        autoAssignmentEnabled: true,
        selectedCount,
        toggleableColumns: sampleColumns.filter((c) => !['select', 'name', 'actions'].includes(c.key)),
        isColumnVisible: (key: string) => key !== 'auth' && key !== 'created_at',
      },
      global: {
        stubs: {
          Select: true,
          Icon: true,
          Teleport: true,
        },
      },
    })

  it('hides contextual bulk bar when nothing is selected and reveals it when rows are selected', () => {
    const emptyWrapper = mountToolbar(0)
    expect(emptyWrapper.text()).not.toContain('admin.proxies.batchDeleteAction')

    const selectedWrapper = mountToolbar(3)
    expect(selectedWrapper.text()).toContain('admin.proxies.selectedCount:3')
    expect(selectedWrapper.text()).toContain('admin.proxies.batchDeleteAction')
  })

  it('opens More Actions menu and emits column toggle & batch actions', async () => {
    const wrapper = mountToolbar(0)
    const trigger = wrapper.get('button[title="admin.proxies.moreActions"]')
    await trigger.trigger('click')

    expect(wrapper.text()).toContain('admin.proxies.menuGroupHealth')
    expect(wrapper.text()).toContain('admin.proxies.columnSettings')

    const authButton = wrapper.findAll('button').find((b) => b.text().trim() === 'Auth')
    expect(authButton).toBeDefined()
    await authButton!.trigger('click')
    expect(wrapper.emitted('toggleColumn')).toEqual([['auth']])

    const testBtn = wrapper.findAll('button').find((b) => b.text().includes('admin.proxies.testConnection'))
    expect(testBtn).toBeDefined()
    await testBtn!.trigger('click')
    expect(wrapper.emitted('batchTest')).toHaveLength(1)
  })
})
