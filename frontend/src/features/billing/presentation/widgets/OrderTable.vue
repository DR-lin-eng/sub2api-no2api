<template>
  <div>
    <div class="hidden md:block">
      <DataTable :columns="columns" :data="orders" :loading="loading">
        <template #cell-id="{ value }">
          <span class="font-mono text-sm">#{{ value }}</span>
        </template>
        <template #cell-out_trade_no="{ value }">
          <span class="text-sm text-gray-900 dark:text-white">{{ value }}</span>
        </template>
        <template v-if="showUser" #cell-user_email="{ value, row }">
          <div class="text-sm">
            <span class="text-gray-900 dark:text-white">{{ value || row.user_name || '#' + row.user_id }}</span>
            <span v-if="row.user_notes" class="ml-1 text-xs text-gray-400">({{ row.user_notes }})</span>
          </div>
        </template>
        <template #cell-pay_amount="{ value, row }">
          <div class="text-sm">
            <p v-if="row.crypto_quote" class="font-semibold tabular-nums">{{ row.crypto_quote.amount }} {{ row.crypto_quote.asset }}</p>
            <span class="font-medium text-gray-900 dark:text-white">{{ paymentAmountSymbol(row) }}{{ value.toFixed(2) }}</span>
            <span v-if="row.fee_rate > 0" class="ml-1 text-xs text-gray-400" :title="t('payment.orders.fee') + ': ' + row.fee_rate + '%'">
              ({{ t('payment.orders.fee') }} {{ row.fee_rate }}%)
            </span>
            <div v-if="row.amount !== row.pay_amount || (row.bonus_amount ?? 0) > 0" class="text-xs text-gray-500">
              {{ t('payment.orders.creditedAmount') }}: {{ creditedAmountSymbol }}{{ row.amount.toFixed(2) }}
              <span v-if="(row.bonus_amount ?? 0) > 0" class="ml-1 text-amber-600 dark:text-amber-400">
                ({{ t('payment.orders.bonusIncluded', { amount: creditedAmountSymbol + (row.bonus_amount ?? 0).toFixed(2) }) }})
              </span>
            </div>
          </div>
        </template>
        <template #cell-payment_type="{ value }">
          <span class="text-sm text-gray-700 dark:text-gray-300">{{ paymentMethodLabel(t, value) }}</span>
        </template>
        <template #cell-status="{ value }">
          <OrderStatusBadge :status="value" />
        </template>
        <template #cell-created_at="{ value }">
          <span class="text-xs text-gray-500 dark:text-gray-400">{{ formatDate(value) }}</span>
        </template>
        <template #cell-actions="{ row }">
          <slot name="actions" :row="row" />
        </template>
      </DataTable>
    </div>

    <OrderMobileList class="md:hidden" :orders="orders" :loading="loading" :show-user="showUser">
      <template v-if="$slots.actions" #actions="{ row }">
        <slot name="actions" :row="row" />
      </template>
    </OrderMobileList>
  </div>
</template>

<script setup lang="ts">
import { paymentMethodLabel } from '@/features/billing/paymentLocale'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { PaymentOrder } from '@/features/billing/paymentContracts'
import type { Column } from '@/common/types/uiTypes'
import DataTable from '@/common/widgets/data/DataTable.vue'
import OrderMobileList from '@/features/billing/presentation/widgets/OrderMobileList.vue'
import OrderStatusBadge from '@/features/billing/presentation/widgets/OrderStatusBadge.vue'
import { currencySymbol } from '@/features/billing/paymentDisplay'

const { t } = useI18n()

const props = defineProps<{
  orders: PaymentOrder[]
  loading: boolean
  showUser?: boolean
}>()

function formatDate(dateStr: string) { return new Date(dateStr).toLocaleString() }

const creditedAmountSymbol = currencySymbol('USD')

function paymentAmountSymbol(order: PaymentOrder): string {
  return currencySymbol(order.currency)
}

const columns = computed((): Column[] => {
  const cols: Column[] = [
    { key: 'id', label: t('payment.orders.orderId') },
    { key: 'out_trade_no', label: t('payment.orders.orderNo') },
  ]
  if (props.showUser) {
    cols.push({ key: 'user_email', label: t('payment.admin.colUser') })
  }
  cols.push(
    { key: 'pay_amount', label: t('payment.orders.payAmount') },
    { key: 'payment_type', label: t('payment.orders.paymentMethod') },
    { key: 'status', label: t('payment.orders.status') },
    { key: 'created_at', label: t('payment.orders.createdAt') },
    { key: 'actions', label: t('common.actions') },
  )
  return cols
})
</script>
