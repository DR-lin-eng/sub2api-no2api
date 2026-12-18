export type VideoReadMode = 'inherit' | 'enabled' | 'disabled'
export type VideoReadUpdate = VideoReadMode | 'unchanged'

const canonical = 'codex_video_read_bridge'
const legacy = 'codex_video_read_bridge_enabled'

export function readVideoReadMode(extra?: Record<string, unknown> | null): VideoReadMode {
  if (!extra || extra[canonical] === null) return 'inherit'
  const nested = extra.openai as Record<string, unknown> | undefined
  for (const value of [extra[canonical], extra[legacy], nested?.[canonical], nested?.[legacy]]) {
    if (typeof value === 'boolean') return value ? 'enabled' : 'disabled'
  }
  return 'inherit'
}

export function writeVideoReadMode(extra: Record<string, unknown>, mode: VideoReadMode, apiKey = false) {
  delete extra[legacy]
  if (mode === 'inherit' || (apiKey && mode !== 'enabled')) delete extra[canonical]
  else extra[canonical] = mode === 'enabled'
  if (extra.openai && typeof extra.openai === 'object' && !Array.isArray(extra.openai)) {
    const nested = { ...extra.openai } as Record<string, unknown>
    delete nested[canonical]
    delete nested[legacy]
    if (Object.keys(nested).length) extra.openai = nested
    else delete extra.openai
  }
}

export function videoReadPatch(mode: VideoReadUpdate) {
  if (mode === 'unchanged') return {}
  return { [canonical]: mode === 'inherit' ? null : mode === 'enabled', [legacy]: null }
}
