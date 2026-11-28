import { apiClient } from '@/core/networks/client'
import type { Account, PaginatedResponse } from '@/types'
import type { CodexTurnStateObservability } from '@/features/admin-settings/data/dtos/adminSettingsDtos'

const STATE_POOL_PAGE_SIZE = 1000
const STATE_POOL_MAX_PAGES = 50

/**
 * Read-only runtime diagnostics for the current process. The response is
 * deliberately redacted by the backend and never contains opaque state data.
 */
export async function getStateDiagnostics(): Promise<CodexTurnStateObservability> {
  const { data } = await apiClient.get<CodexTurnStateObservability>('/admin/state-diagnostics')
  return data
}

/**
 * The state observer is account-scoped, so the page needs the complete
 * OpenAI OAuth pool to compute accurate summary counts and show unobserved
 * accounts. Because `/admin/accounts` caps `page_size` at 1000, this walks
 * all pages sequentially and deduplicates by account ID.
 */
export async function listStatePoolAccounts(signal?: AbortSignal): Promise<Account[]> {
  const byId = new Map<number, Account>()
  let page = 1
  let totalPages = 1

  while (page <= totalPages && page <= STATE_POOL_MAX_PAGES) {
    const { data } = await apiClient.get<PaginatedResponse<Account>>('/admin/accounts', {
      params: {
        page,
        page_size: STATE_POOL_PAGE_SIZE,
        platform: 'openai',
        type: 'oauth',
        sort_by: 'name',
        sort_order: 'asc',
        lite: '1',
      },
      signal,
    })

    const items = data.items ?? []
    for (const account of items) {
      byId.set(account.id, account)
    }

    const declaredPages =
      typeof data.pages === 'number' && data.pages > 0
        ? data.pages
        : typeof data.total === 'number' && data.total > 0
          ? Math.ceil(data.total / STATE_POOL_PAGE_SIZE)
          : 1
    totalPages = declaredPages

    if (items.length === 0 || page >= totalPages) {
      break
    }
    page += 1
  }

  return [...byId.values()]
}
