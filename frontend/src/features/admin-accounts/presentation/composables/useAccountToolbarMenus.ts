import { computed, reactive, ref, type Ref } from 'vue'
import { getFloatingPanelPosition } from '@/core/utils/floatingPanel'

export interface UseAccountToolbarMenusOptions {
  showAutoRefreshDropdown: Ref<boolean>
  autoRefreshDropdownRef: Ref<HTMLElement | null>
  closeActionMenu: () => void
  onOpenSyncFromCrs: () => void
  onOpenImportData: () => void
  onOpenExportData: () => void
  onOpenErrorPassthrough: () => void
  onOpenTLSFingerprintProfiles: () => void
  onOpenBulkEditFiltered: () => Promise<void>
}

export function useAccountToolbarMenus(options: UseAccountToolbarMenusOptions) {
  const showViewSettingsPopover = ref(false)
  const viewSettingsDropdownRef = ref<HTMLElement | null>(null)
  const showAccountToolsDropdown = ref(false)
  const accountToolsDropdownRef = ref<HTMLElement | null>(null)
  const accountToolsTriggerRef = ref<HTMLElement | null>(null)

  const accountToolsDropdownPosition = reactive({
    top: null as number | null,
    bottom: null as number | null,
    left: 16,
    width: 320,
    maxHeight: 0
  })

  const accountToolsDropdownStyle = computed(() => ({
    top: accountToolsDropdownPosition.top == null ? 'auto' : `${accountToolsDropdownPosition.top}px`,
    bottom: accountToolsDropdownPosition.bottom == null ? 'auto' : `${accountToolsDropdownPosition.bottom}px`,
    left: `${accountToolsDropdownPosition.left}px`,
    width: `${accountToolsDropdownPosition.width}px`
  }))

  const closeAccountToolsDropdown = () => {
    showAccountToolsDropdown.value = false
  }

  const updateAccountToolsDropdownPosition = () => {
    const trigger = accountToolsTriggerRef.value
    if (!trigger) return
    const position = getFloatingPanelPosition(
      trigger.getBoundingClientRect(),
      document.documentElement.clientWidth || window.innerWidth,
      window.innerHeight
    )
    Object.assign(accountToolsDropdownPosition, position)
  }

  const toggleAccountToolsDropdown = () => {
    const nextVisible = !showAccountToolsDropdown.value
    options.showAutoRefreshDropdown.value = false
    showViewSettingsPopover.value = false
    if (nextVisible) updateAccountToolsDropdownPosition()
    showAccountToolsDropdown.value = nextVisible
  }

  const toggleViewSettingsPopover = () => {
    const nextVisible = !showViewSettingsPopover.value
    options.showAutoRefreshDropdown.value = false
    showAccountToolsDropdown.value = false
    showViewSettingsPopover.value = nextVisible
  }

  const openSyncFromCrs = () => {
    closeAccountToolsDropdown()
    options.onOpenSyncFromCrs()
  }

  const openImportData = () => {
    closeAccountToolsDropdown()
    options.onOpenImportData()
  }

  const openExportDataDialogFromMenu = () => {
    closeAccountToolsDropdown()
    options.onOpenExportData()
  }

  const openErrorPassthrough = () => {
    closeAccountToolsDropdown()
    options.onOpenErrorPassthrough()
  }

  const openTLSFingerprintProfiles = () => {
    closeAccountToolsDropdown()
    options.onOpenTLSFingerprintProfiles()
  }

  const openBulkEditFilteredFromMenu = async () => {
    closeAccountToolsDropdown()
    await options.onOpenBulkEditFiltered()
  }

  const handleScroll = (event: Event) => {
    if (event.target instanceof Element && event.target.closest('.action-menu-content')) return
    options.closeActionMenu()
    if (showAccountToolsDropdown.value) updateAccountToolsDropdownPosition()
  }

  const handleViewportResize = () => {
    if (showAccountToolsDropdown.value) updateAccountToolsDropdownPosition()
  }

  const handleClickOutside = (event: MouseEvent) => {
    const target = event.target as HTMLElement
    if (accountToolsDropdownRef.value && !accountToolsDropdownRef.value.contains(target)) {
      showAccountToolsDropdown.value = false
    }
    if (options.autoRefreshDropdownRef.value && !options.autoRefreshDropdownRef.value.contains(target)) {
      options.showAutoRefreshDropdown.value = false
    }
    if (viewSettingsDropdownRef.value && !viewSettingsDropdownRef.value.contains(target)) {
      showViewSettingsPopover.value = false
    }
  }

  const attachToolbarListeners = () => {
    window.addEventListener('scroll', handleScroll, true)
    window.addEventListener('resize', handleViewportResize)
    document.addEventListener('click', handleClickOutside)
  }

  const detachToolbarListeners = () => {
    window.removeEventListener('scroll', handleScroll, true)
    window.removeEventListener('resize', handleViewportResize)
    document.removeEventListener('click', handleClickOutside)
  }

  return {
    showViewSettingsPopover,
    viewSettingsDropdownRef,
    showAccountToolsDropdown,
    accountToolsDropdownRef,
    accountToolsTriggerRef,
    accountToolsDropdownPosition,
    accountToolsDropdownStyle,
    toggleAccountToolsDropdown,
    toggleViewSettingsPopover,
    openSyncFromCrs,
    openImportData,
    openExportDataDialogFromMenu,
    openErrorPassthrough,
    openTLSFingerprintProfiles,
    openBulkEditFilteredFromMenu,
    attachToolbarListeners,
    detachToolbarListeners
  }
}
