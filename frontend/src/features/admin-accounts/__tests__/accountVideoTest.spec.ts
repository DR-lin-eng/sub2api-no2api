import { defineComponent, h } from 'vue'
import { mount, flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useAccountVideoTest } from '../presentation/composables/useAccountVideoTest'
import { setAccessToken, clearTokenMemory } from '@/core/networks/tokenStore'
import { accountVideoTestDatasource, type AccountVideoTestTask } from '../data/datasources/accountVideoTestDatasource'

const id = '11111111-1111-4111-8111-111111111111'
const provider = {
  reference_urls_only: true, min_images: 0, no_video_reference: false, min_duration: 4, max_duration: 15,
  resolution: '', max_images: 2, max_videos: 1, max_audios: 1, max_total_files: 3, max_prompt_chars: 40,
}
const task = (status: AccountVideoTestTask['status'] = 'queued'): AccountVideoTestTask => ({
  id, group_id: 7, model: 'movie', status, progress: status === 'completed' ? 100 : 0, duration: 4,
  resolution: '720p', aspect_ratio: '16:9', created_at: '2026-12-27T00:00:00Z', provider_task_id: 'job-1',
})
function setup(data?: Partial<typeof accountVideoTestDatasource>) {
  const source = {
    options: vi.fn().mockResolvedValue({ group_id: 7, groups: [{ id: 7, name: 'video' }], models: [
      { id: 'movie', limits: { video_provider: provider, note: 'One pinned supplier' } },
      { id: 'text-only', limits: { allow_upload: false, max_prompt_chars: 5 } },
    ] }),
    submit: vi.fn().mockResolvedValue(task()),
    status: vi.fn().mockResolvedValue(task('completed')),
    content: vi.fn().mockResolvedValue(new Blob(['MP4'], { type: 'video/mp4' })),
    ...data,
  }
  let controller!: ReturnType<typeof useAccountVideoTest>
  const wrapper = mount(defineComponent({
    setup() { controller = useAccountVideoTest(31, 80, 7, source); return () => h('div') },
  }))
  return { source, wrapper, get controller() { return controller } }
}
describe('manual video tests', () => {
  beforeEach(() => {
    sessionStorage.clear()
    setAccessToken('session')
    vi.spyOn(globalThis.crypto, 'randomUUID').mockReturnValue(id)
    vi.stubGlobal('URL', URL)
    URL.createObjectURL = vi.fn().mockReturnValue('blob:local-test')
    URL.revokeObjectURL = vi.fn()
  })
  afterEach(() => { vi.useRealTimers(); clearTokenMemory(); vi.restoreAllMocks(); vi.unstubAllGlobals() })

  it('requires a chosen model and charge confirmation and reuses the task when polling and previewing', async () => {
    const { controller: c, source, wrapper } = setup()
    await c.loadOptions()
    expect(c.model.value).toBe('')
    expect(c.canSubmit.value).toBe(false)
    c.model.value = 'movie'
    await flushPromises()
    c.prompt.value = 'lighthouse'
    await c.submit()
    expect(source.submit).not.toHaveBeenCalled()
    c.confirmed.value = true
    expect(c.canSubmit.value).toBe(true)
    await c.submit()
    await c.submit()
    expect(source.submit).toHaveBeenCalledTimes(1)
    expect(source.submit.mock.calls[0].slice(0, 2)).toEqual([31, id])
    expect(source.submit.mock.calls[0][2]).toMatchObject({ model: 'movie', confirm_charge: true, duration: 4, resolution: '720p' })
    expect(c.pendingID.value).toBe(id)
    c.stopPolling()
    await c.check()
    expect(source.status.mock.calls[0].slice(0, 2)).toEqual([31, id])
    expect(c.task.value?.status).toBe('completed')
    await c.loadPreview()
    expect(source.content.mock.calls[0].slice(0, 2)).toEqual([31, id])
    expect(c.preview.value).toBe('blob:local-test')
    c.newTest(false)
    expect(c.pendingID.value).toBe(id)
    c.newTest(true)
    expect(c.pendingID.value).toBe('')
    expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:local-test')
    expect(c.confirmed.value).toBe(false)
    wrapper.unmount()
  })

  it('retains the ID after a lost acknowledgement and a remounted panel only checks that same task', async () => {
    const failure = vi.fn().mockRejectedValue({ message: 'Network interrupted' })
    const first = setup({ submit: failure })
    const c = first.controller
    await c.loadOptions()
    c.model.value = 'movie'; await flushPromises()
    c.prompt.value = 'sea'; c.confirmed.value = true
    await c.submit()
    expect(c.error.value).toBe('Network interrupted')
    expect(c.pendingID.value).toBe(id)
    await c.submit()
    expect(failure).toHaveBeenCalledTimes(1)
    first.wrapper.unmount()
    const second = setup()
    second.controller.restore()
    await flushPromises()
    expect(second.source.status).toHaveBeenCalledWith(31, id, expect.any(AbortSignal))
    expect(second.source.submit).not.toHaveBeenCalled()
    expect(second.controller.restored.value).toBe(true)
    second.wrapper.unmount()
  })

  it('checks current reference counts, formats, minimums and prompt length before a paid request', async () => {
    const { controller: c, source, wrapper } = setup()
    await c.loadOptions()
    c.model.value = 'movie'; await flushPromises()
    c.prompt.value = 'sea'; c.confirmed.value = true
    c.references.value.image = 'https://cdn.example/a.mp4'
    expect(c.issue.value).toBe('references')
    c.references.value.image = ['a', 'b', 'c'].map(i => 'https://cdn.example/' + i + '.png').join('\n')
    expect(c.canSubmit.value).toBe(false)
    c.references.value.image = 'https://cdn.example/a.png'
    expect(c.confirmed.value).toBe(false)
    expect(c.issue.value).toBe('')
    c.confirmed.value = true
    expect(c.canSubmit.value).toBe(true)
    c.prompt.value = '🌄'.repeat(41)
    expect(c.issue.value).toBe('prompt')
    await c.submit()
    expect(source.submit).not.toHaveBeenCalled()
    c.model.value = 'text-only'; await flushPromises()
    c.prompt.value = 'sea'
    expect(c.issue.value).toBe('references')
    expect(c.references.value.image).toContain('a.png')
    expect(c.confirmed.value).toBe(false)
    wrapper.unmount()
  })

  it('never recreates a task when polling or preview download fails', async () => {
    const { controller: c, source, wrapper } = setup({
      status: vi.fn().mockRejectedValue({ message: 'Temporary lookup error' }),
      content: vi.fn().mockRejectedValue({ message: 'Download error' }),
    })
    await c.loadOptions()
    c.model.value = 'movie'; await flushPromises()
    c.prompt.value = 'sea'; c.confirmed.value = true; await c.submit()
    c.stopPolling()
    await c.check()
    expect(c.error.value).toBe('Temporary lookup error')
    expect(c.task.value?.status).toBe('queued')
    source.status.mockResolvedValue(task('completed'))
    await c.resume()
    await c.loadPreview()
    expect(c.previewError.value).toBe('Download error')
    expect(c.task.value?.status).toBe('completed')
    expect(source.submit).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })

  it('ignores late options and a completed request after the panel is disposed', async () => {
    let resolveOptions!: (v: unknown) => void
    const pending = new Promise(resolve => { resolveOptions = resolve })
    const { controller: c, wrapper } = setup({ options: vi.fn().mockReturnValue(pending) })
    const call = c.loadOptions()
    wrapper.unmount()
    resolveOptions({ group_id: 99, groups: [], models: [{ id: 'late' }] })
    await call
    expect(c.options.value.models).toEqual([])
  })

  it('uses the original test ID after a step-up challenge and returns to the draft on validation errors', async () => {
    const submit = vi.fn().mockRejectedValueOnce({ status: 403, reason: 'STEP_UP_REQUIRED' })
      .mockRejectedValueOnce({ status: 400, reason: 'VIDEO_TEST_INVALID', message: 'Invalid duration' })
    const { controller: c, wrapper } = setup({ submit })
    await c.loadOptions()
    c.model.value = 'movie'
    await flushPromises()
    c.prompt.value = 'sea'
    c.confirmed.value = true
    const pending = c.submit()
    await flushPromises()
    expect(c.stepUp.visible.value).toBe(true)
    c.stepUp.onVerified()
    await pending
    expect(submit.mock.calls.map(args => args[1])).toEqual([id, id])
    expect(c.error.value).toBe('Invalid duration')
    expect(c.pendingID.value).toBe('')
    expect(c.confirmed.value).toBe(false)
    expect(c.prompt.value).toBe('sea')
    wrapper.unmount()
  })

  it('retains the original draft when the operator cancels step-up', async () => {
    const submit = vi.fn().mockRejectedValue({ status: 403, reason: 'STEP_UP_REQUIRED' })
    const { controller: c, wrapper } = setup({ submit })
    await c.loadOptions()
    c.model.value = 'movie'
    await flushPromises()
    c.prompt.value = 'sea'
    c.confirmed.value = true
    const pending = c.submit()
    await flushPromises()
    c.stepUp.onCancel()
    await pending
    expect(submit).toHaveBeenCalledTimes(1)
    expect(c.prompt.value).toBe('sea')
    expect(c.pendingID.value).toBe('')
    expect(c.error.value).toBe('')
    wrapper.unmount()
  })

  it('loads a receipt supplied by the operator without submitting a generation', async () => {
    const { controller: c, source, wrapper } = setup()
    c.lookupID.value = 'not-a-test-id'
    await c.lookup()
    expect(source.status).not.toHaveBeenCalled()
    c.lookupID.value = id
    await c.lookup()
    expect(source.status).toHaveBeenCalledWith(31, id, expect.any(AbortSignal))
    expect(c.task.value?.status).toBe('completed')
    expect(source.submit).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('stops bounded polling and aborts work on unmount', async () => {
    vi.useFakeTimers()
    const { controller: c, source, wrapper } = setup({ status: vi.fn().mockResolvedValue(task('in_progress')) })
    await c.loadOptions()
    c.model.value = 'movie'
    await vi.advanceTimersByTimeAsync(1)
    c.prompt.value = 'sea'; c.confirmed.value = true
    await c.submit()
    for (let i = 0; i < 121; i++) await vi.advanceTimersByTimeAsync(3000)
    expect(c.stopped.value).toBe(true)
    expect(source.status.mock.calls.length).toBeLessThanOrEqual(120)
    expect(source.submit).toHaveBeenCalledTimes(1)
    wrapper.unmount()
    const before = source.status.mock.calls.length
    await vi.advanceTimersByTimeAsync(30000)
    expect(source.status).toHaveBeenCalledTimes(before)
  })
})
