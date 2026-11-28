export interface AdminPaymentConfig {
  enabled: boolean
  min_amount: number
  max_amount: number
  daily_limit: number
  order_timeout_minutes: number
  max_pending_orders: number
  enabled_payment_types: string[]
  balance_disabled: boolean
  balance_recharge_multiplier: number
  subscription_usd_to_cny_rate: number
  recharge_fee_rate: number
  load_balance_strategy: string
  product_name_prefix: string
  product_name_suffix: string
  help_image_url: string
  help_text: string
}

export interface UpdatePaymentConfigRequest {
  enabled?: boolean
  min_amount?: number
  max_amount?: number
  daily_limit?: number
  order_timeout_minutes?: number
  max_pending_orders?: number
  enabled_payment_types?: string[]
  balance_disabled?: boolean
  balance_recharge_multiplier?: number
  subscription_usd_to_cny_rate?: number
  recharge_fee_rate?: number
  load_balance_strategy?: string
  product_name_prefix?: string
  product_name_suffix?: string
  help_image_url?: string
  help_text?: string
}

export interface AdminPaymentOrderQuery {
  page?: number
  page_size?: number
  status?: string
  payment_type?: string
  user_id?: number
  keyword?: string
  start_date?: string
  end_date?: string
  order_type?: string
}

export interface AdminRefundRequest {
  amount: number
  reason: string
  deduct_balance?: boolean
  force?: boolean
}

export interface RefundResult {
  success: boolean
  warning?: string
  require_force?: boolean
  balance_deducted?: number
  subscription_days_deducted?: number
}

export interface CommerceStatusBucket {
  status: string
  count: number
  ratio: number
}

export interface CommerceOrderTypeStat {
  order_type: string
  created_count: number
  completed_count: number
  completion_rate: number
  paid_amount_by_currency: Record<string, number>
  credited_usd: number
  bonus_usd: number
}

export interface CommerceMethodStat {
  type: string
  created_count: number
  completed_count: number
  completion_rate: number
  paid_amount_by_currency: Record<string, number>
}

export interface CommerceDailyOrderStat {
  date: string
  created_count: number
  completed_count: number
  uncompleted_count: number
  completion_rate: number
  paid_amount_by_currency: Record<string, number>
  credited_usd: number
}

export interface CommerceTopUser {
  user_id: number
  email: string
  amount: number
  order_count: number
}

export interface CommerceOrderStats {
  total_created: number
  today_created: number
  completed_count: number
  today_completed_count: number
  paid_count: number
  processing_count: number
  pending_in_window: number
  current_pending_orders: number
  current_refund_requested: number
  expired_count: number
  cancelled_count: number
  failed_count: number
  refunded_count: number
  completion_rate: number
  paid_rate: number
  refund_rate: number
  today_paid_amount_by_currency: Record<string, number>
  total_paid_amount_by_currency: Record<string, number>
  avg_paid_amount_by_currency: Record<string, number>
  refunded_amount_by_currency: Record<string, number>
  today_credited_usd: number
  total_credited_usd: number
  total_bonus_usd: number
  status_breakdown: CommerceStatusBucket[]
  order_types: CommerceOrderTypeStat[]
  payment_methods: CommerceMethodStat[]
  daily_series: CommerceDailyOrderStat[]
  top_users_by_currency: Record<string, CommerceTopUser[]>
}

export interface CommerceRedeemTypeStat {
  type: string
  total_codes: number
  used_codes: number
  unused_codes: number
  expired_codes: number
  redemption_rate: number
  period_redemptions: number
  period_value: number
  total_redeemed_value: number
}

export interface CommerceDailyRedeemStat {
  date: string
  redemptions: number
  balance_usd: number
  subscription_count: number
  concurrency_count: number
  invitation_count: number
}

export interface CommerceRecentRedemption {
  code_masked: string
  type: string
  value: number
  validity_days?: number
  user_id: number
  user_email: string
  used_at: string
}

export interface CommerceRedeemStats {
  total_codes: number
  used_codes: number
  unused_codes: number
  expired_codes: number
  disabled_codes: number
  pool_redemption_rate: number
  today_redemptions: number
  today_balance_usd: number
  period_redemptions: number
  period_balance_usd: number
  period_unique_users: number
  period_generated_codes: number
  by_type: CommerceRedeemTypeStat[]
  daily_series: CommerceDailyRedeemStat[]
  recent_redemptions: CommerceRecentRedemption[]
}

export interface CommercePromoStats {
  total_codes: number
  active_codes: number
  total_usages: number
  period_usages: number
  period_bonus_usd: number
}

export interface CommerceAdminAdjustmentStats {
  today_count: number
  today_balance_usd: number
  period_count: number
  period_balance_usd: number
}

export interface CommerceOverview {
  days: number
  orders: CommerceOrderStats
  redeem_codes: CommerceRedeemStats
  promo_codes: CommercePromoStats
  admin_adjustments: CommerceAdminAdjustmentStats
}
