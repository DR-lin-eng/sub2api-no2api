import { onMounted, onUnmounted } from 'vue'

interface RiskControlPollingOptions {
  loadInitial: () => void | Promise<void>
  refreshStatus: (silent: boolean) => void | Promise<void>
  intervalMs?: number
}

export function useRiskControlPolling({
  loadInitial,
  refreshStatus,
  intervalMs = 15_000,
}: RiskControlPollingOptions): void {
  let statusTimer: number | null = null
  let inFlight = false
  let disposed = false

  const clearTimer = () => {
    if (statusTimer !== null) {
      window.clearInterval(statusTimer)
      statusTimer = null
    }
  }

  const runRefresh = () => {
    if (disposed || inFlight) return
    inFlight = true
    Promise.resolve()
      .then(() => refreshStatus(true))
      .catch(() => {})
      .finally(() => {
        inFlight = false
      })
  }

  const startTimer = () => {
    if (disposed || statusTimer !== null) return
    statusTimer = window.setInterval(() => {
      runRefresh()
    }, intervalMs)
  }

  const handleVisibilityChange = () => {
    if (disposed) return
    if (document.hidden) {
      clearTimer()
      return
    }
    runRefresh()
    startTimer()
  }

  onMounted(() => {
    void loadInitial()
    if (!document.hidden) {
      startTimer()
    }
    document.addEventListener('visibilitychange', handleVisibilityChange)
  })

  onUnmounted(() => {
    disposed = true
    clearTimer()
    document.removeEventListener('visibilitychange', handleVisibilityChange)
  })
}
