import { defineComponent } from 'vue'
import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'

import AccountTableFilters from '@/features/admin-accounts/presentation/widgets/AccountTableFilters.vue'

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string) => key })
}))

const SelectStub = defineComponent({
  props: ['modelValue', 'options'],
  emits: ['update:modelValue', 'change'],
  template: `
    <div v-bind="$attrs">
      <button
        v-for="option in options"
        :key="String(option.value)"
        :data-value="String(option.value ?? '')"
        @click="$emit('update:modelValue', option.value); $emit('change')"
      >{{ option.label }}</button>
    </div>
  `
})

const SearchInputStub = defineComponent({
  props: ['modelValue'],
  template: '<input :value="modelValue" />'
})

describe('AccountTableFilters OAuth quota options', () => {
  it('offers all server-side quota modes and scopes OpenAI modes to OpenAI', async () => {
    const wrapper = mount(AccountTableFilters, {
      props: {
        searchQuery: '',
        filters: { platform: 'anthropic', type: '', status: '', oauth_quota: '', privacy_mode: '', group: '' },
        groups: []
      },
      global: {
        stubs: {
          Select: SelectStub,
          SearchInput: SearchInputStub
        }
      }
    })

    const quotaFilter = wrapper.find('[data-test="oauth-quota-filter"]')
    expect(quotaFilter.findAll('button').map(button => button.attributes('data-value'))).toEqual([
      '', 'has_quota', 'exhausted', 'with_reset', '5h_exhausted', '7d_exhausted'
    ])

    await quotaFilter.find('[data-value="has_quota"]').trigger('click')
    expect(wrapper.emitted('update:filters')?.at(-1)?.[0]).toMatchObject({
      platform: 'anthropic',
      type: 'oauth',
      oauth_quota: 'has_quota'
    })

    await quotaFilter.find('[data-value="with_reset"]').trigger('click')
    expect(wrapper.emitted('update:filters')?.at(-1)?.[0]).toMatchObject({
      platform: 'openai',
      type: 'oauth',
      oauth_quota: 'with_reset'
    })
  })

  it('filters BPS accounts independently and clears incompatible platform and type', async () => {
    const wrapper = mount(AccountTableFilters, {
      props: {
        searchQuery: '',
        filters: { platform: 'anthropic', type: 'apikey', status: '', oauth_quota: '', excel_bps: '', privacy_mode: '', group: '' },
        groups: []
      },
      global: { stubs: { Select: SelectStub, SearchInput: SearchInputStub } }
    })

    const bpsFilter = wrapper.get('[data-test="excel-bps-filter"]')
    expect(bpsFilter.findAll('button').map(button => button.attributes('data-value'))).toEqual(['', 'enabled', 'disabled'])
    await bpsFilter.get('[data-value="enabled"]').trigger('click')
    expect(wrapper.emitted('update:filters')?.at(-1)?.[0]).toMatchObject({
      platform: 'openai', type: 'oauth', excel_bps: 'enabled'
    })

    await wrapper.setProps({ filters: { platform: 'openai', type: 'oauth', status: '', oauth_quota: '', excel_bps: 'disabled', privacy_mode: '', group: '' } })
    await wrapper.findAllComponents(SelectStub)[0]?.get('[data-value="anthropic"]').trigger('click')
    expect(wrapper.emitted('update:filters')?.at(-1)?.[0]).toMatchObject({ platform: 'anthropic', excel_bps: '' })
    await wrapper.findAllComponents(SelectStub)[2]?.get('[data-value="apikey"]').trigger('click')
    expect(wrapper.emitted('update:filters')?.at(-1)?.[0]).toMatchObject({ type: 'apikey', excel_bps: '' })
  })

  it('offers OpenAI OAuth plan tiers and scopes the selection to OpenAI OAuth', async () => {
    const wrapper = mount(AccountTableFilters, {
      props: {
        searchQuery: '',
        filters: { platform: '', type: '', status: '', oauth_quota: '', plan_type: '', privacy_mode: '', group: '' },
        groups: []
      },
      global: { stubs: { Select: SelectStub, SearchInput: SearchInputStub } }
    })

    const planFilter = wrapper.get('[data-test="oauth-plan-filter"]')
    expect(planFilter.findAll('button').map(button => button.attributes('data-value'))).toEqual([
      '', 'free', 'pro5x', 'pro20x', 'pro50x', 'team', 'plus', 'pro', 'enterprise', 'edu'
    ])
    await planFilter.get('[data-value="pro20x"]').trigger('click')
    expect(wrapper.emitted('update:filters')?.at(-1)?.[0]).toMatchObject({
      platform: 'openai', type: 'oauth', plan_type: 'pro20x'
    })
  })

  it('renders active filter chips and supports single removal and clear all', async () => {
    const wrapper = mount(AccountTableFilters, {
      props: {
        searchQuery: 'prod-acc',
        filters: {
          platform: 'openai',
          type: 'oauth',
          status: 'error',
          oauth_quota: '',
          plan_type: 'plus',
          excel_bps: '',
          privacy_mode: '',
          group: '10'
        },
        groups: [{ id: 10, name: 'Tier-A' } as any]
      },
      global: { stubs: { Select: SelectStub, SearchInput: SearchInputStub } }
    })

    expect(wrapper.find('[data-test="active-filter-chips"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="filter-chip-search"]').text()).toContain('prod-acc')
    expect(wrapper.find('[data-test="filter-chip-group"]').text()).toContain('Tier-A')
    expect(wrapper.find('[data-test="filter-chip-plan_type"]').exists()).toBe(true)

    await wrapper.get('[data-test="remove-filter-chip-platform"]').trigger('click')
    expect(wrapper.emitted('update:filters')?.at(-1)?.[0]).toMatchObject({
      platform: '',
      plan_type: '',
      excel_bps: ''
    })

    await wrapper.get('[data-test="clear-all-filters"]').trigger('click')
    expect(wrapper.emitted('update:searchQuery')?.at(-1)).toEqual([''])
    expect(wrapper.emitted('update:filters')?.at(-1)?.[0]).toMatchObject({
      platform: '',
      status: '',
      type: '',
      plan_type: '',
      group: ''
    })
    expect(wrapper.emitted('reset-all')).toHaveLength(1)
  })
})
