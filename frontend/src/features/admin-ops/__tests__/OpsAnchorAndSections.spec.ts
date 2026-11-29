import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import OpsAnchorNav from '../presentation/widgets/OpsAnchorNav.vue'
import OpsCollapsibleSection from '../presentation/widgets/OpsCollapsibleSection.vue'

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key }),
  }
})

describe('OpsAnchorNav', () => {
  it('emits navigate when clicking an anchor pill and toggles expandAll/focusCore', async () => {
    const wrapper = mount(OpsAnchorNav, {
      props: {
        activeId: 'ops-overview',
        allSecondaryExpanded: false,
        items: [
          { id: 'ops-overview', label: 'Overview', icon: 'pulse' },
          { id: 'ops-error-trend', label: 'Error Trend', icon: 'trendingUp', collapsible: true, expanded: true },
          { id: 'ops-logs', label: 'Logs', icon: 'document', collapsible: true, expanded: false },
        ],
      },
      global: { stubs: { Icon: true } },
    })

    const logsButton = wrapper.findAll('button').find((b) => b.text().includes('Logs'))
    expect(logsButton).toBeDefined()
    await logsButton!.trigger('click')
    expect(wrapper.emitted('navigate')).toEqual([['ops-logs']])

    const expandAllButton = wrapper.findAll('button').find((b) => b.text().includes('admin.ops.sections.expandAll'))
    expect(expandAllButton).toBeDefined()
    await expandAllButton!.trigger('click')
    expect(wrapper.emitted('expandAll')).toHaveLength(1)
  })
})

describe('OpsCollapsibleSection', () => {
  it('lazily renders slot content only when expanded and emits toggle updates', async () => {
    const collapsed = mount(OpsCollapsibleSection, {
      props: {
        id: 'ops-traffic',
        title: 'Concurrency & Traffic',
        icon: 'chartBar',
        modelValue: false,
      },
      slots: {
        default: '<div data-test="section-body">Traffic Charts</div>',
      },
      global: { stubs: { Icon: true } },
    })

    expect(collapsed.find('[data-test="section-body"]').exists()).toBe(false)
    await collapsed.get('button').trigger('click')
    expect(collapsed.emitted('update:modelValue')).toEqual([[true]])

    const expanded = mount(OpsCollapsibleSection, {
      props: {
        id: 'ops-traffic',
        title: 'Concurrency & Traffic',
        icon: 'chartBar',
        modelValue: true,
      },
      slots: {
        default: '<div data-test="section-body">Traffic Charts</div>',
      },
      global: { stubs: { Icon: true } },
    })

    expect(expanded.find('[data-test="section-body"]').exists()).toBe(true)
  })
})
