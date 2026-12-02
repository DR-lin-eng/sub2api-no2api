/**
 * User Subscription API
 * API for regular users to view their own subscriptions and progress
 */

import { apiClient } from '@/core/networks/client'
import type { UserSubscription, SubscriptionProgress } from '@/types'

/**
 * Subscription summary for user dashboard
 */
export interface SubscriptionSummary {
  active_count: number
  subscriptions: Array<{
    id: number
    group_name: string
    status: string
    daily_progress: number | null
    weekly_progress: number | null
    monthly_progress: number | null
    expires_at: string | null
    days_remaining: number | null
  }>
}

/**
 * Get list of current user's subscriptions
 */
export async function getMySubscriptions(): Promise<UserSubscription[]> {
  const response = await apiClient.get<UserSubscription[]>('/subscriptions')
  return response.data
}

/**
 * Get current user's active subscriptions
 */
export async function getActiveSubscriptions(): Promise<UserSubscription[]> {
  const response = await apiClient.get<UserSubscription[]>('/subscriptions/active')
  return response.data
}

export interface SubscriptionWindowProgress {
  limit_usd: number
  used_usd: number
  remaining_usd: number
  percentage: number
  window_start: string
  resets_at: string
  resets_in_seconds: number
}

export interface SubscriptionProgressDetail {
  id: number
  group_name: string
  expires_at: string | null
  expires_in_days: number
  daily?: SubscriptionWindowProgress | null
  weekly?: SubscriptionWindowProgress | null
  monthly?: SubscriptionWindowProgress | null
}

export interface SubscriptionProgressInfo {
  subscription: UserSubscription
  progress: SubscriptionProgressDetail | null
}

/**
 * Get progress for all user's active subscriptions
 */
export async function getSubscriptionsProgress(): Promise<SubscriptionProgress[]> {
  const response = await apiClient.get<SubscriptionProgress[]>('/subscriptions/progress')
  return response.data
}

/**
 * Get active subscriptions paired with backend-computed progress & reset timestamps
 */
export async function getSubscriptionsProgressInfo(): Promise<SubscriptionProgressInfo[]> {
  const response = await apiClient.get<SubscriptionProgressInfo[]>('/subscriptions/progress')
  return response.data
}

/**
 * Get subscription summary for dashboard display
 */
export async function getSubscriptionSummary(): Promise<SubscriptionSummary> {
  const response = await apiClient.get<SubscriptionSummary>('/subscriptions/summary')
  return response.data
}

/**
 * Get progress for a specific subscription
 */
export async function getSubscriptionProgress(
  subscriptionId: number
): Promise<SubscriptionProgress> {
  const response = await apiClient.get<SubscriptionProgress>(
    `/subscriptions/${subscriptionId}/progress`
  )
  return response.data
}

export default {
  getMySubscriptions,
  getActiveSubscriptions,
  getSubscriptionsProgress,
  getSubscriptionsProgressInfo,
  getSubscriptionSummary,
  getSubscriptionProgress
}
