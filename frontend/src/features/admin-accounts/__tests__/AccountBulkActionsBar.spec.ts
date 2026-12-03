import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'

import AccountBulkActionsBar from '@/features/admin-accounts/presentation/widgets/AccountBulkActionsBar.vue'

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string) => key })
}))

const mountBar = (props: Record<string, unknown>) =>
  mount(AccountBulkActionsBar, {
    props: {
      selectedIds: [],
      ...props
    },
    global: {
      stubs: { Icon: true }
    }
  })

describe('AccountBulkActionsBar floating dock', () => {
  it('stays completely hidden when no accounts are selected', () => {
    const wrapper = mountBar({ selectedIds: [], totalResults: 45 })
    expect(wrapper.find('[data-test="account-bulk-actions-dock"]').exists()).toBe(false)
  })

  it('allows selecting all matching results from the floating dock', async () => {
    const wrapper = mountBar({
      selectedIds: [1],
      totalResults: 45,
      selectingAll: false,
      allResultsSelected: false
    })

    const selectAllBtn = wrapper.get('[data-test="bulk-select-all-results"]')
    await selectAllBtn.trigger('click')
    expect(wrapper.emitted('select-all-results')).toHaveLength(1)
  })

  it('syncs selected accounts from Sync & Refresh group and blocks duplicate clicks while running', async () => {
    const wrapper = mountBar({ selectedIds: [1, 2] })
    await wrapper.get('[data-test="bulk-group-sync"]').trigger('click')
    const button = wrapper.get('[data-test="bulk-action-sync-upstream-models"]')
    await button.trigger('click')
    expect(wrapper.emitted('sync-upstream-models')).toHaveLength(1)

    await wrapper.setProps({ syncingUpstreamModels: true })
    await wrapper.get('[data-test="bulk-group-sync"]').trigger('click')
    const runningBtn = wrapper.get('[data-test="bulk-action-sync-upstream-models"]')
    expect(runningBtn.attributes('disabled')).toBeDefined()
    expect(runningBtn.text()).toBe('admin.accounts.bulkActions.modelSyncRunning')
  })

  it('exposes upstream billing probe, OpenAI quota query, and reset-credit actions in Quota & Probe group', async () => {
    const wrapper = mountBar({
      selectedIds: [1, 2],
      totalResults: 45,
      queryingOpenaiQuota: false,
      resettingOpenaiQuota: false
    })

    await wrapper.get('[data-test="bulk-group-quota"]').trigger('click')
    await wrapper.get('[data-test="bulk-action-probe-upstream-billing"]').trigger('click')
    expect(wrapper.emitted('probe-upstream-billing')).toHaveLength(1)

    await wrapper.get('[data-test="bulk-group-quota"]').trigger('click')
    await wrapper.get('[data-test="bulk-action-query-openai-quota"]').trigger('click')
    expect(wrapper.emitted('query-openai-quota')).toHaveLength(1)

    await wrapper.get('[data-test="bulk-group-quota"]').trigger('click')
    await wrapper.get('[data-test="bulk-action-reset-openai-quota"]').trigger('click')
    expect(wrapper.emitted('reset-openai-quota')).toHaveLength(1)

    await wrapper.setProps({ queryingOpenaiQuota: true, resettingOpenaiQuota: true })
    await wrapper.get('[data-test="bulk-group-quota"]').trigger('click')
    expect(wrapper.get('[data-test="bulk-action-query-openai-quota"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-test="bulk-action-reset-openai-quota"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-test="bulk-action-reset-openai-quota"]').text()).toBe(
      'admin.accounts.bulkActions.resetOpenAIQuotaRunning'
    )
  })

  it('triggers bulk edit, scheduling group actions, and delete', async () => {
    const wrapper = mountBar({ selectedIds: [1, 2] })
    await wrapper.get('[data-test="bulk-action-edit"]').trigger('click')
    expect(wrapper.emitted('edit-selected')).toHaveLength(1)

    await wrapper.get('[data-test="bulk-group-schedule"]').trigger('click')
    await wrapper.get('[data-test="bulk-action-enable-scheduling"]').trigger('click')
    expect(wrapper.emitted('toggle-schedulable')?.[0]).toEqual([true])

    await wrapper.get('[data-test="bulk-group-schedule"]').trigger('click')
    await wrapper.get('[data-test="bulk-action-reset-status"]').trigger('click')
    expect(wrapper.emitted('reset-status')).toHaveLength(1)

    await wrapper.get('[data-test="bulk-action-delete"]').trigger('click')
    expect(wrapper.emitted('delete')).toHaveLength(1)
  })
})
