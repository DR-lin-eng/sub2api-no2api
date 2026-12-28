import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useStepUp, isStepUpCancelled, isStepUpBlocked } from '@/common/composables/useStepUp'
import { safeSessionStorage } from '@/core/utils/safeStorage'
import { getSessionVersion } from '@/core/networks/tokenStore'
import { videoLinkFormatAllowed, type MediaFileKind } from '@/core/utils/videoReferenceFormats'
import { resolveMediaStudioModelLimits } from '@/features/media-studio/data/datasources/mediaStudioDatasource'
import {
  accountVideoTestDatasource, type AccountVideoTestOptions, type AccountVideoTestTask,
} from '../../data/datasources/accountVideoTestDatasource'

const testIDPattern = /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/

function newOperationID(): string {
  if (typeof crypto.randomUUID === 'function') return crypto.randomUUID()
  // Non-secure LAN admin origins can still supply getRandomValues.
  const bytes = crypto.getRandomValues(new Uint8Array(16))
  bytes[6] = (bytes[6] & 15) | 64
  bytes[8] = (bytes[8] & 63) | 128
  return Array.from(bytes, (b, i) => ([4, 6, 8, 10].includes(i) ? '-' : '') + b.toString(16).padStart(2, '0')).join('')
}

export function useAccountVideoTest(accountID: number, ownerID: number, initialGroup = 0, data = accountVideoTestDatasource, channelID?: number) {
  const stepUp = useStepUp()
  const ready = ref(false)
  const lookupID = ref('')
  const validLookup = computed(() => testIDPattern.test(lookupID.value.trim()))
  const extension = ref('mp4')
  const selectedGroup = ref(initialGroup)
  const options = ref<AccountVideoTestOptions>({ group_id: initialGroup, groups: [], models: [] })
  const model = ref('')
  const prompt = ref('')
  const duration = ref(4)
  const resolution = ref('720p')
  const ratio = ref('16:9')
  const references = ref({ image: '', video: '', audio: '' })
  const confirmed = ref(false)
  const task = ref<AccountVideoTestTask | null>(null)
  const pendingID = ref('')
  const submitting = ref(false)
  const loading = ref(false)
  const checking = ref(false)
  const previewing = ref(false)
  const error = ref('')
  const previewError = ref('')
  const preview = ref('')
  const restored = ref(false)
  const stopped = ref(false)
  const session = getSessionVersion()
  let live = true
  let serial = 0
  let optionSequence = 0
  let timer: ReturnType<typeof setTimeout> | undefined
  let polls = 0
  const requests = new Set<AbortController>()
  const storageKey = 'account-video-test:' + ownerID + ':' + accountID + ':' + (channelID ?? 'direct') + ':' + initialGroup
  const alive = () => live && session === getSessionVersion()
  const lines = (kind: MediaFileKind) => references.value[kind].split(/\r?\n/).map(v => v.trim()).filter(Boolean)
  const limits = computed(() => resolveMediaStudioModelLimits(options.value.models.find(item => item.id === model.value.trim())?.limits))
  const rawLimits = computed(() => options.value.models.find(item => item.id === model.value.trim())?.limits)
  const tiers = computed(() => limits.value.providerResolutions ?? (limits.value.fixedResolution ? [limits.value.fixedResolution] : ['480p', '720p', '1080p']))
  const ratios = computed(() => limits.value.aspectRatios ?? ['16:9', '9:16', '1:1', '4:3', '3:4', '21:9', '9:21'])
  const issue = computed(() => {
    const rule = limits.value
    if (!model.value.trim() || !prompt.value.trim()) return 'required'
    if (model.value.includes('*') || new TextEncoder().encode(model.value.trim()).length > 256) return 'settings'
    if (Array.from(prompt.value.trim()).length > rule.maxPromptChars) return 'prompt'
    if (rule.invalidDuration || rule.unsupportedResolution || !Number.isInteger(duration.value) ||
      duration.value < rule.duration.min || duration.value > rule.duration.max ||
      !tiers.value.includes(resolution.value) || !ratios.value.includes(ratio.value)) return 'settings'
    let count = 0
    const counts = { image: 0, video: 0, audio: 0 }
    for (const kind of ['image', 'video', 'audio'] as const) {
      const values = lines(kind)
      counts[kind] = values.length
      count += values.length
      if (values.length < rule.minFiles[kind] || values.length > rule.maxFiles[kind]) return 'references'
      for (const value of values) {
        try {
          const url = new URL(value)
          if (!rule.allowUpload || rawLimits.value?.reference_source === 'inline' || url.username || url.password ||
            !['http:', 'https:'].includes(url.protocol) || /[#\\\r\n]/.test(value) ||
            !videoLinkFormatAllowed(url, kind, rule.mimeTypes[kind])) return 'references'
        } catch { return 'references' }
      }
    }
    if (count > rule.maxTotalFiles || (rule.audioRequiresVisual && counts.audio > 0 && !counts.image && !counts.video)) return 'references'
    return ''
  })
  const canSubmit = computed(() => ready.value && confirmed.value && !issue.value && !pendingID.value && !loading.value && !submitting.value)
  function cancelPolling() { if (timer) clearTimeout(timer); timer = undefined }
  function clearPreview() { if (preview.value) URL.revokeObjectURL(preview.value); preview.value = ''; previewError.value = '' }
  function remember(id: string) {
    pendingID.value = id
    try { safeSessionStorage.setItem(storageKey, JSON.stringify({ id, at: Date.now() })) } catch { /* Server receipt remains recoverable by ID. */ }
  }
  function message(value: unknown) {
    if (value instanceof Error) return value.message
    if (value && typeof value === 'object' && 'message' in value) return String(value.message)
    return 'Request failed'
  }
  async function request<T>(run: (signal: AbortSignal) => Promise<T>) {
    const ctrl = new AbortController()
    requests.add(ctrl)
    try { return await run(ctrl.signal) } finally { requests.delete(ctrl) }
  }
  async function loadOptions() {
    const current = ++optionSequence
    loading.value = true
    ready.value = false
    confirmed.value = false
    error.value = ''
    try {
      const result = await request(signal => data.options(accountID, selectedGroup.value, signal, channelID))
      if (!alive() || current !== optionSequence) return
      options.value = result
      selectedGroup.value = result.group_id
      ready.value = true
    } catch (e) { if (alive() && current === optionSequence) error.value = message(e) }
    finally { if (alive() && current === optionSequence) loading.value = false }
  }
  watch(model, () => {
    confirmed.value = false
    const r = limits.value
    duration.value = Math.min(r.duration.max, Math.max(r.duration.min, 4))
    resolution.value = r.fixedResolution ?? (tiers.value.includes('720p') ? '720p' : tiers.value[0] ?? '720p')
    ratio.value = ratios.value[0] ?? '16:9'
  })
  watch([duration, resolution, ratio, prompt, references, selectedGroup], () => {
    confirmed.value = false
  }, { deep: true, flush: 'sync' })

  function schedule() {
    cancelPolling()
    if (!alive() || stopped.value || !task.value || !['queued', 'in_progress'].includes(task.value.status)) return
    if (++polls > 120) { stopped.value = true; return }
    timer = setTimeout(() => { timer = undefined; void check() }, 3000)
  }
  async function check() {
    if (!pendingID.value || checking.value || submitting.value || !alive()) return
    const current = serial
    checking.value = true
    error.value = ''
    try {
      const result = await request(signal => data.status(accountID, pendingID.value, signal))
      if (!alive() || serial !== current) return
      if (result.id !== pendingID.value) throw new Error('Video test identity mismatch')
      task.value = result
      schedule()
    } catch (e) { if (alive() && serial === current) { error.value = message(e); stopped.value = true } }
    finally { if (alive() && serial === current) checking.value = false }
  }
  async function submit() {
    if (!canSubmit.value || !alive()) return
    clearPreview()
    error.value = ''
    stopped.value = false
    polls = 0
    const id = newOperationID()
    // Store the ID before POST. A lost acknowledgement must only lead to GET.
    remember(id)
    submitting.value = true
    const current = ++serial
    try {
      const payload = {
        channel_id: channelID ?? options.value.channel_id,
        group_id: selectedGroup.value, model: model.value.trim(), prompt: prompt.value.trim(),
        duration: duration.value, resolution: resolution.value, aspect_ratio: ratio.value,
        images: lines('image'), videos: lines('video'), audios: lines('audio'), confirm_charge: true,
      }
      const result = await stepUp.run(() => {
        if (!alive() || current !== serial) throw new Error('Video test session changed')
        return request(signal => data.submit(accountID, id, payload, signal))
      })
      if (!alive() || current !== serial) return
      if (result.id !== id) throw new Error('Video test identity mismatch')
      task.value = result
      schedule()
    } catch (e) {
      if (!alive() || current !== serial) return
      const { status, reason } = (e ?? {}) as { status?: number; reason?: string }
      // An explicit validation/auth rejection occurred before supplier submission.
      // Keep the draft editable. Transport timeouts must keep the receipt ID.
      if (isStepUpCancelled(e) || isStepUpBlocked(e) || [400, 401, 403, 413, 422, 423, 429].includes(status ?? 0) ||
        reason === 'VIDEO_TEST_CHANNEL_CHANGED' || reason === 'STEP_UP_UNAVAILABLE') {
        pendingID.value = ''
        confirmed.value = false
        safeSessionStorage.removeItem(storageKey)
      }
      if (!isStepUpCancelled(e)) error.value = message(e)
      stopped.value = true
    } finally { if (alive() && current === serial) submitting.value = false }
  }
  async function loadPreview() {
    if (!pendingID.value || task.value?.status !== 'completed' || previewing.value || !alive()) return
    const current = serial
    previewing.value = true
    previewError.value = ''
    try {
      const blob = await request(signal => data.content(accountID, pendingID.value, signal))
      if (!alive() || serial !== current) return
      if (!blob.size || blob.size > 256 * 1024 * 1024 || !/^(video\/|application\/octet-stream$)/i.test(blob.type)) throw new Error('Invalid video content')
      clearPreview()
      extension.value = ({ 'video/webm': 'webm', 'video/quicktime': 'mov', 'video/ogg': 'ogv', 'video/mpeg': 'mpeg', 'video/x-matroska': 'mkv' } as Record<string, string>)[blob.type] ?? 'mp4'
      preview.value = URL.createObjectURL(blob)
    } catch (e) { if (alive() && current === serial) previewError.value = message(e) }
    finally { if (alive() && current === serial) previewing.value = false }
  }
  async function lookup() {
    if (!validLookup.value || checking.value || submitting.value || pendingID.value || !alive()) return
    ++serial
    const savedID = lookupID.value.trim()
    stopped.value = true
    pendingID.value = savedID
    await check()
    if (!alive()) return
    if (task.value) {
      remember(savedID)
      restored.value = true
    } else {
      pendingID.value = ''
    }
  }
  function stopPolling() { stopped.value = true; cancelPolling() }
  async function resume() { polls = 0; stopped.value = false; restored.value = false; await check() }
  function newTest(acknowledged: boolean) {
    if (pendingID.value && !acknowledged) return
    ++serial
    lookupID.value = ''
    cancelPolling()
    for (const ctrl of requests) ctrl.abort()
    clearPreview()
    task.value = null
    pendingID.value = ''
    submitting.value = checking.value = previewing.value = false
    confirmed.value = false
    restored.value = false
    error.value = ''
    safeSessionStorage.removeItem(storageKey)
    if (!ready.value) void loadOptions()
  }
  function restore() {
    try {
      const saved = JSON.parse(safeSessionStorage.getItem(storageKey) ?? 'null')
      if (saved && typeof saved.id === 'string' && testIDPattern.test(saved.id) && Date.now() - saved.at < 7 * 86400000) {
        pendingID.value = saved.id
        restored.value = true
        stopped.value = true
        void check()
      }
    } catch { /* No usable receipt in this browser session. */ }
  }
  onBeforeUnmount(() => {
    live = false
    ++serial
    ++optionSequence
    stepUp.onCancel()
    cancelPolling()
    for (const ctrl of requests) ctrl.abort()
    clearPreview()
  })
  return {
    selectedGroup, options, model, prompt, duration, resolution, ratio, references, confirmed, stepUp, ready, lookupID, validLookup, lookup, extension,
    task, pendingID, submitting, loading, checking, previewing, error, previewError, preview, restored, stopped,
    limits, tiers, ratios, issue, canSubmit, lines, loadOptions, submit, check, loadPreview, stopPolling, resume, newTest, restore,
  }
}
