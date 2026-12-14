import { apiClient } from '@/core/networks/client'
import type { NotificationConfig, NotificationInput, NotificationProvider } from '../dtos/notificationDtos'

const path = '/admin/settings/notifications'

export async function getNotifications(): Promise<NotificationConfig> {
  return (await apiClient.get<NotificationConfig>(path)).data
}

export async function updateNotifications(input: NotificationInput): Promise<NotificationConfig> {
  return (await apiClient.put<NotificationConfig>(path, input)).data
}

export async function testNotification(provider: NotificationProvider, secret: string, language: string) {
  await apiClient.post(`${path}/test`, { provider, secret, language }, { timeout: 45000 })
}
