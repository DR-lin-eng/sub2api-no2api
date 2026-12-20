import { describe, expect, it } from 'vitest'
import { checkoutFeeRate, cryptoConfigError, cryptoMethodLabel, cryptoMethods, cryptoProviderMethod, validCryptoCheckout } from '../cryptoPayments'
import type { CryptoQuote, MethodLimit, PaymentOrder } from '../paymentContracts'
import { decidePaymentLaunch, restoreCryptoCheckout, readPaymentRecoverySnapshot } from '../presentation/paymentFlowResolver'
import { PROVIDER_CONFIG_FIELDS, PROVIDER_CALLBACK_PATHS } from '../presentation/providerConfigSignals'

const wallet: CryptoQuote = {
  address: 'TVqTEPUPiTxhzaSnD9xXEvarUQooLibkXM', amount: '10.000001', asset: 'USDT',
  network: 'TRC20', rate: '7', rate_source: 'fixed', rate_time: '2026-12-01T11:20:00Z',
}
const method = 'crypto_usdt_trc20'
const order: PaymentOrder = {
  id: 123, user_id: 2, status: 'PENDING', payment_type: method, amount: 70, pay_amount: 70, currency: 'CNY',
  fee_rate: 0, out_trade_no: 'sub2_example', order_type: 'balance', refund_amount: 0, created_at: wallet.rate_time,
  expires_at: '2099-01-01T00:10:00Z', qr_code: wallet.address, crypto_quote: wallet,
}

describe('crypto checkout', () => {
  it('publicly labels only supported settlement pairs and keeps credentials masked', () => {
    expect(cryptoProviderMethod('crypto')).toBe(method)
    expect(cryptoProviderMethod('bepusdt', 'usdt.bep20')).toBe('crypto_usdt_bep20')
    expect(cryptoProviderMethod('bepusdt', 'usdt.fake')).toBe('')
    expect(cryptoMethodLabel('crypto_usdc_base')).toBe('USDC · Base')
    expect(cryptoMethodLabel('crypto_tron_trx')).toBe('TRX · TRON')
    expect(new Set(cryptoMethods.map(x => x.value)).size).toBe(cryptoMethods.length)
    expect(PROVIDER_CONFIG_FIELDS.binancepay.filter(x => x.sensitive).map(x => x.key)).toEqual(['apiKey', 'secretKey'])
    expect(PROVIDER_CONFIG_FIELDS.crypto.find(x => x.key === 'tronGridKey')?.sensitive).toBe(true)
    expect(PROVIDER_CONFIG_FIELDS.bepusdt.find(x => x.key === 'apiToken')?.sensitive).toBe(true)
    expect(PROVIDER_CALLBACK_PATHS.binancepay.notifyUrl).toBe('/api/v1/payment/webhook/binancepay')
    expect(PROVIDER_CALLBACK_PATHS.bepusdt.notifyUrl).toBe('/api/v1/payment/webhook/bepusdt')
  })

  it('distinguishes inherited fees from zero and rejects out of range or exponent prices', () => {
    const config = { crypto: { asset: 'USDT', network: 'TRC20', fee_rate: 0 } } as MethodLimit
    expect(checkoutFeeRate(config, 3)).toBe(0)
    expect(checkoutFeeRate(undefined, 3)).toBe(3)
    expect(cryptoConfigError({ fixedRate: '', feeRate: '0' })).toBeUndefined()
    expect(cryptoConfigError({ fixedRate: '7.2', feeRate: '2.5' })).toBeUndefined()
    for (const fixedRate of ['0', '-2', '1e4', '.1', 'NaN', '0.0000000000001']) {
      expect(cryptoConfigError({ fixedRate })).toContain('invalidFixedRate')
    }
    for (const feeRate of ['100.01', '-2', '0.001', '1e8']) expect(cryptoConfigError({ feeRate })).toContain('invalidFeeRate')
  })

  it('keeps transfer details visible on mobile without trusting a stored address or URL', () => {
    const decision = decidePaymentLaunch({
      ...order, order_id: order.id, pay_url: 'https://gateway.example.com/pay',
    }, { visibleMethod: method, orderType: 'balance', isMobile: true })
    expect(decision.kind).toBe('qr_waiting')
    expect(decision.paymentState.cryptoQuote?.amount).toBe('10.000001')
    expect(JSON.stringify(decision.recovery)).not.toContain(wallet.address)
    expect(decision.recovery.payUrl).toBe('')
    expect(readPaymentRecoverySnapshot(JSON.stringify(decision.recovery))?.orderId).toBe(order.id)
    expect(restoreCryptoCheckout(order, order.id)?.qrCode).toBe(wallet.address)
    expect(restoreCryptoCheckout(order, 42)).toBeNull()
    expect(restoreCryptoCheckout({ ...order, status: 'CANCELLED' }, order.id)).toBeNull()
    expect(restoreCryptoCheckout({ ...order, qr_code: 'different' }, order.id)).toBeNull()
    expect(restoreCryptoCheckout(order, order.id, Date.parse(order.expires_at))).toBeNull()
    expect(validCryptoCheckout(method, { ...wallet, network: 'ERC20' }, wallet.address!, '')).toBe(false)
  })

  it.each(['binance', 'okx'])('resumes a %s internal transfer using only the verified UID', key => {
    const network = key === 'okx' ? 'OKX' : 'Binance'
    const exchange = cryptoProviderMethod(key, undefined, 'USDC')
    const quote = { ...wallet, network, asset: 'USDC', address: undefined, receiver_id: '987654321987654321' }
    expect(validCryptoCheckout(exchange, quote, '', '')).toBe(true)
    expect(validCryptoCheckout(exchange, { ...quote, receiver_id: 'mismatch' }, '', '')).toBe(false)
    expect(validCryptoCheckout(exchange, quote, 'fake QR', '')).toBe(false)
    expect(validCryptoCheckout(exchange, quote, '', 'https://other.example.org')).toBe(false)
    const launch = decidePaymentLaunch(
      { ...order, order_id: order.id, qr_code: undefined, crypto_quote: quote, payment_type: exchange },
      { visibleMethod: exchange, orderType: 'balance', isMobile: true },
    )
    expect(launch.kind).toBe('transfer_waiting')
    expect(JSON.stringify(launch.recovery)).not.toContain(quote.receiver_id)
    const restored = restoreCryptoCheckout({ ...order, crypto_quote: quote, qr_code: undefined, payment_type: exchange }, order.id)
    expect(restored?.cryptoQuote?.receiver_id).toBe('987654321987654321')
    expect(restored?.qrCode).toBe('')
    expect(cryptoConfigError({ uid: '-10' })).toContain('invalidExchangeUID')
    expect(PROVIDER_CONFIG_FIELDS[key].find(field => field.key === 'apiKey')?.sensitive).toBe(true)
    expect(PROVIDER_CONFIG_FIELDS.okx.find(field => field.key === 'passphrase')?.sensitive).toBe(true)
  })

  it('limits Binance checkout to HTTPS links on expected hosts and never accepts a wallet address', () => {
    const checkout = 'https://pay.binance.com/en/checkout/123'
    const quote = { ...wallet, address: undefined, network: 'Binance Pay' }
    expect(validCryptoCheckout('binancepay', quote, checkout, checkout)).toBe(true)
    for (const url of ['javascript:alert(1)', 'https://pay.binance.com.bad.example/', 'http://pay.binance.com/']) {
      expect(validCryptoCheckout('binancepay', quote, checkout, url)).toBe(false)
    }
    expect(validCryptoCheckout('binancepay', wallet, checkout, checkout)).toBe(false)
  })
})
