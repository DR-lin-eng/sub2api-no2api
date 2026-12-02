import { beforeEach, describe, expect, it, vi } from 'vitest'

const actions = vi.hoisted(() => ({
  updateAdminApiKey: vi.fn(),
  createAdminApiKey: vi.fn(),
  rotateAdminApiKey: vi.fn(),
  revokeAdminApiKey: vi.fn(),
  deleteAdminApiKey: vi.fn(),
  regenerateAdminApiKey: vi.fn(),
}))
const appStoreMock = vi.hoisted(() => ({
  showSuccess: vi.fn(),
  showError: vi.fn(),
}))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('@/core/stores/appStore', () => ({ useAppStore: () => appStoreMock }))
vi.mock('@/features/admin-settings/data/datasources/adminSettingsActions', () => actions)
vi.mock('@/features/admin-settings/data/datasources/adminSettingsQueries', () => ({
  getAdminApiKey: vi.fn().mockResolvedValue({ exists: true, masked_key: 'fixture' }),
  listAdminApiKeys: vi.fn().mockResolvedValue({ items: [] }),
}))

import {
  formatLocalDateTimeInput,
  parsePositiveGroupIds,
  useSettingsAdminApiKeys,
} from '../presentation/composables/useSettingsAdminApiKeys'

describe('voucher permission and resource scopes on admin keys', () => {
  beforeEach(() => vi.clearAllMocks())

  it('adds the independent permission to the original legacy key without rotating its value', async () => {
    actions.updateAdminApiKey.mockResolvedValue({})
    const panel = useSettingsAdminApiKeys(vi.fn(), { run: (action) => action() })
    panel.editScopedAdminApiKey({
      id: 'legacy',
      name: 'external software',
      key_prefix: 'fixture',
      last_four: '1234',
      scopes: ['admin.read'],
      status: 'active',
      created_by: 1,
      created_at: '2026-11-14T00:00:00Z',
      updated_at: '2026-11-14T00:00:00Z',
    })
    expect(
      panel.adminApiKeyScopeOptions.some(
        (option) => option.value === 'admin.redeem.secrets',
      ),
    ).toBe(true)
    panel.adminApiKeyForm.scopes.push('admin.redeem.secrets')
    await panel.createScopedAdminApiKey()
    expect(actions.updateAdminApiKey).toHaveBeenCalledWith('legacy', {
      name: 'external software',
      scopes: ['admin.read', 'admin.redeem.secrets'],
      expires_at: null,
    })
    expect(actions.createAdminApiKey).not.toHaveBeenCalled()
    expect(actions.rotateAdminApiKey).not.toHaveBeenCalled()
    expect(actions.regenerateAdminApiKey).not.toHaveBeenCalled()
    expect(panel.adminApiKeyPanelSecret.value).toBe('')
    expect(appStoreMock.showSuccess).toHaveBeenCalledWith(
      'admin.settings.adminApiKey.keyUpdated',
    )
  })

  it('omits full_access and confirm_full_access when editing an existing full-access key without toggling it off', async () => {
    actions.updateAdminApiKey.mockResolvedValue({})
    const panel = useSettingsAdminApiKeys(vi.fn(), { run: (action) => action() })
    panel.editScopedAdminApiKey({
      id: 'key-full',
      name: 'ops-full',
      key_prefix: 'sk-admin',
      last_four: '9999',
      scopes: ['admin.read'],
      full_access: true,
      allowed_ips: ['203.0.113.10'],
      status: 'active',
      created_by: 1,
      created_at: '2026-11-14T00:00:00Z',
      updated_at: '2026-11-14T00:00:00Z',
    })
    panel.adminApiKeyForm.name = 'ops-full-renamed'
    await panel.createScopedAdminApiKey()

    const payload = actions.updateAdminApiKey.mock.calls[0]?.[1] as Record<
      string,
      unknown
    >
    expect(actions.updateAdminApiKey).toHaveBeenCalledWith(
      'key-full',
      expect.objectContaining({
        name: 'ops-full-renamed',
        allowed_ips: ['203.0.113.10'],
      }),
    )
    expect(payload).not.toHaveProperty('full_access')
    expect(payload).not.toHaveProperty('confirm_full_access')
  })

  it('rejects invalid non-numeric group_ids instead of silently dropping them', async () => {
    const panel = useSettingsAdminApiKeys(vi.fn(), { run: (action) => action() })
    panel.adminApiKeyForm.name = 'scoped-key'
    panel.adminApiKeyForm.restrict_resources = true
    panel.addAdminApiKeyRule()
    panel.adminApiKeyForm.rules[0]!.group_ids = '12, abc, -3'
    panel.toggleAdminApiKeyRulePlatform(0, 'openai')
    panel.toggleAdminApiKeyRuleAccountType(0, 'oauth')

    expect(parsePositiveGroupIds('12, abc, -3')).toEqual({
      ids: [12],
      invalid: ['abc', '-3'],
    })

    await panel.createScopedAdminApiKey()
    expect(actions.createAdminApiKey).not.toHaveBeenCalled()
    expect(appStoreMock.showError).toHaveBeenCalledWith(
      'admin.settings.adminApiKey.invalidGroupIds',
    )

    panel.adminApiKeyForm.rules[0]!.group_ids = '12, 15'
    actions.createAdminApiKey.mockResolvedValue({ key: 'sk-new', metadata: {} })
    await panel.createScopedAdminApiKey()
    expect(actions.createAdminApiKey).toHaveBeenCalledWith(
      expect.objectContaining({
        resource_policy: {
          rules: [
            {
              group_ids: [12, 15],
              all_groups: false,
              include_ungrouped: false,
              platforms: ['openai'],
              account_types: ['oauth'],
            },
          ],
        },
      }),
    )
  })

  it('formats local datetime without UTC drift and avoids double copy toast', async () => {
    const copyMock = vi.fn().mockResolvedValue(true)
    const panel = useSettingsAdminApiKeys(copyMock, { run: (action) => action() })
    const sampleDate = new Date(2026, 5, 15, 9, 5)
    expect(formatLocalDateTimeInput(sampleDate)).toBe('2026-06-15T09:05')

    panel.adminApiKeyPanelSecret.value = 'sk-secret-value'
    panel.copyScopedAdminApiKey()
    expect(copyMock).toHaveBeenCalledWith(
      'sk-secret-value',
      'admin.settings.adminApiKey.keyCopied',
    )
    expect(appStoreMock.showSuccess).not.toHaveBeenCalled()
  })

  it('uses confirm dialog state instead of window.confirm for rotate and revoke', async () => {
    actions.rotateAdminApiKey.mockResolvedValue({ key: 'sk-rotated', metadata: {} })
    actions.revokeAdminApiKey.mockResolvedValue({ message: 'revoked' })
    const confirmSpy = vi.spyOn(window, 'confirm')
    const panel = useSettingsAdminApiKeys(vi.fn(), { run: (action) => action() })

    panel.rotateScopedAdminApiKey('key-1')
    expect(confirmSpy).not.toHaveBeenCalled()
    expect(panel.adminApiKeyConfirm.show).toBe(true)
    await panel.confirmAdminApiKeyAction()
    expect(actions.rotateAdminApiKey).toHaveBeenCalledWith('key-1')

    panel.revokeScopedAdminApiKey('key-2')
    expect(confirmSpy).not.toHaveBeenCalled()
    expect(panel.adminApiKeyConfirm.show).toBe(true)
    await panel.confirmAdminApiKeyAction()
    expect(actions.revokeAdminApiKey).toHaveBeenCalledWith('key-2')
    confirmSpy.mockRestore()
  })
})
