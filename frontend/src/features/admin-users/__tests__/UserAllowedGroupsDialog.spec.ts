import { describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

import type { AdminUser } from '@/types'
import UserAllowedGroupsDialog from '@/features/admin-users/presentation/widgets/UserAllowedGroupsDialog.vue'

const { update, list, showSuccess, showError } = vi.hoisted(() => ({
  update: vi.fn(),
  list: vi.fn(),
  showSuccess: vi.fn(),
  showError: vi.fn(),
}))

vi.mock('@/features/admin-users/data/datasources/adminUsersDatasource', () => ({ update }))
vi.mock('@/features/admin-groups/data/datasources/adminGroupQueries', () => ({ list }))
vi.mock('@/core/stores/appStore', () => ({ useAppStore: () => ({ showSuccess, showError }) }))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key }),
}))

const group = (id: number, isExclusive: boolean) => ({
  id, name: `g${id}`, platform: 'openai', is_exclusive: isExclusive, rate_multiplier: 1,
  subscription_type: 'standard', status: 'active',
})

async function mountDialog(user: Partial<AdminUser>) {
  list.mockResolvedValue({ items: [group(1, true), group(2, false), group(3, false)] })
  const wrapper = mount(UserAllowedGroupsDialog, {
    props: { show: false, user: { id: 7, email: 'u@example.com', allowed_groups: [], ...user } as AdminUser },
    global: { stubs: { BaseDialog: { template: '<div><slot /><slot name="footer" /></div>' }, PlatformIcon: true } },
  })
  await wrapper.setProps({ show: true })
  await flushPromises()
  return wrapper
}

async function save(wrapper: Awaited<ReturnType<typeof mountDialog>>) {
  const button = wrapper.findAll('button').find((b) => b.text().includes('common.save'))
  expect(button).toBeTruthy()
  await button!.trigger('click')
  await flushPromises()
}

describe('UserAllowedGroupsDialog public group restriction', () => {
  it('keeps public groups out of allowed_groups when unrestricted', async () => {
    update.mockReset().mockResolvedValue({})
    const wrapper = await mountDialog({ allowed_groups: [1] })
    expect(wrapper.find('[data-testid="public-group-2"]').exists()).toBe(false)
    await save(wrapper)
    expect(update).toHaveBeenCalledWith(7, expect.objectContaining({ allowed_groups: [1], restrict_public_groups: false }))
  })

  it('saves only checked public groups when restricted and shows selected/total count with neutral unselected styling', async () => {
    update.mockReset().mockResolvedValue({})
    showError.mockReset()
    const wrapper = await mountDialog({ allowed_groups: [3], restrict_public_groups: true })
    expect(wrapper.get('[data-testid="public-groups-count"]').text()).toBe('(1/2)')
    expect(wrapper.get('[data-testid="public-group-card-2"]').classes()).toContain('bg-white')
    expect(wrapper.get('[data-testid="public-group-card-3"]').classes()).toContain('border-green-400')
    expect((wrapper.find('[data-testid="public-group-3"]').element as HTMLInputElement).checked).toBe(true)
    await wrapper.find('[data-testid="public-group-2"]').trigger('change')
    expect(wrapper.get('[data-testid="public-groups-count"]').text()).toBe('(2/2)')
    await save(wrapper)
    expect(update).toHaveBeenCalledWith(7, expect.objectContaining({ restrict_public_groups: true }))
    expect([...update.mock.calls[0][1].allowed_groups].sort()).toEqual([2, 3])
  })

  it('shows error toast when save fails', async () => {
    update.mockReset().mockRejectedValue({ message: 'Forbidden' })
    showError.mockReset()
    const wrapper = await mountDialog({ allowed_groups: [1] })
    await save(wrapper)
    expect(showError).toHaveBeenCalledWith('Forbidden')
    expect(wrapper.emitted('close')).toBeUndefined()
    expect(wrapper.emitted('success')).toBeUndefined()
    update.mockResolvedValueOnce({})
    await save(wrapper)
    expect(update.mock.calls[1]).toEqual(update.mock.calls[0])
    expect(wrapper.emitted('success')).toHaveLength(1)
  })
})
