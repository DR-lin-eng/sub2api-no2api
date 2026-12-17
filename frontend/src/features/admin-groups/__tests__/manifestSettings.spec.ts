import { describe, expect, it } from 'vitest'
import { manifestDraft, parseManifestDraft } from '../presentation/manifestSettings'

describe('pinned model sources', () => {
  it('preserves order, deduplicates IDs and defaults to disabled', () => {
    expect(manifestDraft().enabled).toBe(false)
    const state = manifestDraft({ enabled: true, account_ids: [3, 1], fallback_to_scheduler: true })
    state.ids += '，1  7'
    expect(parseManifestDraft(state)).toEqual({ enabled: true, account_ids: [3, 1, 7], fallback_to_scheduler: true })
  })
  it.each(['', '0', '3.14', '-7', '1,2,3,4,5,6,7,8,9,10,11'])('rejects %s', ids => {
    expect(parseManifestDraft({ enabled: true, ids, fallback: false })).toBeNull()
  })
})
