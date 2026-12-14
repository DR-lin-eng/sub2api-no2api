export const notificationProviders = ['email', 'bark', 'serverchan', 'pushplus'] as const
export type NotificationProvider = (typeof notificationProviders)[number]

export interface NotificationPolicy {
  enabled: boolean
  channel_ids: number[]
  status_enabled: boolean
  recovery_enabled: boolean
  degraded_enabled: boolean
  balance_enabled: boolean
  cooldown_minutes: number
  hourly_enabled: boolean
  report_minute: number
  language: 'zh' | 'en'
}

export interface NotificationConfig extends NotificationPolicy {
  timezone: string
  channels: { id: number; name: string; active: boolean }[]
  targets: Record<NotificationProvider, {
    enabled: boolean
    configured: boolean
    last?: { attempt: number; success: boolean; retry_at: number }
  }>
}

export interface NotificationInput extends NotificationPolicy {
  targets: Record<NotificationProvider, { enabled: boolean; secret: string; clear: boolean }>
}
