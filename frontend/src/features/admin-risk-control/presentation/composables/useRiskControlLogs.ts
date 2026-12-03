import { onUnmounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  riskControlAPI,
  type ContentModerationLog,
} from '@/features/admin-risk-control/data/datasources/adminRiskControlDatasource'
import { normalizeDateTimeLocal } from '@/features/admin-risk-control/presentation/composables/riskControlFormResolvers'
import { useAppStore } from '@/core/stores/appStore'
import { extractApiErrorMessage } from '@/core/utils/apiError'

export interface RiskControlLogFilters {
  result: string
  group_id: number
  endpoint: string
  search: string
  from: string
  to: string
}

export interface RiskControlPagination {
  page: number
  page_size: number
  total: number
  pages: number
}

function isCanceledRequest(err: unknown): boolean {
  if (!err || typeof err !== 'object') return false
  const candidate = err as { name?: string; code?: string }
  return (
    candidate.name === 'AbortError' ||
    candidate.name === 'CanceledError' ||
    candidate.code === 'ERR_CANCELED'
  )
}

export function useRiskControlLogs() {
  const { t } = useI18n()
  const appStore = useAppStore()

  const logs = ref<ContentModerationLog[]>([])
  const logsLoading = ref(false)
  const unbanningUserID = ref<number | null>(null)

  const pagination = reactive<RiskControlPagination>({
    page: 1,
    page_size: 20,
    total: 0,
    pages: 1,
  })

  const filters = reactive<RiskControlLogFilters>({
    result: '',
    group_id: 0,
    endpoint: '',
    search: '',
    from: '',
    to: '',
  })

  let latestRequestID = 0
  let activeController: AbortController | null = null

  async function loadLogs() {
    const requestID = ++latestRequestID
    if (activeController) {
      activeController.abort()
    }
    const controller = typeof AbortController !== 'undefined' ? new AbortController() : null
    activeController = controller
    logsLoading.value = true

    try {
      const params = {
        page: pagination.page,
        page_size: pagination.page_size,
        result: filters.result || undefined,
        group_id: filters.group_id || undefined,
        endpoint: filters.endpoint || undefined,
        search: filters.search || undefined,
        from: normalizeDateTimeLocal(filters.from),
        to: normalizeDateTimeLocal(filters.to),
      }
      const result = await riskControlAPI.listLogs(
        params,
        controller ? { signal: controller.signal } : undefined,
      )
      if (requestID !== latestRequestID) return
      logs.value = result.items
      pagination.total = result.total
      pagination.page = result.page
      pagination.page_size = result.page_size
      pagination.pages = result.pages
    } catch (err: unknown) {
      if (requestID !== latestRequestID || isCanceledRequest(err)) return
      appStore.showError(extractApiErrorMessage(err, t('admin.riskControl.logsFailed')))
    } finally {
      if (requestID === latestRequestID) {
        logsLoading.value = false
        if (activeController === controller) {
          activeController = null
        }
      }
    }
  }

  function reloadLogsFromFirstPage() {
    pagination.page = 1
    void loadLogs()
  }

  function updateLogFilter(key: keyof RiskControlLogFilters, value: string | number) {
    if (key === 'group_id') {
      filters.group_id = Number(value)
      return
    }
    filters[key] = String(value)
  }

  function onPageChange(page: number) {
    pagination.page = page
    void loadLogs()
  }

  function onPageSizeChange(pageSize: number) {
    pagination.page = 1
    pagination.page_size = pageSize
    void loadLogs()
  }

  async function unbanUser(row: ContentModerationLog) {
    if (!row.user_id || unbanningUserID.value !== null) return
    unbanningUserID.value = row.user_id
    try {
      const result = await riskControlAPI.unbanUser(row.user_id)
      logs.value = logs.value.map((item) => {
        if (item.user_id !== row.user_id) return item
        return { ...item, user_status: result.status }
      })
      appStore.showSuccess(t('admin.riskControl.unbanSuccess'))
    } catch (err: unknown) {
      appStore.showError(extractApiErrorMessage(err, t('admin.riskControl.unbanFailed')))
    } finally {
      unbanningUserID.value = null
    }
  }

  onUnmounted(() => {
    latestRequestID += 1
    if (activeController) {
      activeController.abort()
      activeController = null
    }
  })

  return {
    logs,
    logsLoading,
    unbanningUserID,
    pagination,
    filters,
    loadLogs,
    reloadLogsFromFirstPage,
    updateLogFilter,
    onPageChange,
    onPageSizeChange,
    unbanUser,
  }
}
