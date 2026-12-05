import { h } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import type { PaymentOrder } from '@/features/billing/paymentContracts'
import OrderTable from '../presentation/widgets/OrderTable.vue'

const { copyToClipboard } = vi.hoisted(() => ({
  copyToClipboard: vi.fn().mockResolvedValue(true),
}))

vi.mock('@/common/composables/useClipboard', () => ({
  useClipboard: () => ({ copyToClipboard }),
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, paramsOrFallback?: Record<string, string | number> | string) => {
        if (typeof paramsOrFallback === 'object' && paramsOrFallback !== null) {
          return `${key}:${JSON.stringify(paramsOrFallback)}`
        }
        return key
      },
    }),
  }
})

type OrderItem = PaymentOrder & {
  user_email?: string
  user_name?: string
  user_notes?: string
}

function orderFactory(overrides: Partial<OrderItem> = {}): OrderItem {
  return {
    id: 101,
    user_id: 10,
    amount: 100,
    pay_amount: 108,
    currency: 'CNY',
    fee_rate: 8,
    bonus_amount: 10,
    payment_type: 'alipay',
    out_trade_no: 'sub2_202612050001_long_order_no',
    status: 'PENDING',
    order_type: 'balance',
    created_at: '2026-12-05T10:00:00Z',
    expires_at: '2026-12-05T10:30:00Z',
    refund_amount: 0,
    ...overrides,
  }
}

function mountOrderTable(props: {
  orders: OrderItem[]
  loading: boolean
  showUser?: boolean
}, actionsSlot?: (slotProps: { row: OrderItem }) => unknown) {
  return mount(OrderTable, {
    props,
    slots: actionsSlot ? { actions: actionsSlot } : undefined,
    global: {
      stubs: {
        DataTable: {
          template: '<div data-testid="desktop-order-table-stub" />',
        },
        OrderStatusBadge: {
          props: ['status'],
          template: '<span data-testid="order-status-stub">{{ status }}</span>',
        },
        EmptyState: {
          props: ['title'],
          template: '<div data-testid="empty-state-stub">{{ title }}</div>',
        },
        Icon: {
          props: ['name'],
          template: '<i :data-icon="name" />',
        },
      },
    },
  })
}

describe('OrderTable mobile list', () => {
  it('renders mobile-orders-list with amounts, fee, credited/bonus info, and user email when showUser is true', () => {
    const wrapper = mountOrderTable({
      orders: [orderFactory({ user_email: 'buyer@example.com', user_notes: 'VIP' })],
      loading: false,
      showUser: true,
    })

    const mobile = wrapper.get('[data-testid="mobile-orders-list"]')
    expect(mobile.classes()).toContain('md:hidden')
    expect(mobile.classes()).toContain('overflow-x-hidden')
    expect(mobile.text()).toContain('#101')
    expect(mobile.text()).toContain('payment.methods.alipay')
    expect(mobile.text()).toContain('PENDING')
    expect(mobile.text()).toContain('¥108.00')
    expect(mobile.text()).toContain('$100.00')
    expect(mobile.text()).toContain('payment.orders.bonusIncluded')
    expect(mobile.get('[data-testid="mobile-order-user"]').text()).toContain('buyer@example.com')
  })

  it('copies out_trade_no when clicking the order number button', async () => {
    setActivePinia(createPinia())
    copyToClipboard.mockClear()

    const wrapper = mountOrderTable({
      orders: [orderFactory()],
      loading: false,
    })

    await wrapper.get('[data-testid="mobile-order-copy-no"]').trigger('click')
    expect(copyToClipboard).toHaveBeenCalledWith('sub2_202612050001_long_order_no')
  })

  it('renders actions footer only when #actions produces renderable buttons', async () => {
    const onCancel = vi.fn()
    const wrapper = mountOrderTable(
      {
        orders: [
          orderFactory({ id: 1, status: 'PENDING' }),
          orderFactory({ id: 2, status: 'CANCELLED' }),
        ],
        loading: false,
      },
      ({ row }) => h('div', { class: 'flex items-center gap-2' }, [
        row.status === 'PENDING'
          ? h('button', { 'data-testid': 'cancel-btn', onClick: () => onCancel(row.id) }, 'Cancel')
          : null,
      ]),
    )

    const cards = wrapper.findAll('[data-testid="mobile-order-card"]')
    expect(cards).toHaveLength(2)
    expect(cards[0].find('[data-testid="mobile-order-actions"]').exists()).toBe(true)
    expect(cards[1].find('[data-testid="mobile-order-actions"]').exists()).toBe(false)

    await cards[0].get('[data-testid="cancel-btn"]').trigger('click')
    expect(onCancel).toHaveBeenCalledWith(1)
  })

  it('renders loading and empty states on mobile', async () => {
    const wrapper = mountOrderTable({
      orders: [],
      loading: true,
    })

    expect(wrapper.find('[data-testid="mobile-orders-loading"]').exists()).toBe(true)

    await wrapper.setProps({ loading: false })
    expect(wrapper.find('[data-testid="mobile-orders-empty"]').exists()).toBe(true)
  })
})
