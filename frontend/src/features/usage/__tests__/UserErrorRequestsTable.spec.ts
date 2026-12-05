import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import type { UserErrorRequest } from '@/types'
import UserErrorRequestsTable from '../presentation/widgets/UserErrorRequestsTable.vue'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key,
    }),
  }
})

function errorRowFactory(overrides: Partial<UserErrorRequest> = {}): UserErrorRequest {
  return {
    id: 42,
    created_at: '2026-12-05T10:15:00Z',
    model: 'claude-sonnet-4-5-20250929-very-long-variant',
    inbound_endpoint: '/v1/messages',
    status_code: 502,
    category: 'upstream',
    platform: 'anthropic',
    message: 'Upstream gateway returned bad gateway due to transient socket reset on edge node',
    key_name: 'deleted-prod-key',
    key_deleted: true,
    group_name: 'Anthropic Pro',
    ...overrides,
  }
}

function mountTable(props: {
  rows: UserErrorRequest[]
  loading: boolean
}) {
  return mount(UserErrorRequestsTable, {
    props: {
      ...props,
      total: props.rows.length,
      page: 1,
      pageSize: 20,
    },
    global: {
      stubs: {
        IpGeoBatchToolbar: true,
        DataTable: {
          template: '<div data-testid="desktop-error-table-stub" />',
        },
        Pagination: true,
        EmptyState: {
          props: ['title'],
          template: '<div data-testid="empty-state-stub">{{ title }}</div>',
        },
        Icon: {
          props: ['name'],
          template: '<i :data-icon="name" />',
        },
        UserErrorDetailModal: {
          props: ['show', 'errorId'],
          template: '<div v-if="show" data-testid="error-detail-dialog-stub">{{ errorId }}</div>',
        },
      },
    },
  })
}

describe('UserErrorRequestsTable mobile list', () => {
  it('renders mobile-error-requests-list and opens UserErrorDetailDialog when clicking a card', async () => {
    const wrapper = mountTable({
      rows: [errorRowFactory()],
      loading: false,
    })

    const mobile = wrapper.get('[data-testid="mobile-error-requests-list"]')
    expect(mobile.classes()).toContain('md:hidden')
    expect(mobile.classes()).toContain('overflow-x-hidden')

    const card = mobile.get('[data-testid="mobile-error-card"]')
    expect(card.text()).toContain('502')
    expect(card.text()).toContain('usage.errors.categories.upstream')
    expect(card.text()).toContain('claude-sonnet-4-5-20250929-very-long-variant')
    expect(card.text()).toContain('deleted-prod-key')
    expect(card.text()).toContain('usage.errors.keyDeleted')
    expect(card.text()).toContain('Anthropic Pro')
    expect(card.text()).toContain('Upstream gateway returned bad gateway')
    expect(card.text()).toContain('usage.detail.viewDetails')

    await card.trigger('click')
    expect(wrapper.get('[data-testid="error-detail-dialog-stub"]').text()).toBe('42')
  })

  it('renders loading and empty states on mobile', async () => {
    const wrapper = mountTable({
      rows: [],
      loading: true,
    })

    expect(wrapper.find('[data-testid="mobile-error-requests-loading"]').exists()).toBe(true)

    await wrapper.setProps({ loading: false })
    expect(wrapper.find('[data-testid="mobile-error-requests-empty"]').exists()).toBe(true)
  })
})
