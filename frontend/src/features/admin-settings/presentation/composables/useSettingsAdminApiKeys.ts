import { isStepUpCancelled, type StepUpController } from '@/common/composables/useStepUp'
import { reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  type AdminApiKey,
  type AdminApiKeyScope,
  type CreateAdminApiKeyRequest,
  type UpdateAdminApiKeyRequest,
} from '@/features/admin-settings/data/dtos/adminSettingsDtos'
import {
  getAdminApiKey,
  listAdminApiKeys,
} from '@/features/admin-settings/data/datasources/adminSettingsQueries'
import {
  createAdminApiKey as createAdminApiKeyAction,
  deleteAdminApiKey as deleteAdminApiKeyAction,
  regenerateAdminApiKey as regenerateAdminApiKeyAction,
  revokeAdminApiKey,
  rotateAdminApiKey,
  updateAdminApiKey,
} from '@/features/admin-settings/data/datasources/adminSettingsActions'
import { extractApiErrorMessage } from '@/core/utils/apiError'
import { useAppStore } from '@/core/stores/appStore'

export const ADMIN_API_KEY_PLATFORM_OPTIONS = [
  'anthropic',
  'openai',
  'gemini',
  'antigravity',
  'grok',
  'kimi',
  'zhipu',
  'deepseek',
  'minimax',
  'opencode_go',
  'command_code',
  'cline',
  'typesafe',
  'multimodal',
] as const

export const ADMIN_API_KEY_ACCOUNT_TYPE_OPTIONS = [
  'oauth',
  'setup-token',
  'apikey',
  'upstream',
  'bedrock',
  'service_account',
] as const

export interface AdminApiKeyRuleForm {
  group_ids: string
  all_groups: boolean
  include_ungrouped: boolean
  account_types: string[]
  platforms: string[]
}

type PendingAdminApiKeyConfirmAction =
  | { type: 'rotate-scoped'; id: string }
  | { type: 'revoke-scoped'; id: string }
  | { type: 'regenerate-legacy' }
  | { type: 'delete-legacy' }

function splitList(value: string): string[] {
  return value
    .split(/[\s,]+/)
    .map((item) => item.trim())
    .filter(Boolean)
}

export function formatLocalDateTimeInput(date: Date): string {
  const pad = (value: number) => String(value).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`
}

export function parsePositiveGroupIds(value: string): {
  ids: number[]
  invalid: string[]
} {
  const ids: number[] = []
  const invalid: string[] = []
  for (const token of splitList(value)) {
    if (!/^[1-9]\d*$/.test(token)) {
      invalid.push(token)
      continue
    }
    const parsed = Number(token)
    if (!Number.isSafeInteger(parsed) || parsed <= 0) {
      invalid.push(token)
      continue
    }
    if (!ids.includes(parsed)) {
      ids.push(parsed)
    }
  }
  return { ids, invalid }
}

export function useSettingsAdminApiKeys(
  copyToClipboard: (text: string, successMessage?: string) => Promise<boolean>,
  stepUp: Pick<StepUpController, 'run'>,
) {
  const { t } = useI18n()
  const appStore = useAppStore()

  // Admin API Key 状态
  const adminApiKeyLoading = ref(true)
  const adminApiKeyExists = ref(false)
  const adminApiKeyMasked = ref('')
  const adminApiKeyOperating = ref(false)
  const newAdminApiKey = ref('')
  const scopedAdminApiKeys = ref<AdminApiKey[]>([])
  const adminApiKeyPanelLoading = ref(true)
  const adminApiKeyPanelOperating = ref(false)
  const adminApiKeyPanelSecret = ref('')
  const editingAdminApiKeyId = ref<string | null>(null)
  const adminApiKeyMinExpiry = formatLocalDateTimeInput(
    new Date(Date.now() + 60_000),
  )
  const adminApiKeyForm = reactive<{
    name: string
    scopes: AdminApiKeyScope[]
    expires_at: string
    full_access: boolean
    confirm_full_access: boolean
    allowed_ips: string
    restrict_resources: boolean
    rules: AdminApiKeyRuleForm[]
  }>({
    name: '',
    scopes: ['admin.read'],
    expires_at: '',
    full_access: false,
    confirm_full_access: false,
    allowed_ips: '',
    restrict_resources: false,
    rules: [],
  })

  const adminApiKeyConfirm = reactive({
    show: false,
    title: '',
    message: '',
    confirmText: '',
    danger: false,
  })
  let pendingConfirmAction: PendingAdminApiKeyConfirmAction | null = null

  function addAdminApiKeyRule() {
    adminApiKeyForm.rules.push({
      group_ids: '',
      all_groups: false,
      include_ungrouped: false,
      account_types: [],
      platforms: [],
    })
  }

  function removeAdminApiKeyRule(index: number) {
    adminApiKeyForm.rules.splice(index, 1)
  }

  function toggleAdminApiKeyRulePlatform(index: number, platform: string) {
    const rule = adminApiKeyForm.rules[index]
    if (!rule) return
    const pos = rule.platforms.indexOf(platform)
    if (pos >= 0) {
      rule.platforms.splice(pos, 1)
    } else {
      rule.platforms.push(platform)
    }
  }

  function toggleAdminApiKeyRuleAccountType(
    index: number,
    accountType: string,
  ) {
    const rule = adminApiKeyForm.rules[index]
    if (!rule) return
    const pos = rule.account_types.indexOf(accountType)
    if (pos >= 0) {
      rule.account_types.splice(pos, 1)
    } else {
      rule.account_types.push(accountType)
    }
  }

  function getAdminApiKeyRulePlatformOptions(rule: AdminApiKeyRuleForm): string[] {
    const extras = rule.platforms.filter(
      (item) => !(ADMIN_API_KEY_PLATFORM_OPTIONS as readonly string[]).includes(item),
    )
    return [...ADMIN_API_KEY_PLATFORM_OPTIONS, ...extras]
  }

  function getAdminApiKeyRuleAccountTypeOptions(rule: AdminApiKeyRuleForm): string[] {
    const extras = rule.account_types.filter(
      (item) => !(ADMIN_API_KEY_ACCOUNT_TYPE_OPTIONS as readonly string[]).includes(item),
    )
    return [...ADMIN_API_KEY_ACCOUNT_TYPE_OPTIONS, ...extras]
  }

  function getAdminApiKeyRuleGroupIdsError(rule: AdminApiKeyRuleForm): string {
    if (rule.all_groups) return ''
    const { invalid } = parsePositiveGroupIds(rule.group_ids)
    if (!invalid.length) return ''
    return t('admin.settings.adminApiKey.invalidGroupIds', {
      values: invalid.join(', '),
    })
  }

  // Legacy keys cannot carry restrictions; the fields are omitted for them.
  function buildAdminApiKeyRestrictionPayload() {
    if (!adminApiKeyForm.restrict_resources) {
      return {
        error: '',
        payload: {
          allowed_ips: splitList(adminApiKeyForm.allowed_ips),
          resource_policy: null,
        },
      }
    }

    const rules = []
    for (const rule of adminApiKeyForm.rules) {
      if (!rule.all_groups) {
        const parsed = parsePositiveGroupIds(rule.group_ids)
        if (parsed.invalid.length > 0) {
          return {
            error: t('admin.settings.adminApiKey.invalidGroupIds', {
              values: parsed.invalid.join(', '),
            }),
            payload: null,
          }
        }
        rules.push({
          group_ids: parsed.ids,
          all_groups: false,
          include_ungrouped: rule.include_ungrouped,
          account_types: [...rule.account_types],
          platforms: [...rule.platforms],
        })
      } else {
        rules.push({
          group_ids: [],
          all_groups: true,
          include_ungrouped: rule.include_ungrouped,
          account_types: [...rule.account_types],
          platforms: [...rule.platforms],
        })
      }
    }

    return {
      error: '',
      payload: {
        allowed_ips: splitList(adminApiKeyForm.allowed_ips),
        resource_policy: { rules },
      },
    }
  }

  const editingAdminApiKeyFullAccess = ref(false)
  const adminApiKeyScopeOptions: Array<{ value: AdminApiKeyScope; label: string }> = [
    { value: 'admin.read', label: t('admin.settings.adminApiKey.scopeLabels.adminRead') },
    { value: 'admin.write', label: t('admin.settings.adminApiKey.scopeLabels.adminWrite') },
    { value: 'admin.migration.users.export', label: t('admin.settings.adminApiKey.migrationUsersExportScope') },
    { value: 'admin.migration.users.import', label: t('admin.settings.adminApiKey.migrationUsersImportScope') },
    { value: 'admin.migration.userkeys.export', label: t('admin.settings.adminApiKey.migrationUserKeysExportScope') },
    { value: 'admin.migration.userkeys.import', label: t('admin.settings.adminApiKey.migrationUserKeysImportScope') },
    { value: 'admin.migration.export', label: t('admin.settings.adminApiKey.migrationExportScope') },
    { value: 'admin.migration.import', label: t('admin.settings.adminApiKey.migrationImportScope') },
    { value: 'admin.redeem.secrets', label: t('admin.settings.adminApiKey.redeemSecretsScope') },
    { value: 'admin.users.read', label: t('admin.settings.adminApiKey.scopeLabels.usersRead') },
    { value: 'admin.users.write', label: t('admin.settings.adminApiKey.scopeLabels.usersWrite') },
    { value: 'admin.accounts.read', label: t('admin.settings.adminApiKey.scopeLabels.accountsRead') },
    { value: 'admin.accounts.write', label: t('admin.settings.adminApiKey.scopeLabels.accountsWrite') },
    { value: 'admin.claude.resets.read', label: t('admin.settings.adminApiKey.scopeLabels.claudeResetsRead') },
    { value: 'admin.settings.read', label: t('admin.settings.adminApiKey.scopeLabels.settingsRead') },
    { value: 'admin.settings.write', label: t('admin.settings.adminApiKey.scopeLabels.settingsWrite') },
    { value: 'admin.backups.read', label: t('admin.settings.adminApiKey.scopeLabels.backupsRead') },
    { value: 'admin.backups.write', label: t('admin.settings.adminApiKey.scopeLabels.backupsWrite') },
    { value: 'admin.system.read', label: t('admin.settings.adminApiKey.scopeLabels.systemRead') },
    { value: 'admin.system.write', label: t('admin.settings.adminApiKey.scopeLabels.systemWrite') },
    { value: 'admin.audit.read', label: t('admin.settings.adminApiKey.scopeLabels.auditRead') },
    { value: 'admin.audit.write', label: t('admin.settings.adminApiKey.scopeLabels.auditWrite') },
    { value: 'admin.ops.read', label: t('admin.settings.adminApiKey.scopeLabels.opsRead') },
    { value: 'admin.ops.write', label: t('admin.settings.adminApiKey.scopeLabels.opsWrite') },
  ]

  // Admin API Key 方法
  async function loadScopedAdminApiKeys() {
    adminApiKeyPanelLoading.value = true
    try {
      scopedAdminApiKeys.value = (await listAdminApiKeys()).items
    } catch {
      // Keep the legacy card usable when the scoped-key endpoint is unavailable.
    } finally {
      adminApiKeyPanelLoading.value = false
    }
  }

  function formatAdminApiKeyDate(value: string): string {
    const date = new Date(value)
    return Number.isNaN(date.getTime()) ? value : date.toLocaleString()
  }

  function formatAdminApiKeyStatus(status: string): string {
    if (status === 'active') return t('admin.settings.adminApiKey.statusActive')
    if (status === 'revoked') return t('admin.settings.adminApiKey.statusRevoked')
    return status
  }

  function formatAdminApiKeyResourceSummary(key: AdminApiKey): string {
    const rules = key.resource_policy?.rules ?? []
    if (rules.length === 0) {
      return t('admin.settings.adminApiKey.noRulesWarning')
    }
    return rules
      .map((rule, index) => {
        const parts: string[] = []
        if (rule.all_groups) {
          parts.push(t('admin.settings.adminApiKey.ruleAllGroups'))
        } else if (rule.group_ids?.length) {
          parts.push(`${t('admin.settings.adminApiKey.ruleGroupIds')}: ${rule.group_ids.join(', ')}`)
        }
        if (rule.include_ungrouped) {
          parts.push(t('admin.settings.adminApiKey.ruleIncludeUngrouped'))
        }
        if (rule.platforms?.length) {
          parts.push(`platforms: ${rule.platforms.join(', ')}`)
        }
        if (rule.account_types?.length) {
          parts.push(`types: ${rule.account_types.join(', ')}`)
        }
        return `#${index + 1}: ${parts.join(' | ')}`
      })
      .join('\n')
  }

  function formatAdminApiKeyAllowedIpsSummary(key: AdminApiKey): string {
    return (key.allowed_ips ?? []).join(', ')
  }

  function adminApiKeyExpiryPayload(): string | null {
    if (!adminApiKeyForm.expires_at) return null
    const date = new Date(adminApiKeyForm.expires_at)
    return Number.isNaN(date.getTime()) ? null : date.toISOString()
  }

  async function createScopedAdminApiKey() {
    const isEditing = Boolean(editingAdminApiKeyId.value)
    const isLegacy = editingAdminApiKeyId.value === 'legacy'

    let restrictionFields: Record<string, unknown> = {}
    if (!isLegacy) {
      const restriction = buildAdminApiKeyRestrictionPayload()
      if (restriction.error || !restriction.payload) {
        appStore.showError(restriction.error || t('common.error'))
        return
      }
      const keepExistingFullAccess =
        isEditing && editingAdminApiKeyFullAccess.value && adminApiKeyForm.full_access
      restrictionFields = {
        ...(keepExistingFullAccess
          ? {}
          : {
              full_access: adminApiKeyForm.full_access,
              confirm_full_access:
                adminApiKeyForm.full_access && adminApiKeyForm.confirm_full_access,
            }),
        ...restriction.payload,
      }
    }

    adminApiKeyPanelOperating.value = true
    try {
      const baseRequest = {
        name: adminApiKeyForm.name.trim(),
        scopes: adminApiKeyForm.scopes.length
          ? adminApiKeyForm.scopes
          : (['admin.read'] as AdminApiKeyScope[]),
        expires_at: adminApiKeyExpiryPayload(),
        ...restrictionFields,
      }
      if (editingAdminApiKeyId.value) {
        const id = editingAdminApiKeyId.value
        await stepUp.run(() =>
          updateAdminApiKey(id, baseRequest as UpdateAdminApiKeyRequest),
        )
        editingAdminApiKeyId.value = null
      } else {
        const result = await stepUp.run(() =>
          createAdminApiKeyAction(baseRequest as CreateAdminApiKeyRequest),
        )
        adminApiKeyPanelSecret.value = result.key
      }
      resetAdminApiKeyForm()
      await loadScopedAdminApiKeys()
      appStore.showSuccess(
        t(
          isEditing
            ? 'admin.settings.adminApiKey.keyUpdated'
            : 'admin.settings.adminApiKey.keyGenerated',
        ),
      )
    } catch (error: unknown) {
      if (isStepUpCancelled(error)) return
      appStore.showError(extractApiErrorMessage(error, t('common.error')))
    } finally {
      adminApiKeyPanelOperating.value = false
    }
  }

  function editScopedAdminApiKey(key: AdminApiKey) {
    editingAdminApiKeyId.value = key.id
    adminApiKeyForm.name = key.name
    adminApiKeyForm.scopes = [...key.scopes]
    const expiryDate = key.expires_at ? new Date(key.expires_at) : null
    adminApiKeyForm.expires_at =
      expiryDate && !Number.isNaN(expiryDate.getTime())
        ? formatLocalDateTimeInput(expiryDate)
        : ''
    adminApiKeyForm.full_access = key.full_access === true
    adminApiKeyForm.confirm_full_access = false
    editingAdminApiKeyFullAccess.value = key.full_access === true
    adminApiKeyForm.allowed_ips = (key.allowed_ips ?? []).join('\n')
    adminApiKeyForm.restrict_resources = key.resource_policy != null
    adminApiKeyForm.rules = (key.resource_policy?.rules ?? []).map((rule) => ({
      group_ids: (rule.group_ids ?? []).join(', '),
      all_groups: rule.all_groups === true,
      include_ungrouped: rule.include_ungrouped === true,
      account_types: [...(rule.account_types ?? [])],
      platforms: [...(rule.platforms ?? [])],
    }))
    adminApiKeyPanelSecret.value = ''
  }

  function resetAdminApiKeyForm() {
    adminApiKeyForm.name = ''
    adminApiKeyForm.scopes = ['admin.read']
    adminApiKeyForm.expires_at = ''
    adminApiKeyForm.full_access = false
    adminApiKeyForm.confirm_full_access = false
    editingAdminApiKeyFullAccess.value = false
    adminApiKeyForm.allowed_ips = ''
    adminApiKeyForm.restrict_resources = false
    adminApiKeyForm.rules = []
  }

  function cancelEditScopedAdminApiKey() {
    editingAdminApiKeyId.value = null
    resetAdminApiKeyForm()
  }

  function openConfirmDialog(
    action: PendingAdminApiKeyConfirmAction,
    options: { title: string; message: string; confirmText?: string; danger?: boolean },
  ) {
    pendingConfirmAction = action
    adminApiKeyConfirm.title = options.title
    adminApiKeyConfirm.message = options.message
    adminApiKeyConfirm.confirmText = options.confirmText ?? ''
    adminApiKeyConfirm.danger = options.danger ?? false
    adminApiKeyConfirm.show = true
  }

  function cancelAdminApiKeyAction() {
    adminApiKeyConfirm.show = false
    pendingConfirmAction = null
  }

  async function executeRotateScopedAdminApiKey(id: string) {
    adminApiKeyPanelOperating.value = true
    try {
      const result = await stepUp.run(() => rotateAdminApiKey(id))
      adminApiKeyPanelSecret.value = result.key
      await loadScopedAdminApiKeys()
    } catch (error: unknown) {
      if (isStepUpCancelled(error)) return
      appStore.showError(extractApiErrorMessage(error, t('common.error')))
    } finally {
      adminApiKeyPanelOperating.value = false
    }
  }

  async function executeRevokeScopedAdminApiKey(id: string) {
    adminApiKeyPanelOperating.value = true
    try {
      await revokeAdminApiKey(id)
      await loadScopedAdminApiKeys()
      appStore.showSuccess(t('admin.settings.adminApiKey.keyDeleted'))
    } catch (error: unknown) {
      appStore.showError(extractApiErrorMessage(error, t('common.error')))
    } finally {
      adminApiKeyPanelOperating.value = false
    }
  }

  async function executeDeleteAdminApiKey() {
    adminApiKeyOperating.value = true
    try {
      await deleteAdminApiKeyAction()
      adminApiKeyExists.value = false
      adminApiKeyMasked.value = ''
      newAdminApiKey.value = ''
      appStore.showSuccess(t('admin.settings.adminApiKey.keyDeleted'))
    } catch (error: unknown) {
      appStore.showError(extractApiErrorMessage(error, t('common.error')))
    } finally {
      adminApiKeyOperating.value = false
    }
  }

  async function confirmAdminApiKeyAction() {
    const action = pendingConfirmAction
    adminApiKeyConfirm.show = false
    pendingConfirmAction = null
    if (!action) return
    if (action.type === 'rotate-scoped') {
      await executeRotateScopedAdminApiKey(action.id)
    } else if (action.type === 'revoke-scoped') {
      await executeRevokeScopedAdminApiKey(action.id)
    } else if (action.type === 'regenerate-legacy') {
      await createAdminApiKey()
    } else if (action.type === 'delete-legacy') {
      await executeDeleteAdminApiKey()
    }
  }

  function rotateScopedAdminApiKey(id: string) {
    openConfirmDialog(
      { type: 'rotate-scoped', id },
      {
        title: t('admin.settings.adminApiKey.rotate'),
        message: t('admin.settings.adminApiKey.regenerateConfirm'),
        confirmText: t('admin.settings.adminApiKey.rotate'),
        danger: true,
      },
    )
  }

  function revokeScopedAdminApiKey(id: string) {
    openConfirmDialog(
      { type: 'revoke-scoped', id },
      {
        title: t('admin.settings.adminApiKey.revoke'),
        message: t('admin.settings.adminApiKey.deleteConfirm'),
        confirmText: t('admin.settings.adminApiKey.revoke'),
        danger: true,
      },
    )
  }

  function copyScopedAdminApiKey() {
    if (!adminApiKeyPanelSecret.value) return
    void copyToClipboard(
      adminApiKeyPanelSecret.value,
      t('admin.settings.adminApiKey.keyCopied'),
    )
  }

  async function loadAdminApiKey() {
    adminApiKeyLoading.value = true
    try {
      const status = await getAdminApiKey()
      adminApiKeyExists.value = status.exists
      adminApiKeyMasked.value = status.masked_key
    } catch {
      // Silent fail - admin API key status is non-critical
    } finally {
      adminApiKeyLoading.value = false
    }
  }

  async function createAdminApiKey() {
    adminApiKeyOperating.value = true
    try {
      const result = await regenerateAdminApiKeyAction()
      newAdminApiKey.value = result.key
      adminApiKeyExists.value = true
      adminApiKeyMasked.value =
        result.key.substring(0, 10) + '...' + result.key.slice(-4)
      appStore.showSuccess(t('admin.settings.adminApiKey.keyGenerated'))
    } catch (error: unknown) {
      appStore.showError(extractApiErrorMessage(error, t('common.error')))
    } finally {
      adminApiKeyOperating.value = false
    }
  }

  function regenerateAdminApiKey() {
    openConfirmDialog(
      { type: 'regenerate-legacy' },
      {
        title: t('admin.settings.adminApiKey.regenerate'),
        message: t('admin.settings.adminApiKey.regenerateConfirm'),
        confirmText: t('admin.settings.adminApiKey.regenerate'),
        danger: true,
      },
    )
  }

  function deleteAdminApiKey() {
    openConfirmDialog(
      { type: 'delete-legacy' },
      {
        title: t('admin.settings.adminApiKey.delete'),
        message: t('admin.settings.adminApiKey.deleteConfirm'),
        confirmText: t('admin.settings.adminApiKey.delete'),
        danger: true,
      },
    )
  }

  function copyNewKey() {
    if (!newAdminApiKey.value) return
    void copyToClipboard(
      newAdminApiKey.value,
      t('admin.settings.adminApiKey.keyCopied'),
    )
  }

  return {
    adminApiKeyConfirm,
    adminApiKeyExists,
    adminApiKeyForm,
    adminApiKeyLoading,
    adminApiKeyMasked,
    adminApiKeyMinExpiry,
    adminApiKeyOperating,
    adminApiKeyPanelLoading,
    adminApiKeyPanelOperating,
    adminApiKeyPanelSecret,
    adminApiKeyScopeOptions,
    cancelAdminApiKeyAction,
    cancelEditScopedAdminApiKey,
    confirmAdminApiKeyAction,
    copyNewKey,
    copyScopedAdminApiKey,
    createAdminApiKey,
    createScopedAdminApiKey,
    deleteAdminApiKey,
    editScopedAdminApiKey,
    editingAdminApiKeyId,
    editingAdminApiKeyFullAccess,
    addAdminApiKeyRule,
    removeAdminApiKeyRule,
    toggleAdminApiKeyRulePlatform,
    toggleAdminApiKeyRuleAccountType,
    getAdminApiKeyRulePlatformOptions,
    getAdminApiKeyRuleAccountTypeOptions,
    getAdminApiKeyRuleGroupIdsError,
    formatAdminApiKeyAllowedIpsSummary,
    formatAdminApiKeyDate,
    formatAdminApiKeyResourceSummary,
    formatAdminApiKeyStatus,
    loadAdminApiKey,
    loadScopedAdminApiKeys,
    newAdminApiKey,
    regenerateAdminApiKey,
    revokeScopedAdminApiKey,
    rotateScopedAdminApiKey,
    scopedAdminApiKeys,
  }
}
