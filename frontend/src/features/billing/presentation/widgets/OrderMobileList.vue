<script setup lang="ts">
import { Comment, Fragment, Text, onUnmounted, ref, useSlots, type VNode } from 'vue'
import { getActivePinia } from 'pinia'
import { useI18n } from 'vue-i18n'
import { useClipboard } from '@/common/composables/useClipboard'
import EmptyState from '@/common/widgets/feedback/EmptyState.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import type { PaymentOrder } from '@/features/billing/paymentContracts'
import { currencySymbol } from '@/features/billing/paymentDisplay'
import { paymentMethodLabel } from '@/features/billing/paymentLocale'
import OrderStatusBadge from '@/features/billing/presentation/widgets/OrderStatusBadge.vue'

type OrderMobileItem = PaymentOrder & {
  user_email?: string
  user_name?: string
  user_notes?: string
}

defineProps<{
  orders: OrderMobileItem[]
  loading: boolean
  showUser?: boolean
}>()

const { t } = useI18n()
const slots = useSlots()
const creditedAmountSymbol = currencySymbol('USD')

const copiedOrderId = ref<number | null>(null)
let copiedTimer: ReturnType<typeof setTimeout> | null = null

onUnmounted(() => {
  if (copiedTimer) {
    clearTimeout(copiedTimer)
    copiedTimer = null
  }
})

function paymentAmountSymbol(order: PaymentOrder): string {
  return currencySymbol(order.currency)
}

function formatDate(dateStr: string): string {
  return new Date(dateStr).toLocaleString()
}

function hasNonEmptyVNode(nodes: unknown[]): boolean {
  for (const item of nodes) {
    if (!item || typeof item !== 'object') continue
    const node = item as VNode
    if (node.type === Comment) continue
    if (node.type === Text) {
      if (typeof node.children === 'string' && node.children.trim().length > 0) return true
      continue
    }
    if (node.type === Fragment) {
      if (Array.isArray(node.children) && hasNonEmptyVNode(node.children)) return true
      continue
    }
    if (Array.isArray(node.children)) {
      if (hasNonEmptyVNode(node.children)) return true
      continue
    }
    return true
  }
  return false
}

function hasRenderableActions(row: PaymentOrder): boolean {
  if (!slots.actions) return false
  const rendered = slots.actions({ row })
  return Array.isArray(rendered) && hasNonEmptyVNode(rendered)
}

async function copyOrderNo(order: PaymentOrder) {
  const text = order.out_trade_no
  if (!text) return
  let success = false
  if (getActivePinia()) {
    const { copyToClipboard } = useClipboard()
    success = await copyToClipboard(text)
  } else if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text)
      success = true
    } catch {
      success = false
    }
  }
  if (success) {
    copiedOrderId.value = order.id
    if (copiedTimer) clearTimeout(copiedTimer)
    copiedTimer = setTimeout(() => {
      copiedOrderId.value = null
    }, 1500)
  }
}
</script>

<template>
  <div data-testid="mobile-orders-list" class="w-full min-w-0 space-y-3 overflow-x-hidden">
    <div v-if="loading" data-testid="mobile-orders-loading" class="space-y-3">
      <div
        v-for="idx in 3"
        :key="idx"
        class="w-full min-w-0 animate-pulse rounded-xl border border-gray-200 bg-white p-3.5 shadow-sm dark:border-dark-700 dark:bg-dark-800"
      >
        <div class="flex items-center justify-between gap-2">
          <div class="h-4 w-28 rounded bg-gray-200 dark:bg-dark-700" />
          <div class="h-5 w-16 rounded-full bg-gray-200 dark:bg-dark-700" />
        </div>
        <div class="mt-3 h-14 w-full rounded-lg bg-gray-200 dark:bg-dark-700" />
        <div class="mt-3 flex items-center justify-between gap-2">
          <div class="h-4 w-32 rounded bg-gray-200 dark:bg-dark-700" />
          <div class="h-4 w-24 rounded bg-gray-200 dark:bg-dark-700" />
        </div>
      </div>
    </div>

    <div
      v-else-if="orders.length === 0"
      data-testid="mobile-orders-empty"
      class="w-full min-w-0 rounded-xl border border-gray-200 bg-white p-6 shadow-sm dark:border-dark-700 dark:bg-dark-800"
    >
      <EmptyState :title="t('common.noData')" />
    </div>

    <article
      v-for="row in orders"
      v-else
      :key="row.id"
      data-testid="mobile-order-card"
      class="w-full min-w-0 overflow-x-hidden rounded-xl border border-gray-200 bg-white p-3.5 shadow-sm dark:border-dark-700 dark:bg-dark-800"
    >
      <!-- Top Bar -->
      <header class="flex min-w-0 items-center justify-between gap-2">
        <div class="flex min-w-0 flex-1 items-center gap-2">
          <span class="shrink-0 font-mono text-xs font-semibold text-gray-500 dark:text-gray-400">
            #{{ row.id }}
          </span>
          <span class="min-w-0 truncate rounded-md bg-gray-100 px-2 py-0.5 text-[11px] font-medium text-gray-700 dark:bg-dark-700 dark:text-gray-200">
            {{ paymentMethodLabel(t, row.payment_type) }}
          </span>
        </div>
        <OrderStatusBadge class="shrink-0" :status="row.status" />
      </header>

      <!-- User Info (admin view) -->
      <div
        v-if="showUser"
        data-testid="mobile-order-user"
        class="mt-2 flex min-w-0 items-center gap-1.5 text-xs text-gray-600 dark:text-gray-300"
      >
        <Icon name="user" size="xs" class="shrink-0 text-gray-400" />
        <span class="min-w-0 truncate font-medium text-gray-900 dark:text-white">
          {{ row.user_email || row.user_name || '#' + row.user_id }}
        </span>
        <span v-if="row.user_notes" class="shrink-0 text-gray-400 dark:text-gray-500">
          ({{ row.user_notes }})
        </span>
      </div>

      <!-- Amount Highlight Box -->
      <div class="mt-2.5 flex min-w-0 flex-wrap items-baseline justify-between gap-x-3 gap-y-1.5 rounded-lg bg-gray-50 px-3 py-2.5 dark:bg-dark-900/60">
        <div class="min-w-0">
          <p v-if="row.crypto_quote" class="break-all text-sm font-semibold tabular-nums">{{ row.crypto_quote.amount }} {{ row.crypto_quote.asset }}</p>
          <div class="flex flex-wrap items-baseline gap-1.5">
            <span class="font-mono text-lg font-bold tabular-nums text-gray-900 dark:text-white">
              {{ paymentAmountSymbol(row) }}{{ row.pay_amount.toFixed(2) }}
            </span>
            <span
              v-if="row.fee_rate > 0"
              class="text-[11px] text-gray-500 dark:text-gray-400"
              :title="t('payment.orders.fee') + ': ' + row.fee_rate + '%'"
            >
              ({{ t('payment.orders.fee') }} {{ row.fee_rate }}%)
            </span>
          </div>
        </div>

        <div
          v-if="row.amount !== row.pay_amount || (row.bonus_amount ?? 0) > 0"
          class="flex min-w-0 flex-wrap items-center justify-end gap-1.5 text-xs text-gray-600 dark:text-gray-300"
        >
          <span class="tabular-nums">
            {{ t('payment.orders.creditedAmount') }}:
            <span class="font-semibold text-gray-900 dark:text-white">
              {{ creditedAmountSymbol }}{{ row.amount.toFixed(2) }}
            </span>
          </span>
          <span
            v-if="(row.bonus_amount ?? 0) > 0"
            class="inline-flex items-center rounded-md bg-amber-50 px-1.5 py-0.5 text-[11px] font-medium text-amber-700 dark:bg-amber-900/30 dark:text-amber-300"
          >
            {{ t('payment.orders.bonusIncluded', { amount: creditedAmountSymbol + (row.bonus_amount ?? 0).toFixed(2) }) }}
          </span>
        </div>
      </div>

      <!-- Metadata Row -->
      <div class="mt-2.5 flex min-w-0 items-center justify-between gap-2 text-xs">
        <button
          type="button"
          data-testid="mobile-order-copy-no"
          :title="copiedOrderId === row.id ? t('common.copied') : t('common.copy')"
          :class="[
            'inline-flex min-h-[32px] min-w-0 max-w-[62%] items-center gap-1.5 rounded-md px-1.5 py-1 text-left transition-colors',
            copiedOrderId === row.id
              ? 'bg-emerald-50 text-emerald-700 dark:bg-emerald-900/25 dark:text-emerald-300'
              : 'text-gray-600 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700'
          ]"
          @click="copyOrderNo(row)"
        >
          <span class="min-w-0 truncate font-mono">{{ row.out_trade_no }}</span>
          <Icon
            :name="copiedOrderId === row.id ? 'check' : 'copy'"
            size="xs"
            class="shrink-0"
            :class="copiedOrderId === row.id ? 'text-emerald-600 dark:text-emerald-300' : 'text-gray-400'"
          />
        </button>

        <span class="shrink-0 text-[11px] tabular-nums text-gray-500 dark:text-gray-400">
          {{ formatDate(row.created_at) }}
        </span>
      </div>

      <!-- Conditional Actions Footer -->
      <div
        v-if="hasRenderableActions(row)"
        data-testid="mobile-order-actions"
        class="mt-2.5 flex flex-wrap items-center justify-end gap-2 border-t border-gray-100 pt-2.5 dark:border-dark-700 [&_button]:min-h-[36px] [&_button]:px-3"
      >
        <slot name="actions" :row="row" />
      </div>
    </article>
  </div>
</template>
