<template>
  <section ref="details" class="card scroll-mt-20 p-4 sm:p-6" data-testid="crypto-checkout">
    <div class="flex flex-col gap-5 md:flex-row md:items-center md:gap-8">
      <div v-if="!quote.receiver_id" class="flex shrink-0 flex-col items-center gap-2">
        <div class="max-w-full rounded-xl border border-gray-200 bg-white p-2">
          <slot />
        </div>
        <p class="text-xs text-gray-500 dark:text-gray-400">
          {{ quote.address ? t('payment.crypto.scanAddress') : t('payment.crypto.scanBinance') }}
        </p>
      </div>
      <div class="min-w-0 flex-1 space-y-4">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <h2 class="text-sm font-medium text-gray-600 dark:text-gray-300">{{ t('payment.crypto.payExactly') }}</h2>
          <span class="rounded-md bg-primary-50 px-2.5 py-1 text-sm font-semibold text-primary-800 dark:bg-primary-950 dark:text-primary-200">
            {{ quote.network }}
          </span>
        </div>
        <div>
          <div class="flex items-center gap-2">
            <strong class="break-all text-2xl tabular-nums text-gray-900 dark:text-white">{{ quote.amount }} {{ quote.asset }}</strong>
            <button v-if="quote.address || quote.receiver_id" type="button" class="btn btn-secondary btn-sm shrink-0" :aria-label="t('payment.crypto.copyAmount')" @click="copyToClipboard(quote.amount)">
              <Icon name="copy" size="sm" />
            </button>
          </div>
          <p class="mt-1 break-words text-xs leading-5 text-gray-500 dark:text-gray-400">
            {{ fiat }} · {{ quote.rate_source === 'fixed' ? t('payment.crypto.fixed') : 'CoinLore' }}
            · 1 {{ quote.asset }} = {{ quote.rate }} {{ currency }}
          </p>
        </div>
        <div v-if="quote.receiver_id" class="space-y-3">
          <p class="text-sm text-gray-600 dark:text-gray-300">{{ t('payment.crypto.receiver', { platform: quote.network }) }}</p>
          <div class="flex items-center justify-between gap-2 rounded-lg bg-gray-50 p-3 dark:bg-dark-800">
            <code class="min-w-0 select-all break-all text-lg font-semibold tabular-nums text-gray-900 dark:text-white">{{ quote.receiver_id }}</code>
            <button type="button" class="btn btn-secondary btn-sm shrink-0" :aria-label="t('payment.crypto.copyUID')" @click="copyToClipboard(quote.receiver_id)">
              <Icon name="copy" size="sm" />
            </button>
          </div>
          <p class="rounded-lg bg-amber-50 px-3 py-2 text-sm leading-6 text-amber-900 dark:bg-amber-950/40 dark:text-amber-200">
            {{ t('payment.crypto.exchangeWarning', { platform: quote.network, asset: quote.asset }) }}
          </p>
        </div>
        <div v-else-if="quote.address" class="space-y-1">
          <p class="text-sm text-gray-600 dark:text-gray-300">{{ t('payment.crypto.address') }}</p>
          <div class="flex items-center gap-2 rounded-lg bg-gray-50 p-3 dark:bg-dark-800">
            <code class="min-w-0 flex-1 select-all break-all text-sm text-gray-900 dark:text-white">{{ quote.address }}</code>
            <button type="button" class="btn btn-secondary btn-sm shrink-0" :aria-label="t('payment.crypto.copyAddress')" @click="copyToClipboard(quote.address)">
              <Icon name="copy" size="sm" />
            </button>
          </div>
        </div>
        <p v-if="quote.address" class="rounded-lg bg-amber-50 px-3 py-2 text-sm leading-6 text-amber-900 dark:bg-amber-950/40 dark:text-amber-200">
          {{ t('payment.crypto.networkWarning', { asset: quote.asset, network: quote.network }) }}
        </p>
        <a v-if="payUrl" :href="payUrl" target="_blank" rel="noopener noreferrer" class="btn w-full justify-center" :class="quote.address ? 'btn-secondary' : 'btn-primary'">
          {{ quote.address ? t('payment.crypto.gateway') : t('payment.crypto.openBinance') }}
        </a>
        <p class="break-all text-xs text-gray-500 dark:text-gray-400">{{ t('payment.orders.orderNo') }} · {{ orderNo }}</p>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import { useClipboard } from '@/common/composables/useClipboard'
import type { CryptoQuote } from '../../paymentContracts'

defineProps<{ quote: CryptoQuote; fiat: string; currency: string; payUrl?: string; orderNo: string }>()
const details = ref<HTMLElement | null>(null)
onMounted(() => details.value?.scrollIntoView?.({ block: 'start', behavior: 'instant' }))
const { t } = useI18n()
const { copyToClipboard } = useClipboard()
</script>
