import { describe, expect, it } from 'vitest'
import { emailSeverityOptions } from '../presentation/emailSeverity'

describe('email severity options', () => {
  it('maps priorities and leaves persisted values intact', () => {
    const options = emailSeverityOptions(key => key)
    expect(options.map(option => option.value)).toEqual(['', 'critical', 'warning', 'info'])
    expect(options.map(option => option.label)).toEqual([
      'admin.ops.email.minSeverityAll', 'common.critical (P0)', 'common.warning (P1)', 'common.info (P2/P3)'
    ])
  })
})
