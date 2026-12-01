/**
 * Admin Affiliate API endpoints
 * Manage per-user affiliate (邀请返利) configurations:
 * exclusive invite codes (overrides aff_code) and exclusive rebate rates.
 */

import { apiClient } from '@/core/networks/client'
import type { PaginatedResponse } from '@/types'

export interface AffiliateAdminEntry {
  user_id: number
  email: string
  username: string
  aff_code: string
  aff_code_custom: boolean
  aff_rebate_rate_percent?: number | null
  aff_count: number
}

export interface ListAffiliateUsersParams {
  page?: number
  page_size?: number
  search?: string
}

export interface ListAffiliateRecordsParams {
  page?: number
  page_size?: number
  search?: string
  start_at?: string
  end_at?: string
  sort_by?: string
  sort_order?: 'asc' | 'desc'
  timezone?: string
}

export interface AffiliateInviteRecord {
  inviter_id: number
  inviter_email: string
  inviter_username: string
  invitee_id: number
  invitee_email: string
  invitee_username: string
  aff_code: string
  total_rebate: number
  created_at: string
}

export interface AffiliateRebateRecord {
  order_id: number
  out_trade_no: string
  inviter_id: number
  inviter_email: string
  inviter_username: string
  invitee_id: number
  invitee_email: string
  invitee_username: string
  order_amount: number
  pay_amount: number
  rebate_amount: number
  payment_type: string
  order_status: string
  created_at: string
}

export type AffiliateTransferAction = 'transfer' | 'withdraw'

export interface AffiliateTransferRecord {
  ledger_id: number
  /** Older backends omit it; treat a missing value as transfer. */
  action?: AffiliateTransferAction
  user_id: number
  user_email: string
  username: string
  amount: number
  balance_after?: number | null
  available_quota_after?: number | null
  frozen_quota_after?: number | null
  history_quota_after?: number | null
  snapshot_available: boolean
  created_at: string
}

export interface AffiliateUserOverview {
  user_id: number
  email: string
  username: string
  aff_code: string
  rebate_rate_percent: number
  invited_count: number
  rebated_invitee_count: number
  available_quota: number
  debt?: number
  history_quota: number
}

export interface UpdateAffiliateUserRequest {
  aff_code?: string
  aff_rebate_rate_percent?: number | null
  /** Set true to explicitly clear the per-user rate (sets it to NULL). */
  clear_rebate_rate?: boolean
}

export interface BatchSetRateRequest {
  user_ids: number[]
  aff_rebate_rate_percent?: number | null
  /** Set true to clear rates instead of setting. */
  clear?: boolean
}

export interface SimpleUser {
  id: number
  email: string
  username: string
}

export interface AffiliateSettings {
  affiliate_enabled: boolean
  affiliate_admin_recharge_enabled: boolean
  affiliate_rebate_rate: number
  affiliate_rebate_freeze_hours: number
  affiliate_rebate_duration_days: number
  affiliate_rebate_per_invitee_cap: number
}

export interface UpdateAffiliateSettingsRequest {
  affiliate_admin_recharge_enabled?: boolean
  affiliate_rebate_rate?: number
  affiliate_rebate_freeze_hours?: number
  affiliate_rebate_duration_days?: number
  affiliate_rebate_per_invitee_cap?: number
}

export interface AffiliateDashboardSummary {
  total_invites: number
  total_active_inviters: number
  total_rebated_invitees: number
  rebate_conversion_rate: number
  total_history_quota: number
  total_available_quota: number
  total_frozen_quota: number
  total_transferred_amount: number
  total_refunded_amount: number
  total_debt: number
  transfer_rate: number
  custom_users_count: number
  period_invites: number
  today_invites: number
  period_rebate_amount: number
  today_rebate_amount: number
  period_rebate_count: number
  period_transfer_amount: number
  period_transfer_count: number
  period_refunded_amount: number
  period_refunded_count: number
  period_order_amount: number
}

export interface AffiliateDashboardDailyPoint {
  date: string
  invite_count: number
  rebate_amount: number
  rebate_count: number
  transfer_amount: number
  transfer_count: number
  refund_amount: number
}

export interface AffiliateDashboardTopInviter {
  user_id: number
  email: string
  username: string
  aff_code: string
  aff_code_custom: boolean
  effective_rebate_rate: number
  custom_rebate_rate?: number | null
  invited_count: number
  rebated_invitee_count: number
  period_invites: number
  period_rebate_amount: number
  history_quota: number
  available_quota: number
  frozen_quota: number
  debt: number
}

export interface AffiliateDashboard {
  days: number
  timezone: string
  global_rebate_rate: number
  summary: AffiliateDashboardSummary
  daily_series: AffiliateDashboardDailyPoint[]
  top_inviters_by_rebate: AffiliateDashboardTopInviter[]
  top_inviters_by_invites: AffiliateDashboardTopInviter[]
}

export interface GetAffiliateDashboardParams {
  days?: number
  timezone?: string
  top_limit?: number
}

export async function getDashboard(
  params: GetAffiliateDashboardParams = {},
): Promise<AffiliateDashboard> {
  const { data } = await apiClient.get<AffiliateDashboard>(
    '/admin/affiliates/dashboard',
    {
      params: {
        days: params.days ?? 30,
        timezone: params.timezone || undefined,
        top_limit: params.top_limit ?? 10,
      },
    },
  )
  return data
}

export async function getSettings(): Promise<AffiliateSettings> {
  const { data } = await apiClient.get<AffiliateSettings>(
    '/admin/affiliates/settings',
  )
  return data
}

export async function updateSettings(
  payload: UpdateAffiliateSettingsRequest,
): Promise<AffiliateSettings> {
  const { data } = await apiClient.put<AffiliateSettings>(
    '/admin/affiliates/settings',
    payload,
  )
  return data
}

export async function listUsers(
  params: ListAffiliateUsersParams = {},
): Promise<PaginatedResponse<AffiliateAdminEntry>> {
  const { data } = await apiClient.get<PaginatedResponse<AffiliateAdminEntry>>(
    '/admin/affiliates/users',
    {
      params: {
        page: params.page ?? 1,
        page_size: params.page_size ?? 20,
        search: params.search ?? '',
      },
    },
  )
  return data
}

export async function lookupUsers(q: string): Promise<SimpleUser[]> {
  const { data } = await apiClient.get<SimpleUser[]>(
    '/admin/affiliates/users/lookup',
    { params: { q } },
  )
  return data
}

export async function updateUserSettings(
  userId: number,
  payload: UpdateAffiliateUserRequest,
): Promise<{ user_id: number }> {
  const { data } = await apiClient.put<{ user_id: number }>(
    `/admin/affiliates/users/${userId}`,
    payload,
  )
  return data
}

export async function clearUserSettings(
  userId: number,
): Promise<{ user_id: number }> {
  const { data } = await apiClient.delete<{ user_id: number }>(
    `/admin/affiliates/users/${userId}`,
  )
  return data
}

export async function batchSetRate(
  payload: BatchSetRateRequest,
): Promise<{ affected: number }> {
  const { data } = await apiClient.post<{ affected: number }>(
    '/admin/affiliates/users/batch-rate',
    payload,
  )
  return data
}

function recordParams(params: ListAffiliateRecordsParams = {}) {
  return {
    page: params.page ?? 1,
    page_size: params.page_size ?? 20,
    search: params.search ?? '',
    start_at: params.start_at || undefined,
    end_at: params.end_at || undefined,
    sort_by: params.sort_by || undefined,
    sort_order: params.sort_order || undefined,
    timezone: params.timezone || undefined,
  }
}

export async function listInviteRecords(
  params: ListAffiliateRecordsParams = {},
): Promise<PaginatedResponse<AffiliateInviteRecord>> {
  const { data } = await apiClient.get<PaginatedResponse<AffiliateInviteRecord>>(
    '/admin/affiliates/invites',
    { params: recordParams(params) },
  )
  return data
}

export async function listRebateRecords(
  params: ListAffiliateRecordsParams = {},
): Promise<PaginatedResponse<AffiliateRebateRecord>> {
  const { data } = await apiClient.get<PaginatedResponse<AffiliateRebateRecord>>(
    '/admin/affiliates/rebates',
    { params: recordParams(params) },
  )
  return data
}

export async function listTransferRecords(
  params: ListAffiliateRecordsParams = {},
): Promise<PaginatedResponse<AffiliateTransferRecord>> {
  const { data } = await apiClient.get<PaginatedResponse<AffiliateTransferRecord>>(
    '/admin/affiliates/transfers',
    { params: recordParams(params) },
  )
  return data
}

export async function getUserOverview(
  userId: number,
): Promise<AffiliateUserOverview> {
  const { data } = await apiClient.get<AffiliateUserOverview>(
    `/admin/affiliates/users/${userId}/overview`,
  )
  return data
}

export interface AffiliateWithdrawResult {
  ledger_id: number
  user_id: number
  amount: number
  available_quota_after: number
  frozen_quota_after: number
  history_quota_after: number
}

/** Registers an offline payout; reuse idempotencyKey when retrying the same submission. */
export async function withdrawUserQuota(
  userId: number,
  amount: number,
  idempotencyKey: string,
): Promise<AffiliateWithdrawResult> {
  const { data } = await apiClient.post<AffiliateWithdrawResult>(
    `/admin/affiliates/users/${userId}/withdraw`,
    { amount },
    { headers: { 'Idempotency-Key': idempotencyKey } },
  )
  return data
}

export const affiliatesAPI = {
  getDashboard,
  getSettings,
  updateSettings,
  listUsers,
  lookupUsers,
  updateUserSettings,
  clearUserSettings,
  batchSetRate,
  listInviteRecords,
  listRebateRecords,
  listTransferRecords,
  getUserOverview,
  withdrawUserQuota,
}

export default affiliatesAPI
