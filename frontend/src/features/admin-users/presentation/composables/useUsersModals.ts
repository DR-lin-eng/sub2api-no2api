import { ref } from 'vue'
import type { AdminUser } from '@/types'

export function useUsersModals() {
  const showCreateModal = ref(false)
  const showEditModal = ref(false)
  const showBulkEditModal = ref(false)
  const showDeleteDialog = ref(false)
  const showApiKeysModal = ref(false)
  const showAttributesModal = ref(false)
  const showPlatformQuotaModal = ref(false)
  const showAllowedGroupsModal = ref(false)
  const showGroupReplaceModal = ref(false)
  const showBalanceModal = ref(false)
  const showBalanceHistoryModal = ref(false)

  const editingUser = ref<AdminUser | null>(null)
  const deletingUser = ref<AdminUser | null>(null)
  const viewingUser = ref<AdminUser | null>(null)
  const platformQuotaUser = ref<AdminUser | null>(null)
  const allowedGroupsUser = ref<AdminUser | null>(null)
  const groupReplaceUser = ref<AdminUser | null>(null)
  const groupReplaceOldGroup = ref<{ id: number; name: string } | null>(null)
  const balanceUser = ref<AdminUser | null>(null)
  const balanceOperation = ref<'add' | 'subtract'>('add')
  const balanceHistoryUser = ref<AdminUser | null>(null)

  const handleEdit = (user: AdminUser) => {
    editingUser.value = user
    showEditModal.value = true
  }
  const closeEditModal = () => {
    showEditModal.value = false
    editingUser.value = null
  }

  const handlePlatformQuota = (user: AdminUser) => {
    platformQuotaUser.value = user
    showPlatformQuotaModal.value = true
  }
  const closePlatformQuotaModal = () => {
    showPlatformQuotaModal.value = false
    platformQuotaUser.value = null
  }

  const handleViewApiKeys = (user: AdminUser) => {
    viewingUser.value = user
    showApiKeysModal.value = true
  }
  const closeApiKeysModal = () => {
    showApiKeysModal.value = false
    viewingUser.value = null
  }

  const handleAllowedGroups = (user: AdminUser) => {
    allowedGroupsUser.value = user
    showAllowedGroupsModal.value = true
  }
  const closeAllowedGroupsModal = () => {
    showAllowedGroupsModal.value = false
    allowedGroupsUser.value = null
  }

  const openGroupReplace = (user: AdminUser, group: { id: number; name: string }) => {
    groupReplaceUser.value = user
    groupReplaceOldGroup.value = group
    showGroupReplaceModal.value = true
  }
  const closeGroupReplaceModal = () => {
    showGroupReplaceModal.value = false
    groupReplaceUser.value = null
    groupReplaceOldGroup.value = null
  }

  const handleDelete = (user: AdminUser) => {
    deletingUser.value = user
    showDeleteDialog.value = true
  }
  const closeDeleteDialog = () => {
    showDeleteDialog.value = false
    deletingUser.value = null
  }

  const handleDeposit = (user: AdminUser) => {
    balanceUser.value = user
    balanceOperation.value = 'add'
    showBalanceModal.value = true
  }
  const handleWithdraw = (user: AdminUser) => {
    balanceUser.value = user
    balanceOperation.value = 'subtract'
    showBalanceModal.value = true
  }
  const closeBalanceModal = () => {
    showBalanceModal.value = false
    balanceUser.value = null
  }

  const handleBalanceHistory = (user: AdminUser) => {
    balanceHistoryUser.value = user
    showBalanceHistoryModal.value = true
  }
  const closeBalanceHistoryModal = () => {
    showBalanceHistoryModal.value = false
    balanceHistoryUser.value = null
  }
  const handleDepositFromHistory = () => {
    if (balanceHistoryUser.value) handleDeposit(balanceHistoryUser.value)
  }
  const handleWithdrawFromHistory = () => {
    if (balanceHistoryUser.value) handleWithdraw(balanceHistoryUser.value)
  }

  return {
    showCreateModal,
    showEditModal,
    showBulkEditModal,
    showDeleteDialog,
    showApiKeysModal,
    showAttributesModal,
    showPlatformQuotaModal,
    showAllowedGroupsModal,
    showGroupReplaceModal,
    showBalanceModal,
    showBalanceHistoryModal,
    editingUser,
    deletingUser,
    viewingUser,
    platformQuotaUser,
    allowedGroupsUser,
    groupReplaceUser,
    groupReplaceOldGroup,
    balanceUser,
    balanceOperation,
    balanceHistoryUser,
    handleEdit,
    closeEditModal,
    handlePlatformQuota,
    closePlatformQuotaModal,
    handleViewApiKeys,
    closeApiKeysModal,
    handleAllowedGroups,
    closeAllowedGroupsModal,
    openGroupReplace,
    closeGroupReplaceModal,
    handleDelete,
    closeDeleteDialog,
    handleDeposit,
    handleWithdraw,
    closeBalanceModal,
    handleBalanceHistory,
    closeBalanceHistoryModal,
    handleDepositFromHistory,
    handleWithdrawFromHistory,
  }
}
