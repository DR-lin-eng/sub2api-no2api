import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { createI18n } from 'vue-i18n'
import channels from '@/core/i18n/locales/en/admin/channels'
import common from '@/core/i18n/locales/en/common'
import type { Channel } from '../data/datasources/adminChannelsDatasource'
import { buildChannelAPIFields, channelToPlatformSections } from '../presentation/channelFormCodec'
import { readVideoRules, serializeVideoRule, videoRuleDraft, videoRuleIssue, videoPresets } from '../presentation/channelVideoRules'
import ChannelVideoRules from '../presentation/widgets/ChannelVideoRules.vue'
import { getModelsListCandidates } from '@/features/admin-groups/data/datasources/adminGroupQueries'
import type { AdminGroup } from '@/types'

vi.mock('@/features/admin-groups/data/datasources/adminGroupQueries', () => ({
  getModelsListCandidates: vi.fn().mockResolvedValue(['provider clip', 'movie', 'vendor-*']),
}))

describe('per-channel video rules', () => {
  it('round trips without pricing, preserves platform boundaries, private notes and explicit clearing', () => {
    const config = { other: true, video_model_rules: {
      multimodal: {
        movie: { note: 'Internal memo', show_note: false, limits: { allow_upload: false } },
        'movie 2': { limits: { file_types: [], max_prompt_chars: 2500 } },
      },
      grok: { movie: { note: 'Visible', show_note: true, limits: { max_files: { video: 0 } } } },
    } }
    const source = { features_config: config, group_ids: [1, 2] } as unknown as Channel
    const groups = [{ id: 1, platform: 'multimodal' }, { id: 2, platform: 'grok' }] as AdminGroup[]
    const sections = channelToPlatformSections(source, groups, ['multimodal', 'grok'])
    const fields = buildChannelAPIFields(sections, config)
    expect(fields.features_config).toMatchObject(config)
    expect(fields.model_pricing).toEqual([])
    sections[0].videoRules![0].note = 'Draft'
    expect(config.video_model_rules.multimodal.movie.note).toBe('Internal memo')
    sections[0].videoRules = []
    sections[1].enabled = false
    expect(buildChannelAPIFields(sections, config).features_config.video_model_rules).toEqual({})
    expect(readVideoRules(undefined, 'multimodal')).toEqual([])
  })

  it('applies editable presets only on request and retains zeroes', () => {
    for (const item of videoPresets) {
      const rule = videoRuleDraft(item.label, { limits: item.limits })
      expect(videoRuleIssue(rule, [rule])).toBe('')
    }
    const rule = videoRuleDraft('movie', { limits: { min_files: { image: 1 }, max_files: { video: 0, image: 2 } } })
    expect(serializeVideoRule(rule).limits?.max_files?.video).toBe(0)
    expect(videoRuleIssue(rule, [rule, videoRuleDraft('MOVIE')])).toBe('duplicate')
    rule.min.image = 3
    expect(videoRuleIssue(rule, [rule])).toBe('bounds')
    rule.min.image = 1
    rule.minDuration = 5
    expect(videoRuleIssue(rule, [rule])).toBe('duration')
    rule.maxDuration = 5
    rule.max.audio = 1.5
    expect(videoRuleIssue(rule, [rule])).toBe('bounds')
  })

  it('loads linked groups, edits individual models and duplicates settings without publishing a private note', async () => {
    const wrapper = mount(ChannelVideoRules, {
      props: { modelValue: [], platform: 'multimodal', models: ['movie'], groupIds: [5, 6] },
      global: { plugins: [createI18n({ legacy: false, locale: 'en', messages: { en: { ...common, admin: channels } } })] },
    })
    const button = (text: string) => wrapper.findAll('button').find(el => el.text() === text)!
    await button('Load group models').trigger('click')
    await flushPromises()
    expect(getModelsListCandidates).toHaveBeenCalledWith(5, 'multimodal')
    expect(getModelsListCandidates).toHaveBeenCalledWith(6, 'multimodal')
    expect(wrapper.findAll('[data-testid="candidate-video-model"] option')).toHaveLength(3)
    await wrapper.get('[data-testid="candidate-video-model"]').setValue('provider clip')
    await button('Configure model').trigger('click')
    await wrapper.get('[data-testid="video-preset"]').setValue(String(videoPresets.findIndex(p => p.label === 'kling_4.5_preview')))
    await wrapper.get('[data-testid="video-rule-note"]').setValue('Read me')
    await wrapper.get('[data-testid="show-video-note"]').setValue(true)
    const rules = wrapper.props('modelValue')
    expect(serializeVideoRule(rules[0])).toMatchObject({
      note: 'Read me', show_note: true,
      limits: { max_files: { image: 2 }, file_types: ['image'], duration: { min: 4, max: 45 } },
    })
    await button('Copy rule').trigger('click')
    await wrapper.get('[data-testid="video-model-name"]').setValue('second')
    expect(rules[1].showNote).toBe(false)
    await wrapper.get('[data-testid="allow-video-refs"]').setValue(false)
    expect(serializeVideoRule(rules[1]).limits?.allow_upload).toBe(false)
    expect(rules[0].allow).toBe(true)
    await button('Delete').trigger('click')
    expect(rules.map(rule => rule.model)).toEqual(['second'])
  })
})
