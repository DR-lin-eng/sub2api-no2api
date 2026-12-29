<template>
  <BaseDialog
    :show="show"
    :title="videoGeneration ? t('admin.accounts.videoGeneration.title') : t('admin.accounts.testAccountConnection')"
    :width="videoGeneration ? 'medium' : 'normal'"
    @close="handleClose"
  >
    <div class="space-y-4">
      <!-- Account Info Card -->
      <div
        v-if="account"
        class="flex items-center justify-between rounded-xl border border-gray-200 bg-gradient-to-r from-gray-50 to-gray-100 p-3 dark:border-dark-500 dark:from-dark-700 dark:to-dark-600"
      >
        <div class="flex items-center gap-3">
          <div
            class="flex h-10 w-10 items-center justify-center rounded-lg bg-gradient-to-br from-primary-500 to-primary-600"
          >
            <Icon name="play" size="md" class="text-white" :stroke-width="2" />
          </div>
          <div>
            <div class="font-semibold text-gray-900 dark:text-gray-100">{{ account.name }}</div>
            <div class="flex items-center gap-1.5 text-xs text-gray-500 dark:text-gray-400">
              <span
                class="rounded bg-gray-200 px-1.5 py-0.5 text-[10px] font-medium uppercase dark:bg-dark-500"
              >
                {{ account.type }}
              </span>
              <span>{{ t('admin.accounts.account') }}</span>
            </div>
          </div>
        </div>
        <span
          :class="[
            'rounded-full px-2.5 py-1 text-xs font-semibold',
            account.status === 'active'
              ? 'bg-green-100 text-green-700 dark:bg-green-500/20 dark:text-green-400'
              : 'bg-gray-100 text-gray-600 dark:bg-gray-700 dark:text-gray-400'
          ]"
        >
          {{ account.status }}
        </span>
      </div>

      <div v-if="mediaProbe" class="flex gap-2 rounded-lg bg-gray-100 p-1 dark:bg-dark-700" role="tablist">
        <button type="button" role="tab" :aria-selected="!videoGeneration" :disabled="status === 'connecting'" class="flex-1 rounded-md px-3 py-2 text-sm" :class="!videoGeneration ? 'bg-white shadow-sm dark:bg-dark-600' : ''" @click="videoGeneration = false">{{ t('admin.accounts.videoGeneration.connection') }}</button>
        <button type="button" role="tab" :aria-selected="videoGeneration" :disabled="status === 'connecting'" class="flex-1 rounded-md px-3 py-2 text-sm" :class="videoGeneration ? 'bg-white shadow-sm dark:bg-dark-600' : ''" data-testid="video-generation-tab" @click="videoGeneration = true">{{ t('admin.accounts.videoGeneration.title') }}</button>
      </div>
      <AccountVideoTestPanel v-if="show && mediaProbe && videoGeneration && account" :key="account.id" :account-id="account.id" />
      <template v-if="!videoGeneration">
      <p v-if="mediaProbe" class="input-hint" data-testid="media-probe-hint">
        {{ mediaProtocolFromCredentials(account?.credentials) === 'ark' ? t('admin.accounts.multimodal.probeArk') : mediaProtocolFromCredentials(account?.credentials) === 'third_party_video' ? t('admin.accounts.multimodal.videoTestHint') : t('admin.accounts.multimodal.probeRelay') }}
      </p>
      <div v-else class="space-y-1.5">
        <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
          {{ t('admin.accounts.selectTestModel') }}
        </label>
        <Select
          v-model="selectedModelId"
          :options="availableModels"
          :disabled="loadingModels || status === 'connecting'"
          value-key="id"
          label-key="display_name"
          creatable
          :creatable-prefix="t('admin.accounts.useCustomTestModel')"
          :placeholder="loadingModels ? t('common.loading') + '...' : t('admin.accounts.selectTestModel')"
        />
        <p v-if="!loadingModels && availableModels.length === 0" class="text-xs text-amber-600 dark:text-amber-400">
          {{ t('admin.accounts.emptyTestModelsHint') }}
        </p>
      </div>

      <GPTImageOutputFields v-if="supportsImageOutputOptions" v-model="imageOutput" :disabled="status === 'connecting'" />

      <div v-if="isOpenAIAccount && !supportsImageTest && !supportsVideoTest" class="space-y-1.5">
        <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
          {{ t('admin.accounts.openai.testMode') }}
        </label>
        <Select
          v-model="testMode"
          :options="openAITestModeOptions"
          :disabled="status === 'connecting'"
        />
      </div>

      <div v-if="!supportsVideoTest && (supportsImageTest || showTextPrompt)" class="space-y-1.5">
        <TextArea
          v-model="testPrompt"
          :label="supportsImageTest ? t('admin.accounts.imagePromptLabel') : t('admin.accounts.customPromptLabel')"
          :placeholder="supportsImageTest ? t('admin.accounts.imagePromptPlaceholder') : t('admin.accounts.customPromptPlaceholder')"
          :hint="supportsImageTest ? t('admin.accounts.imageTestHint') : t('admin.accounts.customPromptHint')"
          :disabled="status === 'connecting'"
          rows="3"
        />
      </div>

      <div
        v-if="supportsVideoTest"
        class="flex items-center gap-2 rounded-lg border border-amber-200 bg-amber-50 px-3 py-2.5 text-sm text-amber-800 dark:border-amber-500/30 dark:bg-amber-500/10 dark:text-amber-300"
      >
        <Icon name="infoCircle" size="sm" :stroke-width="2" />
        <span>{{ t('admin.accounts.videoTestUnsupported') }}</span>
      </div>

      <!-- Terminal Output -->
      <div class="group relative">
        <div
          ref="terminalRef"
          class="max-h-[240px] min-h-[120px] overflow-y-auto rounded-xl border border-gray-700 bg-gray-900 p-4 font-mono text-sm dark:border-gray-800 dark:bg-black"
        >
          <!-- Status Line -->
          <div v-if="status === 'idle'" class="flex items-center gap-2 text-gray-500">
            <Icon name="play" size="sm" :stroke-width="2" />
            <span>{{ t('admin.accounts.readyToTest') }}</span>
          </div>
          <div v-else-if="status === 'connecting'" class="flex items-center gap-2 text-yellow-400">
            <Icon name="refresh" size="sm" class="animate-spin" :stroke-width="2" />
            <span>{{ t('admin.accounts.connectingToApi') }}</span>
          </div>

          <!-- Output Lines -->
          <div v-for="(line, index) in outputLines" :key="index" :class="line.class">
            {{ line.text }}
          </div>

          <!-- Streaming Content -->
          <div v-if="streamingContent" class="text-green-400">
            {{ streamingContent }}<span class="animate-pulse">_</span>
          </div>

          <!-- Result Status -->
          <div
            v-if="status === 'success'"
            class="mt-3 flex items-center gap-2 border-t border-gray-700 pt-3 text-green-400"
          >
            <Icon name="check" size="sm" :stroke-width="2" />
            <span>{{ t('admin.accounts.testCompleted') }}</span>
          </div>
          <div
            v-else-if="status === 'error'"
            class="mt-3 flex items-center gap-2 border-t border-gray-700 pt-3 text-red-400"
          >
            <Icon name="x" size="sm" :stroke-width="2" />
            <span>{{ errorMessage }}</span>
          </div>
        </div>

        <!-- Copy Button -->
        <button
          v-if="outputLines.length > 0"
          @click="copyOutput"
          class="absolute right-2 top-2 rounded-lg bg-gray-800/80 p-1.5 text-gray-400 opacity-0 transition-all hover:bg-gray-700 hover:text-white group-hover:opacity-100"
          :title="t('admin.accounts.copyOutput')"
        >
          <Icon name="link" size="sm" :stroke-width="2" />
        </button>
      </div>

      <div v-if="generatedImages.length > 0" class="space-y-2">
        <div class="text-xs font-medium text-gray-600 dark:text-gray-300">
          {{ t('admin.accounts.imagePreview') }}
        </div>
        <div class="flex flex-wrap justify-center gap-3">
          <div
            v-for="(image, index) in generatedImages"
            :key="`${image.url}-${index}`"
            class="group/img relative cursor-pointer overflow-hidden rounded-xl border border-gray-200 bg-white shadow-sm transition hover:border-primary-300 hover:shadow-md dark:border-dark-500 dark:bg-dark-700"
            @click="previewImageUrl = image.url"
          >
            <img :src="image.url" :alt="`test-image-${index + 1}`" class="max-h-[360px] w-full object-contain" />
            <div class="absolute inset-0 flex items-center justify-center bg-black/0 transition-colors group-hover/img:bg-black/20">
              <Icon name="eye" size="lg" class="text-white opacity-0 drop-shadow-lg transition-opacity group-hover/img:opacity-100" :stroke-width="2" />
            </div>
            <div class="border-t border-gray-100 px-3 py-1.5 text-xs text-gray-500 dark:border-dark-500 dark:text-gray-300">
              {{ image.mimeType || 'image/*' }}
              <a :href="image.url" :download="`image-test-${index + 1}.${imageOutputExtension(image.mimeType)}`" class="ml-3 text-primary-600 hover:underline" @click.stop>{{ t('common.imageOutput.download') }}</a>
            </div>
          </div>
        </div>
      </div>

      <!-- Image Lightbox -->
      <Teleport to="body">
        <Transition name="fade">
          <div
            v-if="previewImageUrl"
            class="fixed inset-0 z-[100] flex items-center justify-center bg-black/80 p-4"
            @click.self="previewImageUrl = ''"
          >
            <button
              class="absolute right-4 top-4 rounded-full bg-black/50 p-2 text-white transition-colors hover:bg-black/70"
              @click="previewImageUrl = ''"
            >
              <Icon name="x" size="lg" :stroke-width="2" />
            </button>
            <img
              :src="previewImageUrl"
              alt="preview"
              class="max-h-[90vh] max-w-[90vw] rounded-lg object-contain shadow-2xl"
            />
          </div>
        </Transition>
      </Teleport>

      <!-- Test Info -->
      <div v-if="!mediaProbe" class="flex items-center justify-between px-1 text-xs text-gray-500 dark:text-gray-400">
        <div class="flex items-center gap-3">
          <span class="flex items-center gap-1">
            <Icon name="grid" size="sm" :stroke-width="2" />
            {{ t('admin.accounts.testModel') }}
          </span>
        </div>
        <span class="flex items-center gap-1">
          <Icon name="chat" size="sm" :stroke-width="2" />
          {{
            supportsImageTest
              ? t('admin.accounts.imageTestMode')
              : t('admin.accounts.testPrompt', { prompt: effectiveTestPrompt })
          }}
        </span>
      </div>
      </template>
    </div>

    <template #footer>
      <div class="flex justify-end gap-3">
        <button
          @click="handleClose"
          class="rounded-lg bg-gray-100 px-4 py-2 text-sm font-medium text-gray-700 transition-colors hover:bg-gray-200 dark:bg-dark-600 dark:text-gray-300 dark:hover:bg-dark-500"
        >
          {{ t('common.close') }}
        </button>
        <button
          v-if="!supportsVideoTest && !videoGeneration"
          @click="startTest"
          :disabled="testDisabled"
          :class="[
            'flex items-center gap-2 rounded-lg px-4 py-2 text-sm font-medium transition-all',
            testDisabled
              ? 'cursor-not-allowed bg-primary-400 text-white'
              : status === 'success'
                ? 'bg-green-500 text-white hover:bg-green-600'
                : status === 'error'
                  ? 'bg-orange-500 text-white hover:bg-orange-600'
                  : 'bg-primary-500 text-white hover:bg-primary-600'
          ]"
        >
          <Icon
            v-if="status === 'connecting'"
            name="refresh"
            size="sm"
            class="animate-spin"
            :stroke-width="2"
          />
          <Icon v-else-if="status === 'idle'" name="play" size="sm" :stroke-width="2" />
          <Icon v-else name="refresh" size="sm" :stroke-width="2" />
          <span>
            {{
              status === 'connecting'
                ? t('admin.accounts.testing')
                : status === 'idle'
                  ? t('admin.accounts.startTest')
                  : t('admin.accounts.retry')
            }}
          </span>
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, ref, watch, nextTick } from 'vue'
import { useI18n } from 'vue-i18n'
import { mediaProtocolFromCredentials } from '../seedance'
import BaseDialog from '@/common/widgets/feedback/BaseDialog.vue'
import AccountVideoTestPanel from './AccountVideoTestPanel.vue'
import Select from '@/common/widgets/forms/Select.vue'
import TextArea from '@/common/widgets/forms/TextArea.vue'
import GPTImageOutputFields from '@/common/widgets/forms/GPTImageOutputFields.vue'
import { supportsGPTImage26Output, imageOutputExtension, type GPTImageOutputOptions } from '@/core/utils/gptImageOutput'
import { Icon } from '@/common/widgets/icons'
import { useClipboard } from '@/common/composables/useClipboard'
import { buildApiUrl } from '@/core/networks/client'
import { ADMIN_UI_REQUEST_HEADER } from '@/core/networks/adminUIRequest'
import { getAccessToken } from '@/core/networks/tokenStore'
import { getAvailableModels } from '@/features/admin-accounts/data/datasources/adminAccountQueries'
import {
  isMediaStudioImageModel,
  isMediaStudioVideoModel
} from '@/features/custom-model-config/domain/services/modelCapabilityService'
import type { Account } from '@/types'
import type { ClaudeModel } from '@/features/admin-accounts/data/dtos/adminAccountDtos'
import { resolveOpenAIAccountTestModel } from '../openAIAccountTestModel'

const { t } = useI18n()
const { copyToClipboard } = useClipboard()
const imageOutput = ref<GPTImageOutputOptions>({})

interface OutputLine {
  text: string
  class: string
}

interface PreviewImage {
  url: string
  mimeType?: string
}

const props = defineProps<{
  show: boolean
  account: Account | null
}>()

const emit = defineEmits<{
  (e: 'close'): void
}>()

const terminalRef = ref<HTMLElement | null>(null)
const status = ref<'idle' | 'connecting' | 'success' | 'error'>('idle')
const outputLines = ref<OutputLine[]>([])
const streamingContent = ref('')
const errorMessage = ref('')
const availableModels = ref<ClaudeModel[]>([])
const selectedModelId = ref('')
const testPrompt = ref('')
const loadingModels = ref(false)
let abortController: AbortController | null = null
const generatedImages = ref<PreviewImage[]>([])
const previewImageUrl = ref('')
type OpenAITestMode = 'default' | 'responses' | 'chat_completions' | 'compact'

const testMode = ref<OpenAITestMode>('default')
const isOpenAIAccount = computed(() => props.account?.platform === 'openai')
const openAITestModeOptions = computed(() => {
  const options = [{ value: 'default', label: t('admin.accounts.openai.testModeDefault') }]
  if (props.account?.type === 'apikey') {
    options.push({ value: 'responses', label: t('admin.accounts.openai.testModeResponses') })
    options.push({
      value: 'chat_completions',
      label: t('admin.accounts.openai.testModeChatCompletions')
    })
  }
  options.push({ value: 'compact', label: t('admin.accounts.openai.testModeCompact') })
  return options
})
const prioritizedGeminiModels = ['gemini-3.1-flash-image', 'gemini-2.5-flash-image', 'gemini-3.5-flash', 'gemini-2.5-flash', 'gemini-2.5-pro', 'gemini-3-flash-preview', 'gemini-3-pro-preview', 'gemini-2.0-flash']
const supportsGeminiImageTest = computed(() => {
  const modelID = selectedModelId.value.toLowerCase()
  const isGeminiAccount =
    props.account?.platform === 'gemini' ||
    props.account?.platform === 'antigravity'
  if (!isGeminiAccount) return false

  return (
    (modelID.startsWith('gemini-') && modelID.includes('-image')) ||
    isMediaStudioImageModel(selectedModelId.value)
  )
})

const openAITestModel = computed(() => resolveOpenAIAccountTestModel(props.account, selectedModelId.value))
const supportsOpenAIImageTest = computed(() => isOpenAIAccount.value && isMediaStudioImageModel(openAITestModel.value))
const supportsImageOutputOptions = computed(() => supportsOpenAIImageTest.value && supportsGPTImage26Output(openAITestModel.value))

const supportsImageTest = computed(() => supportsGeminiImageTest.value || supportsOpenAIImageTest.value)
const videoGeneration = ref(false)
const mediaProbe = computed(() => props.account?.platform === 'multimodal')
const supportsVideoTest = computed(() => !mediaProbe.value && isMediaStudioVideoModel(selectedModelId.value))
const testDisabled = computed(() => status.value === 'connecting' || (!mediaProbe.value && !selectedModelId.value))
const showTextPrompt = computed(() => isOpenAIAccount.value && testMode.value !== 'compact')
const effectiveTestPrompt = computed(() => testPrompt.value.trim() || 'hi')

const sortTestModels = (models: ClaudeModel[]) => {
  const priorityMap = new Map(prioritizedGeminiModels.map((id, index) => [id, index]))

  return [...models].sort((a, b) => {
    const aPriority = priorityMap.get(a.id) ?? Number.MAX_SAFE_INTEGER
    const bPriority = priorityMap.get(b.id) ?? Number.MAX_SAFE_INTEGER
    if (aPriority !== bPriority) return aPriority - bPriority
    return 0
  })
}

const loadAvailableModels = async () => {
  if (!props.account) return
  if (mediaProbe.value) {
    selectedModelId.value = ''
    availableModels.value = []
    return
  }

  loadingModels.value = true
  selectedModelId.value = '' // Reset selection before loading
  try {
    const models = await getAvailableModels(props.account.id)
    availableModels.value = props.account.platform === 'gemini' || props.account.platform === 'antigravity'
      ? sortTestModels(models)
      : models
    // Default selection by platform
    if (availableModels.value.length > 0) {
      if (props.account.platform === 'gemini') {
        selectedModelId.value = availableModels.value[0].id
      } else {
        // Try to select Sonnet as default, otherwise use first model
        const sonnetModel = availableModels.value.find((m) => m.id.includes('sonnet'))
        selectedModelId.value = sonnetModel?.id || availableModels.value[0].id
      }
    }
  } catch (error) {
    console.error('Failed to load available models:', error)
    // Fallback to empty list
    availableModels.value = []
    selectedModelId.value = ''
  } finally {
    loadingModels.value = false
  }
}

const resetState = () => {
  status.value = 'idle'
  outputLines.value = []
  streamingContent.value = ''
  errorMessage.value = ''
  generatedImages.value = []
  previewImageUrl.value = ''
}

// Load available models when modal opens
watch(
  () => props.show,
  async (newVal, oldVal) => {
    if (newVal && props.account) {
      videoGeneration.value = false
      testPrompt.value = ''
      testMode.value = 'default'
      resetState()
      await loadAvailableModels()
    } else if (oldVal) {
      abortStream()
    }
  },
  { immediate: true }
)

watch(selectedModelId, () => {
  if (supportsImageTest.value && !testPrompt.value.trim()) {
    testPrompt.value = t('admin.accounts.imagePromptDefault')
  }
})

const handleClose = () => {
  abortStream()
  emit('close')
}

const abortStream = () => {
  if (abortController) {
    abortController.abort()
    abortController = null
  }
}

const addLine = (text: string, className: string = 'text-gray-300') => {
  outputLines.value.push({ text, class: className })
  scrollToBottom()
}

const scrollToBottom = async () => {
  await nextTick()
  if (terminalRef.value) {
    terminalRef.value.scrollTop = terminalRef.value.scrollHeight
  }
}

const startTest = async () => {
  if (videoGeneration.value || supportsVideoTest.value || !props.account || testDisabled.value) return

  resetState()
  status.value = 'connecting'
  addLine(t('admin.accounts.startingTestForAccount', { name: props.account.name }), 'text-blue-400')
  addLine(t('admin.accounts.testAccountTypeLabel', { type: props.account.type }), 'text-gray-400')
  addLine('', 'text-gray-300')

  abortStream()

  abortController = new AbortController()

  try {
    const requestBody: {
      model_id: string
      prompt: string
      mode?: OpenAITestMode
    } & GPTImageOutputOptions = {
      ...(supportsImageOutputOptions.value ? imageOutput.value : {}),
      model_id: selectedModelId.value,
      prompt: testMode.value === 'compact' && !supportsImageTest.value ? '' : testPrompt.value.trim()
    }
    if (isOpenAIAccount.value) {
      requestBody.mode = supportsImageTest.value ? 'default' : testMode.value
    }

    // Use the configured API base; EventSource does not support POST.
    const url = buildApiUrl(`/admin/accounts/${props.account.id}/test`)
    const accessToken = getAccessToken()
    if (!accessToken) {
      throw new Error('Authentication required')
    }

    // Use fetch with streaming for SSE since EventSource doesn't support POST
    const response = await fetch(url, {
      method: 'POST',
      headers: {
        Authorization: `Bearer ${accessToken}`,
        'Content-Type': 'application/json',
        [ADMIN_UI_REQUEST_HEADER]: '1'
      },
      body: JSON.stringify(requestBody),
      signal: abortController.signal
    })

    if (!response.ok) {
      throw new Error(`HTTP error! status: ${response.status}`)
    }

    const reader = response.body?.getReader()
    if (!reader) {
      throw new Error('No response body')
    }

    const decoder = new TextDecoder()
    let buffer = ''

    while (true) {
      const { done, value } = await reader.read()
      if (done) break

      buffer += decoder.decode(value, { stream: true })
      const lines = buffer.split('\n')
      buffer = lines.pop() || ''

      for (const line of lines) {
        if (line.startsWith('data: ')) {
          const jsonStr = line.slice(6).trim()
          if (jsonStr) {
            try {
              const event = JSON.parse(jsonStr)
              handleEvent(event)
            } catch (e) {
              console.error('Failed to parse SSE event:', e)
            }
          }
        }
      }
    }
  } catch (error: unknown) {
    if (error instanceof DOMException && error.name === 'AbortError') {
      status.value = 'idle'
      return
    }
    status.value = 'error'
    const msg = error instanceof Error ? error.message : 'Unknown error'
    errorMessage.value = msg
    addLine(`Error: ${msg}`, 'text-red-400')
  }
}

const handleEvent = (event: {
  type: string
  text?: string
  model?: string
  success?: boolean
  error?: string
  image_url?: string
  mime_type?: string
}) => {
  switch (event.type) {
    case 'test_start':
      if (mediaProbe.value) {
        addLine(t('admin.accounts.multimodal.probeRunning'), 'text-gray-400')
        break
      }
      addLine(t('admin.accounts.connectedToApi'), 'text-green-400')
      if (event.model) {
        addLine(t('admin.accounts.usingModel', { model: event.model }), 'text-cyan-400')
      }
      addLine(
        supportsImageTest.value
            ? t('admin.accounts.sendingImageRequest')
            : t('admin.accounts.sendingTestMessage', { prompt: effectiveTestPrompt.value }),
        'text-gray-400'
      )
      addLine('', 'text-gray-300')
      addLine(t('admin.accounts.response'), 'text-yellow-400')
      break

    case 'content':
      if (event.text) {
        streamingContent.value += mediaProbe.value ? t('admin.accounts.multimodal.probeSuccess') : event.text
        scrollToBottom()
      }
      break

    case 'image':
      if (event.image_url) {
        generatedImages.value.push({
          url: event.image_url,
          mimeType: event.mime_type
        })
        addLine(t('admin.accounts.imageReceived', { count: generatedImages.value.length }), 'text-purple-300')
      }
      break

    case 'status':
      if (event.text) {
        addLine(event.text, 'text-cyan-300')
      }
      break

    case 'test_complete':
      // Move streaming content to output lines
      if (streamingContent.value) {
        addLine(streamingContent.value, 'text-green-300')
        streamingContent.value = ''
      }
      if (event.success) {
        status.value = 'success'
      } else {
        status.value = 'error'
        errorMessage.value = event.error || 'Test failed'
      }
      break

    case 'error':
      status.value = 'error'
      errorMessage.value = event.error || 'Unknown error'
      if (streamingContent.value) {
        addLine(streamingContent.value, 'text-green-300')
        streamingContent.value = ''
      }
      break
  }
}

const copyOutput = () => {
  const text = outputLines.value.map((l) => l.text).join('\n')
  copyToClipboard(text, t('admin.accounts.outputCopied'))
}
</script>

<style>
.fade-enter-active,
.fade-leave-active {
  transition: opacity 0.2s ease;
}
.fade-enter-from,
.fade-leave-to {
  opacity: 0;
}
</style>
