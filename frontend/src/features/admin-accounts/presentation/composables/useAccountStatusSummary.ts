import { ref, toRaw } from 'vue'
import * as accountQueries from '@/features/admin-accounts/data/datasources/adminAccountQueries'
import type { AccountStatusSummary, AccountStatusSummaryFilters } from '@/features/admin-accounts/data/datasources/adminAccountQueries'

export interface UseAccountStatusSummaryOptions {
  getParams: () => Record<string, unknown>
}

export function useAccountStatusSummary(options: UseAccountStatusSummaryOptions) {
  const summary = ref<AccountStatusSummary | null>(null)
  const loading = ref(false)
  let requestSeq = 0

  const buildSummaryFilters = (): AccountStatusSummaryFilters => {
    const raw = toRaw(options.getParams())
    const filters: AccountStatusSummaryFilters = {}
    if (typeof raw.platform === 'string' && raw.platform) filters.platform = raw.platform
    if (typeof raw.type === 'string' && raw.type) filters.type = raw.type
    if (typeof raw.oauth_quota === 'string' && raw.oauth_quota) filters.oauth_quota = raw.oauth_quota
    if (typeof raw.plan_type === 'string' && raw.plan_type) filters.plan_type = raw.plan_type
    if (raw.excel_bps === 'enabled' || raw.excel_bps === 'disabled') filters.excel_bps = raw.excel_bps
    if (typeof raw.group === 'string' && raw.group) filters.group = raw.group
    if (typeof raw.search === 'string' && raw.search.trim()) filters.search = raw.search.trim()
    if (typeof raw.privacy_mode === 'string' && raw.privacy_mode) filters.privacy_mode = raw.privacy_mode
    return filters
  }

  const refreshStatusSummary = async () => {
    const seq = ++requestSeq
    loading.value = true
    try {
      const data = await accountQueries.getStatusSummary(buildSummaryFilters())
      if (seq !== requestSeq) return
      summary.value = data
    } catch (error) {
      if (seq !== requestSeq) return
      console.error('Failed to load account status summary:', error)
    } finally {
      if (seq === requestSeq) {
        loading.value = false
      }
    }
  }

  return {
    statusSummary: summary,
    statusSummaryLoading: loading,
    refreshStatusSummary
  }
}
