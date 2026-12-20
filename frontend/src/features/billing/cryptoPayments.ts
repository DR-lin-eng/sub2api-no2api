import type { CryptoQuote, MethodLimit } from './paymentContracts'

const stablecoinNetworks: Record<string, string> = {
  trc20: 'TRC20', erc20: 'ERC20', bep20: 'BEP20', polygon: 'Polygon',
  solana: 'Solana', arbitrum: 'Arbitrum', aptos: 'Aptos', xlayer: 'X Layer',
}

export const bepTradeTypes = [
  ...['usdt', 'usdc'].flatMap(coin => Object.entries(stablecoinNetworks).map(([key, network]) => ({
    value: `${coin}.${key}`,
    label: `${coin.toUpperCase()} · ${network}`,
  }))),
  { value: 'usdt.plasma', label: 'USDT · Plasma' },
  { value: 'usdt.ton', label: 'USDT · TON' },
  { value: 'usdc.base', label: 'USDC · Base' },
  { value: 'tron.trx', label: 'TRX · TRON' },
  { value: 'ethereum.eth', label: 'ETH · Ethereum' },
  { value: 'bsc.bnb', label: 'BNB · BSC' },
]

export const cryptoMethods = [
  { value: 'binancepay', label: 'Binance Pay' },
  { value: 'crypto_binance_usdt', label: 'USDT · Binance' },
  { value: 'crypto_binance_usdc', label: 'USDC · Binance' },
  { value: 'crypto_okx_usdt', label: 'USDT · OKX' },
  { value: 'crypto_okx_usdc', label: 'USDC · OKX' },
  ...bepTradeTypes.map(({ value, label }) => ({ value: 'crypto_' + value.replace('.', '_'), label })),
]

export function cryptoMethodLabel(method: string): string | undefined {
  return cryptoMethods.find(option => option.value === method)?.label
}

export function isCryptoProvider(key: string): boolean {
  return ['bepusdt', 'binancepay', 'crypto', 'binance', 'okx'].includes(key)
}

export function isExchangeMethod(method: string): boolean {
  return /^crypto_(binance|okx)_(usdt|usdc)$/.test(method)
}

export function cryptoProviderMethod(key: string, tradeType?: string, asset = 'USDT'): string {
  if (key === 'binance' || key === 'okx') {
    const method = `crypto_${key}_${asset.toLowerCase()}`
    return isExchangeMethod(method) ? method : ''
  }
  if (key === 'binancepay') return 'binancepay'
  if (key === 'crypto') return 'crypto_usdt_trc20'
  if (key !== 'bepusdt') return ''
  const trade = bepTradeTypes.find(option => option.value === (tradeType || 'usdt.trc20'))
  return trade ? 'crypto_' + trade.value.replace('.', '_') : ''
}

export function cryptoConfigError(config: Record<string, string>): string | undefined {
  const { fixedRate, feeRate } = config
  if (config.uid !== undefined && !/^[1-9]\d{0,31}$/.test(config.uid)) return 'admin.settings.payment.invalidExchangeUID'
  if (fixedRate && (!/^\d{1,16}(\.\d{1,12})?$/.test(fixedRate) || Number(fixedRate) <= 0)) {
    return 'admin.settings.payment.invalidFixedRate'
  }
  if (feeRate && (!/^\d{1,3}(\.\d{1,2})?$/.test(feeRate) || Number(feeRate) > 100)) {
    return 'admin.settings.payment.invalidFeeRate'
  }
}

export function checkoutFeeRate(method: MethodLimit | undefined, globalFee: number): number {
  return method?.crypto?.fee_rate ?? globalFee
}

export function validCryptoCheckout(method: string, quote: CryptoQuote | undefined, qr: string, url: string): boolean {
  if (!quote || !cryptoMethodLabel(method) || !/^\d+(\.\d+)?$/.test(quote.amount) || !(Number(quote.amount) > 0)) return false
  if (!/^\d+(\.\d+)?$/.test(quote.rate) || !(Number(quote.rate) > 0)) return false
  if (isExchangeMethod(method)) {
    return cryptoMethodLabel(method) === `${quote.asset} · ${quote.network}` &&
      /^[1-9]\d{0,31}$/.test(quote.receiver_id || '') && !quote.address && !qr && !url
  }
  if (quote.receiver_id) return false
  if (method === 'binancepay') {
    return quote.asset === 'USDT' && quote.network === 'Binance Pay' && !quote.address &&
      [qr, url].every(value => /^https:\/\/(pay|app|www)\.binance\.com\//i.test(value))
  }
  return cryptoMethodLabel(method) === `${quote.asset} · ${quote.network}` &&
    Boolean(qr && qr === quote.address) && (!url || url.startsWith('https://'))
}
