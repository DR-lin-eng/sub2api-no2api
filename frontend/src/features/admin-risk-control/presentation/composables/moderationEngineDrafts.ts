import type {
  ContentModerationAPIKeyStatus,
  ContentModerationConfig,
  ModerationEngine,
  UpdateContentModerationEngineConfig,
} from '@/features/admin-risk-control/data/datasources/adminRiskControlDatasource'

/** Engine-scoped fields of the risk-control form; each engine keeps its own draft. */
export interface ModerationEngineDraft {
  base_url: string
  model: string
  proxy_id: number | null
  timeout_ms: number
  retry_count: number
  thresholds: Record<string, number>
  api_keys_text: string
  api_key_configured: boolean
  api_key_masked: string
  api_key_count: number
  api_key_masks: string[]
  api_key_statuses: ContentModerationAPIKeyStatus[]
  /** True once the admin edited this draft while it was inactive-or-active. */
  touched: boolean
}

export const moderationEngineDefaults: Record<ModerationEngine, { base_url: string; model: string }> = {
  openai: { base_url: 'https://api.openai.com', model: 'omni-moderation-latest' },
  typesafe: { base_url: 'https://api.typesafe.ai', model: 'jev-latest' },
}

export function normalizeModerationEngine(engine: unknown): ModerationEngine {
  return engine === 'typesafe' ? 'typesafe' : 'openai'
}

export function moderationEngineDraftFromConfig(
  engine: ModerationEngine,
  config: Partial<ContentModerationConfig> | undefined,
  normalizeThresholds: (raw: Record<string, number> | undefined) => Record<string, number>,
): ModerationEngineDraft {
  const defaults = moderationEngineDefaults[engine]
  return {
    base_url: config?.base_url || defaults.base_url,
    model: config?.model || defaults.model,
    proxy_id: config?.proxy_id || null,
    timeout_ms: config?.timeout_ms || 3000,
    retry_count: config?.retry_count ?? 2,
    thresholds: normalizeThresholds(config?.thresholds),
    api_keys_text: '',
    api_key_configured: Boolean(config?.api_key_configured),
    api_key_masked: config?.api_key_masked || '',
    api_key_count: config?.api_key_count || 0,
    api_key_masks: Array.isArray(config?.api_key_masks) ? [...config.api_key_masks] : [],
    api_key_statuses: Array.isArray(config?.api_key_statuses) ? [...config.api_key_statuses] : [],
    touched: false,
  }
}

/** Builds per-engine drafts from a config response; older backends only return the active engine. */
export function moderationEngineDraftsFromConfig(
  config: ContentModerationConfig,
  normalizeThresholds: (raw: Record<string, number> | undefined) => Record<string, number>,
): Record<ModerationEngine, ModerationEngineDraft> {
  const active = normalizeModerationEngine(config.engine)
  const engines: ModerationEngine[] = ['openai', 'typesafe']
  const drafts = {} as Record<ModerationEngine, ModerationEngineDraft>
  for (const engine of engines) {
    const source = engine === active ? config : config.engine_configs?.[engine]
    drafts[engine] = moderationEngineDraftFromConfig(engine, source, normalizeThresholds)
  }
  return drafts
}

export function captureModerationEngineDraft<T extends Omit<ModerationEngineDraft, 'touched'>>(
  form: T,
  previous: ModerationEngineDraft,
): ModerationEngineDraft {
  return {
    base_url: form.base_url,
    model: form.model,
    proxy_id: form.proxy_id,
    timeout_ms: form.timeout_ms,
    retry_count: form.retry_count,
    thresholds: { ...form.thresholds },
    api_keys_text: form.api_keys_text,
    api_key_configured: form.api_key_configured,
    api_key_masked: form.api_key_masked,
    api_key_count: form.api_key_count,
    api_key_masks: [...form.api_key_masks],
    api_key_statuses: [...form.api_key_statuses],
    touched: previous.touched || draftDiffers(form, previous),
  }
}

export function restoreModerationEngineDraft<T extends Omit<ModerationEngineDraft, 'touched'>>(
  form: T,
  draft: ModerationEngineDraft,
) {
  form.base_url = draft.base_url
  form.model = draft.model
  form.proxy_id = draft.proxy_id
  form.timeout_ms = draft.timeout_ms
  form.retry_count = draft.retry_count
  form.thresholds = { ...draft.thresholds }
  form.api_keys_text = draft.api_keys_text
  form.api_key_configured = draft.api_key_configured
  form.api_key_masked = draft.api_key_masked
  form.api_key_count = draft.api_key_count
  form.api_key_masks = [...draft.api_key_masks]
  form.api_key_statuses = [...draft.api_key_statuses]
}

/** Payload for an inactive engine draft, or undefined when it was not edited. */
export function buildInactiveEnginePayload(
  draft: ModerationEngineDraft,
  parseKeys: (text: string) => string[],
  buildThresholds: (raw: Record<string, number>) => Record<string, number>,
): UpdateContentModerationEngineConfig | undefined {
  if (!draft.touched) return undefined
  const payload: UpdateContentModerationEngineConfig = {
    base_url: draft.base_url,
    model: draft.model,
    proxy_id: draft.proxy_id ?? 0,
    timeout_ms: Number(draft.timeout_ms) || 3000,
    retry_count: Number(draft.retry_count) || 0,
    thresholds: buildThresholds(draft.thresholds),
  }
  const keys = parseKeys(draft.api_keys_text)
  if (keys.length > 0) {
    payload.api_keys = keys
    payload.api_keys_mode = 'append'
  }
  return payload
}

function draftDiffers(form: Omit<ModerationEngineDraft, 'touched'>, previous: ModerationEngineDraft): boolean {
  return (
    form.base_url !== previous.base_url ||
    form.model !== previous.model ||
    form.proxy_id !== previous.proxy_id ||
    Number(form.timeout_ms) !== Number(previous.timeout_ms) ||
    Number(form.retry_count) !== Number(previous.retry_count) ||
    form.api_keys_text.trim() !== '' ||
    JSON.stringify(form.thresholds) !== JSON.stringify(previous.thresholds)
  )
}
