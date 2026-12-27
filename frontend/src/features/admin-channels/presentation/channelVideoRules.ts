import type { MediaFileKind } from '@/core/utils/videoReferenceFormats'
import type { ChannelPlatform } from './channelProviders'

export const videoKinds: MediaFileKind[] = ['image', 'video', 'audio']
export const videoTiers = ['480p', '720p', '1080p', '4k']
export const videoRatios = ['16:9', '9:16', '1:1', '4:3', '3:4', '21:9', '9:21']
type NumberInput = number | '' | undefined
type Counts = Partial<Record<MediaFileKind, NumberInput>>

export interface ChannelVideoLimits {
  allow_upload?: boolean
  reference_source?: 'url' | 'inline'
  file_types?: MediaFileKind[]
  min_files?: Counts
  max_files?: Counts
  max_file_size_mb?: Counts
  mime_types?: Partial<Record<MediaFileKind, string[]>>
  max_total_files?: NumberInput
  max_total_file_size_mb?: NumberInput
  max_prompt_chars?: NumberInput
  duration?: { min?: NumberInput; max?: NumberInput }
  resolutions?: string[]
  aspect_ratios?: string[]
}

interface ChannelVideoRule {
  limits?: ChannelVideoLimits
  note?: string
  show_note?: boolean
}

export type ChannelVideoRuleMap = Partial<Record<ChannelPlatform, Record<string, ChannelVideoRule>>>

export function videoRuleDraft(model = '', rule: ChannelVideoRule = {}) {
  const limits = rule.limits ?? {}
  return {
    model,
    note: rule.note ?? '',
    showNote: rule.show_note === true,
    allow: limits.allow_upload !== false,
    source: limits.reference_source ?? 'auto' as const,
    types: [...(limits.file_types ?? videoKinds)],
    min: { ...limits.min_files },
    max: { ...limits.max_files },
    sizes: { ...limits.max_file_size_mb },
    formats: {
      image: [...(limits.mime_types?.image ?? [])],
      audio: [...(limits.mime_types?.audio ?? [])],
      video: [...(limits.mime_types?.video ?? [])],
    },
    total: limits.max_total_files,
    totalMB: limits.max_total_file_size_mb,
    prompt: limits.max_prompt_chars,
    minDuration: limits.duration?.min,
    maxDuration: limits.duration?.max,
    resolutions: [...(limits.resolutions ?? [])],
    ratios: [...(limits.aspect_ratios ?? [])],
  }
}
export type VideoRuleDraft = ReturnType<typeof videoRuleDraft>

export function readVideoRules(config: Record<string, unknown> | undefined, platform: ChannelPlatform): VideoRuleDraft[] {
  const platforms = config?.video_model_rules as ChannelVideoRuleMap | undefined
  return Object.entries(platforms?.[platform] ?? {}).map(([model, rule]) => videoRuleDraft(model, rule))
}

const supplied = (n: NumberInput): n is number => n !== undefined && n !== ''
const within = (n: NumberInput, low: number, high: number) =>
  !supplied(n) || (Number.isInteger(n) && n >= low && n <= high)

export function videoRuleIssue(rule: VideoRuleDraft, rules: VideoRuleDraft[]) {
  const model = rule.model.trim()
  if (!model || Array.from(model).some(c => c === '*' || c.charCodeAt(0) < 32 || c.charCodeAt(0) === 127) || new TextEncoder().encode(model).length > 256) return 'model'
  if (rules.some(other => other !== rule && other.model.trim().toLowerCase() === model.toLowerCase())) return 'duplicate'
  if (Array.from(rule.note).length > 1000 || !within(rule.prompt, 1, 18000)) return 'bounds'
  if (supplied(rule.minDuration) !== supplied(rule.maxDuration) ||
    !within(rule.minDuration, 1, 45) || !within(rule.maxDuration, 1, 45) ||
    Number(rule.minDuration) > Number(rule.maxDuration)) return 'duration'
  if (!rule.allow) return ''
  if (!within(rule.total, 1, 70) || !within(rule.totalMB, 1, 32)) return 'bounds'
  let required = 0
  for (const kind of rule.types) {
    const cap = kind === 'image' ? 50 : 10
    const min = rule.min[kind]
    const max = rule.max[kind]
    if (!within(min, 0, cap) || !within(max, 0, cap) || !within(rule.sizes[kind], 1, 20) ||
      (supplied(max) && supplied(min) && min > max)) return 'bounds'
    required += Number(min || 0)
  }
  return supplied(rule.total) && rule.total < required ? 'bounds' : ''
}

export function serializeVideoRule(rule: VideoRuleDraft): ChannelVideoRule {
  const limits: ChannelVideoLimits = {}
  if (!rule.allow) limits.allow_upload = false
  else {
    if (rule.types.length !== videoKinds.length) limits.file_types = [...rule.types]
    if (rule.source !== 'auto') limits.reference_source = rule.source
    for (const kind of rule.types) {
      const min = rule.min[kind]
      const max = rule.max[kind]
      const size = rule.sizes[kind]
      if (supplied(min)) (limits.min_files ??= {})[kind] = min
      if (supplied(max)) (limits.max_files ??= {})[kind] = max
      if (rule.source !== 'url' && supplied(size)) (limits.max_file_size_mb ??= {})[kind] = size
      if (rule.formats[kind].length) (limits.mime_types ??= {})[kind] = [...rule.formats[kind]]
    }
    if (supplied(rule.total)) limits.max_total_files = rule.total
    if (rule.source !== 'url' && supplied(rule.totalMB)) limits.max_total_file_size_mb = rule.totalMB
  }
  if (supplied(rule.prompt)) limits.max_prompt_chars = rule.prompt
  if (supplied(rule.minDuration) && supplied(rule.maxDuration)) limits.duration = { min: rule.minDuration, max: rule.maxDuration }
  if (rule.resolutions.length) limits.resolutions = [...rule.resolutions]
  if (rule.ratios.length) limits.aspect_ratios = [...rule.ratios]
  const note = rule.note.trim()
  return { limits, ...(note ? { note, show_note: rule.showNote } : {}) }
}

// Pricing cards are editable examples. They never decide the active rule by name.
function preset(label: string, image: number, video: number, audio: number, min: number, max: number,
  prompt = 15000, overrides: ChannelVideoLimits = {}) {
  const counts = { image, video, audio }
  const limits: ChannelVideoLimits = {
    reference_source: 'url', file_types: videoKinds.filter(kind => counts[kind] > 0),
    max_files: counts, duration: { min, max }, max_prompt_chars: prompt, ...overrides,
  }
  return { label, limits }
}
const wanAudio = { mime_types: { audio: ['audio/mpeg', 'audio/wav'] } }
export const videoPresets = [
  preset('Seedance 2.0', 9, 3, 3, 4, 15),
  preset('yb-seedance-2.0-fast-15s', 9, 0, 3, 4, 15, 15000, { resolutions: ['480p', '720p'] }),
  preset('Seedance 2.5', 30, 10, 10, 4, 30),
  preset('Seedance 2.5 NV', 30, 0, 10, 4, 30, 18000),
  preset('ov-seedance-2.5-720p-30s', 30, 10, 10, 4, 30, 15000, { max_total_files: 30, resolutions: ['720p'] }),
  preset('ov-seedance2.5 720p-flash', 10, 5, 5, 4, 30, 14000, { resolutions: ['720p'] }),
  preset('yb-seedance-2.5-flash', 10, 5, 10, 4, 30, 15000, { resolutions: ['720p'] }),
  preset('Seedance 2.6', 30, 10, 10, 4, 30, 15000, { resolutions: ['720p', '1080p'] }),
  preset('yb-seedance-2.6_flash', 10, 5, 10, 4, 30),
  preset('yb2-seedance2.6-30s', 30, 0, 10, 4, 30, 15000, { resolutions: ['720p'] }),
  preset('kling_4.5_preview', 2, 0, 0, 4, 45, 15000, { resolutions: ['1080p'] }),
  preset('clmm-muse', 10, 0, 0, 10, 10, 15000, { resolutions: ['720p'] }),
  preset('muse-2', 10, 5, 5, 4, 30, 15000, { resolutions: ['720p'] }),
  preset('WAN 3.0', 10, 5, 5, 5, 30),
  preset('yb-happywan', 50, 10, 10, 4, 45, 15000, wanAudio),
  preset('yb2-happywan', 50, 10, 10, 10, 45, 15000, wanAudio),
  ...[15, 30].map(seconds => preset('cf-超分-720p-' + seconds + 's', 0, 1, 0, 1, seconds, 18000,
    { min_files: { video: 1 }, resolutions: ['720p'] })),
]
