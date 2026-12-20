import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { createI18n } from 'vue-i18n'
import en from '@/core/i18n/locales/en/admin/ops'
import zh from '@/core/i18n/locales/zh/admin/ops'
import OpsRaspStatus from '../presentation/widgets/OpsRaspStatus.vue'

function render(mode: string, locale: 'en' | 'zh') {
  const i18n = createI18n({
    locale,
    legacy: false,
    messages: { en: { admin: en }, zh: { admin: zh } }
  })
  return mount(OpsRaspStatus, {
    props: {
      snapshot: {
        mode,
        rules: mode === 'off' ? [] : [
          { rule: 'sql.multiple_statements', hits: 1 },
          { rule: 'network.metadata', hits: 5, last_unix: 1735689600 },
          { rule: 'future.rule', hits: 0 }
        ]
      }
    },
    global: { plugins: [i18n] }
  })
}

describe('RASP status in Ops settings', () => {
  it('shows per-instance audit totals and sorts a copy by count', () => {
    const wrapper = render('audit', 'zh')
    expect(wrapper.text()).toContain('仅观察')
    expect(wrapper.get('summary').text()).toContain('累计命中 6 次')
    const rows = wrapper.findAll('tbody tr')
    expect(rows[0].text()).toContain('元数据或链路本地地址')
    expect(rows[0].findAll('td')[1].text()).not.toBe('—')
    expect(rows[1].text()).toContain('多条 SQL 语句')
    expect(rows[2].text()).toContain('未知规则')
    expect(wrapper.props('snapshot').rules[0].hits).toBe(1)
    expect(wrapper.find('input,button,select').exists()).toBe(false)
  })

  it('handles block, disabled and future modes without inventing a state', () => {
    expect(render('block', 'en').text()).toContain('Blocking')
    const disabled = render('off', 'zh')
    expect(disabled.text()).toContain('已关闭')
    expect(disabled.find('details').exists()).toBe(false)
    const future = render('other', 'en')
    expect(future.text()).toContain('Unknown mode')
    expect(future.text()).toContain('Unknown rule')
    expect(future.text()).not.toContain('admin.ops.')
  })
})
