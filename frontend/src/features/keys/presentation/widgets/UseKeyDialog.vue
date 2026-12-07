<template>
  <BaseDialog
    :show="show"
    :title="t('keys.useKeyModal.title')"
    width="wide"
    @close="emit('close')"
  >
    <div class="space-y-4">
      <!-- Post-Create Ready Banner -->
      <div
        v-if="justCreated && apiKey"
        data-test="use-key-created-banner"
        class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-emerald-200 bg-emerald-50/80 px-4 py-3 dark:border-emerald-800/70 dark:bg-emerald-950/30"
      >
        <div class="flex min-w-0 items-center gap-2.5">
          <span class="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-emerald-500 text-white">
            <Icon name="check" size="xs" :stroke-width="2.5" />
          </span>
          <div class="min-w-0">
            <p class="text-xs font-semibold text-emerald-900 dark:text-emerald-200">
              {{ t('keys.useKeyModal.createdBannerTitle') }}
            </p>
            <p class="truncate font-mono text-[11px] text-emerald-700 dark:text-emerald-300">
              {{ apiKey }}
            </p>
          </div>
        </div>
        <button
          type="button"
          data-test="use-key-banner-copy"
          class="shrink-0 rounded-lg bg-emerald-600 px-3 py-1.5 text-xs font-semibold text-white transition hover:bg-emerald-700"
          @click="copyContent(apiKey, 'banner-key')"
        >
          {{ copiedKey === 'banner-key' ? t('keys.useKeyModal.copied') : t('keys.useKeyModal.copyApiKey') }}
        </button>
      </div>

      <!-- No Group Assigned Warning -->
      <div
        v-if="!platform"
        class="flex items-start gap-3 rounded-xl border border-yellow-200 bg-yellow-50 p-4 dark:border-yellow-800 dark:bg-yellow-900/20"
      >
        <svg class="mt-0.5 h-5 w-5 shrink-0 text-yellow-500" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="1.5">
          <path stroke-linecap="round" stroke-linejoin="round" d="M12 9v3.75m-9.303 3.376c-.866 1.5.217 3.374 1.948 3.374h14.71c1.73 0 2.813-1.874 1.948-3.374L13.949 3.378c-.866-1.5-3.032-1.5-3.898 0L2.697 16.126zM12 15.75h.007v.008H12v-.008z" />
        </svg>
        <div>
          <p class="text-sm font-medium text-yellow-800 dark:text-yellow-200">
            {{ t('keys.useKeyModal.noGroupTitle') }}
          </p>
          <p class="mt-1 text-sm text-yellow-700 dark:text-yellow-300">
            {{ t('keys.useKeyModal.noGroupDescription') }}
          </p>
        </div>
      </div>

      <!-- Platform-specific Content -->
      <template v-else>
        <p class="text-sm text-gray-600 dark:text-dark-300">
          {{ platformDescription }}
        </p>

        <!-- Client Tabs -->
        <div
          v-if="clientTabs.length"
          class="overflow-x-auto border-b border-gray-200 dark:border-dark-700"
        >
          <nav class="-mb-px flex min-w-max gap-4 sm:gap-5" aria-label="Client">
            <button
              v-for="tab in clientTabs"
              :key="tab.id"
              type="button"
              :data-test="`use-key-tab-${tab.id}`"
              :class="[
                'whitespace-nowrap border-b-2 px-1 py-2.5 text-sm font-medium transition-colors',
                activeClientTab === tab.id
                  ? 'border-primary-500 text-primary-600 dark:text-primary-400'
                  : 'border-transparent text-gray-500 hover:border-gray-300 hover:text-gray-700 dark:text-dark-400 dark:hover:text-gray-200'
              ]"
              @click="activeClientTab = tab.id"
            >
              <span class="flex items-center gap-1.5">
                <component :is="tab.icon" class="h-4 w-4" />
                {{ tab.label }}
              </span>
            </button>
          </nav>
        </div>

        <!-- Codex Authentication Mode -->
        <UseKeyCodexAuthCard
          v-if="showCodexAuthMode"
          v-model:auth-mode="codexAuthMode"
          v-model:remote-model-catalog="codexRemoteModelCatalog"
        />
        <div v-if="showCodexAuthMode" class="flex flex-wrap items-center gap-3">
          <button type="button" class="btn btn-secondary" :disabled="catalogDownloading" data-testid="codex-download-catalog" @click="downloadCodexCatalog">
            {{ t('keys.useKeyModal.openai.downloadCatalog') }}
          </button>
          <p v-if="catalogError" role="alert" class="text-sm text-red-600">{{ catalogError }}</p>
        </div>

        <!-- Sub-Tabs (OS/Shell for CLI, Language for SDK) -->
        <div
          v-if="currentSubTabs.length > 0"
          class="overflow-x-auto border-b border-gray-200 dark:border-dark-700"
        >
          <nav class="-mb-px flex min-w-max gap-4" aria-label="Tabs">
            <button
              v-for="tab in currentSubTabs"
              :key="tab.id"
              type="button"
              :data-test="`use-key-subtab-${tab.id}`"
              :class="[
                'whitespace-nowrap border-b-2 px-1 py-2 text-sm font-medium transition-colors',
                activeSubTab === tab.id
                  ? 'border-primary-500 text-primary-600 dark:text-primary-400'
                  : 'border-transparent text-gray-500 hover:border-gray-300 hover:text-gray-700 dark:text-dark-400 dark:hover:text-gray-200'
              ]"
              @click="selectSubTab(tab.id)"
            >
              <span class="flex items-center gap-1.5">
                <component :is="tab.icon" v-if="tab.icon" class="h-4 w-4" />
                {{ tab.label }}
              </span>
            </button>
          </nav>
        </div>

        <!-- GUI Clients Panel (Cherry Studio / Chatbox) -->
        <UseKeyGuiPanel
          v-if="activeClientTab === 'gui'"
          :cards="guiCards"
          :api-key="apiKey"
          :copied-key="copiedKey"
          @copy="copyContent"
        />

        <!-- IDE / Agent Panel (Cursor / Cline / Roo Code) -->
        <UseKeyIdePanel
          v-else-if="activeClientTab === 'ide'"
          :guides="ideGuides"
          :copied-key="copiedKey"
          @copy="copyContent"
        />

        <!-- Code Blocks (CLI / OpenCode / SDK) -->
        <UseKeyCodeBlocks
          v-else
          :files="currentFiles"
          :copied-key="copiedKey"
          @copy="copyContent"
        />

        <!-- Usage Note -->
        <div
          v-if="showPlatformNote"
          class="flex items-start gap-3 rounded-xl border border-blue-100 bg-blue-50/80 p-3 dark:border-blue-800/70 dark:bg-blue-900/20"
        >
          <Icon name="infoCircle" size="md" class="mt-0.5 shrink-0 text-blue-500" />
          <p class="text-xs leading-relaxed text-blue-700 dark:text-blue-300">
            {{ platformNote }}
          </p>
        </div>
      </template>
    </div>

    <template #footer>
      <div class="flex w-full items-center justify-between gap-3">
        <button
          v-if="apiKey && !justCreated"
          type="button"
          data-test="use-key-footer-copy-key"
          class="text-xs font-medium text-primary-600 transition hover:text-primary-700 dark:text-primary-400 dark:hover:text-primary-300"
          @click="copyContent(apiKey, 'footer-key')"
        >
          {{ copiedKey === 'footer-key' ? t('keys.useKeyModal.copied') : t('keys.useKeyModal.copyApiKey') }}
        </button>
        <div class="ml-auto">
          <button type="button" class="btn btn-secondary" @click="emit('close')">
            {{ t('common.close') }}
          </button>
        </div>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { fetchCodexModelsManifest } from '@/features/keys/data/datasources/codexCatalogDatasource'
import { computed, h, ref, watch, type Component } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/common/widgets/feedback/BaseDialog.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import { useClipboard } from '@/common/composables/useClipboard'
import {
  generateOpenCodeConfig,
  type OpenCodeProviderId
} from '@/features/keys/presentation/resolvers/openCodeConfigResolver'
import {
  normalizeGatewayBaseUrls,
  resolveCliFiles,
  type CodexAuthMode,
  type FileConfig
} from '@/features/keys/presentation/resolvers/cliConfigResolver'
import {
  resolveGuiImportCards,
  resolveIdeGuides,
  resolveSdkFiles,
  type SdkLanguage
} from '@/features/keys/presentation/resolvers/clientTemplatesResolver'
import UseKeyCodeBlocks from './UseKeyCodeBlocks.vue'
import UseKeyCodexAuthCard from './UseKeyCodexAuthCard.vue'
import UseKeyGuiPanel from './UseKeyGuiPanel.vue'
import UseKeyIdePanel from './UseKeyIdePanel.vue'
import type { GroupPlatform } from '@/types'

interface Props {
  show: boolean
  apiKey: string
  baseUrl: string
  platform: GroupPlatform | null
  claudeCodeOnly?: boolean
  allowMessagesDispatch?: boolean
  justCreated?: boolean
  siteName?: string
}

interface Emits {
  (e: 'close'): void
}

interface TabConfig {
  id: string
  label: string
  icon?: Component
}

const props = defineProps<Props>()
const emit = defineEmits<Emits>()

const { t } = useI18n()
const { copyToClipboard: clipboardCopy } = useClipboard()

const copiedKey = ref<string | null>(null)
const activeTab = ref<string>('unix')
const activeSdkLang = ref<SdkLanguage>('python')
const activeClientTab = ref<string>('claude')
const codexAuthMode = ref<CodexAuthMode>('legacy')
const codexRemoteModelCatalog = ref(false)
const catalogDownloading = ref(false)
const catalogError = ref('')
const downloadCodexCatalog = async () => {
  catalogDownloading.value = true
  catalogError.value = ''
  try {
    const content = await fetchCodexModelsManifest(props.baseUrl, props.apiKey)
    const url = URL.createObjectURL(new Blob([content], { type: 'application/json' }))
    const link = document.createElement('a')
    link.href = url
    link.download = 'models.json'
    link.click()
    URL.revokeObjectURL(url)
  } catch {
    catalogError.value = t('keys.useKeyModal.openai.downloadCatalogFailed')
  } finally {
    catalogDownloading.value = false
  }
}


const defaultClientTab = computed(() => {
  if (props.claudeCodeOnly) return 'claude'
  switch (props.platform) {
    case 'openai':
    case 'kimi':
    case 'zhipu':
    case 'deepseek':
    case 'minimax':
    case 'opencode_go':
    case 'command_code':
    case 'cline':
    case 'multimodal':
      return 'codex'
    case 'grok':
      return 'grok'
    case 'gemini':
      return 'gemini'
    case 'typesafe':
      return 'systemone'
    default:
      return 'claude'
  }
})

watch(() => [props.platform, props.claudeCodeOnly], () => {
  activeTab.value = 'unix'
  activeSdkLang.value = 'python'
  activeClientTab.value = defaultClientTab.value
  codexAuthMode.value = 'legacy'
  codexRemoteModelCatalog.value = false
}, { immediate: true })

watch(() => props.show, (show) => {
  if (show) {
    codexAuthMode.value = 'legacy'
    codexRemoteModelCatalog.value = false
  }
})

watch(activeClientTab, () => {
  activeTab.value = 'unix'
})

const makeIcon = (d: string, filled = false): Component => ({
  render() {
    return h(
      'svg',
      filled
        ? { fill: 'currentColor', viewBox: '0 0 24 24', class: 'w-4 h-4' }
        : { fill: 'none', stroke: 'currentColor', viewBox: '0 0 24 24', 'stroke-width': '1.5', class: 'w-4 h-4' },
      [h('path', filled ? { d } : { 'stroke-linecap': 'round', 'stroke-linejoin': 'round', d })]
    )
  }
})

const AppleIcon = makeIcon('M18.71 19.5c-.83 1.24-1.71 2.45-3.05 2.47-1.34.03-1.77-.79-3.29-.79-1.53 0-2 .77-3.27.82-1.31.05-2.3-1.32-3.14-2.53C4.25 17 2.94 12.45 4.7 9.39c.87-1.52 2.43-2.48 4.12-2.51 1.28-.02 2.5.87 3.29.87.78 0 2.26-1.07 3.81-.91.65.03 2.47.26 3.64 1.98-.09.06-2.17 1.28-2.15 3.81.03 3.02 2.65 4.03 2.68 4.04-.03.07-.42 1.44-1.38 2.83M13 3.5c.73-.83 1.94-1.46 2.94-1.5.13 1.17-.34 2.35-1.04 3.19-.69.85-1.83 1.51-2.95 1.42-.15-1.15.41-2.35 1.05-3.11z', true)
const WindowsIcon = makeIcon('M3 12V6.75l6-1.32v6.48L3 12zm17-9v8.75l-10 .15V5.21L20 3zM3 13l6 .09v6.81l-6-1.15V13zm7 .25l10 .15V21l-10-1.91v-5.84z', true)
const TerminalIcon = makeIcon('m6.75 7.5 3 2.25-3 2.25m4.5 0h3m-9 8.25h13.5A2.25 2.25 0 0 0 21 17.25V6.75A2.25 2.25 0 0 0 18.75 4.5H5.25A2.25 2.25 0 0 0 3 6.75v10.5A2.25 2.25 0 0 0 5.25 20.25Z')
const SparkleIcon = makeIcon('M9.813 15.904 9 18.75l-.813-2.846a4.5 4.5 0 0 0-3.09-3.09L2.25 12l2.846-.813a4.5 4.5 0 0 0 3.09-3.09L9 5.25l.813 2.846a4.5 4.5 0 0 0 3.09 3.09L15.75 12l-2.846.813a4.5 4.5 0 0 0-3.09 3.09Z')
const DesktopIcon = makeIcon('M9 17.25v1.007a3 3 0 0 1-.879 2.122L7.5 21h9l-.621-.621A3 3 0 0 1 15 18.257V17.25m6-12V15a2.25 2.25 0 0 1-2.25 2.25H5.25A2.25 2.25 0 0 1 3 15V5.25m18 0A2.25 2.25 0 0 0 18.75 3H5.25A2.25 2.25 0 0 0 3 5.25m18 0V12a2.25 2.25 0 0 1-2.25 2.25H5.25A2.25 2.25 0 0 1 3 12V5.25')
const CodeIcon = makeIcon('M17.25 6.75 22.5 12l-5.25 5.25m-10.5 0L1.5 12l5.25-5.25m7.5-3-4.5 16.5')
const PuzzleIcon = makeIcon('M14.25 6.087c0-.355.186-.676.401-.959.221-.29.349-.634.349-1.003 0-1.036-1.007-1.875-2.25-1.875s-2.25.84-2.25 1.875c0 .369.128.713.349 1.003.215.283.401.604.401.959v0a.64.64 0 0 1-.657.643 48.39 48.39 0 0 1-4.163-.3c.186 1.613.293 3.25.315 4.907a.656.656 0 0 1-.658.663v0c-.355 0-.676-.186-.959-.401a1.647 1.647 0 0 0-1.003-.349c-1.036 0-1.875 1.007-1.875 2.25s.84 2.25 1.875 2.25c.369 0 .713-.128 1.003-.349.283-.215.604-.401.959-.401v0c.31 0 .555.26.532.57a48.039 48.039 0 0 1-.642 5.056c1.518.19 3.058.309 4.616.354a.64.64 0 0 0 .657-.643v0c0-.355-.186-.676-.401-.959a1.647 1.647 0 0 1-.349-1.003c0-1.035 1.008-1.875 2.25-1.875 1.243 0 2.25.84 2.25 1.875 0 .369-.128.713-.349 1.003-.215.283-.4.604-.4.959v0c0 .333.277.599.61.58a48.1 48.1 0 0 0 5.427-.63 48.05 48.05 0 0 0 .582-4.717.532.532 0 0 0-.533-.57v0c-.355 0-.676.186-.959.401-.29.221-.634.349-1.003.349-1.035 0-1.875-1.007-1.875-2.25s.84-2.25 1.875-2.25c.37 0 .713.128 1.003.349.283.215.604.401.96.401v0a.656.656 0 0 0 .658-.663 48.422 48.422 0 0 0-.37-5.36c-1.886.342-3.81.574-5.766.689a.578.578 0 0 1-.61-.58v0Z')

const universalTabs = computed<TabConfig[]>(() => [
  { id: 'gui', label: t('keys.useKeyModal.cliTabs.guiClients'), icon: DesktopIcon },
  { id: 'ide', label: t('keys.useKeyModal.cliTabs.ideAgents'), icon: PuzzleIcon },
  { id: 'sdk', label: t('keys.useKeyModal.cliTabs.sdk'), icon: CodeIcon }
])

const clientTabs = computed((): TabConfig[] => {
  if (!props.platform) return []
  if (props.claudeCodeOnly) {
    return [{ id: 'claude', label: t('keys.useKeyModal.cliTabs.claudeCode'), icon: TerminalIcon }]
  }
  if (props.platform === 'typesafe') {
    return [{ id: 'systemone', label: 'System One API', icon: TerminalIcon }]
  }

  let cliTabs: TabConfig[]
  switch (props.platform) {
    case 'multimodal':
      cliTabs = [
        { id: 'codex', label: t('keys.useKeyModal.cliTabs.codexCli'), icon: TerminalIcon },
        { id: 'claude', label: t('keys.useKeyModal.cliTabs.claudeCode'), icon: TerminalIcon },
        { id: 'opencode', label: t('keys.useKeyModal.cliTabs.opencode'), icon: TerminalIcon }
      ]
      break
    case 'openai':
      cliTabs = [
        { id: 'codex', label: t('keys.useKeyModal.cliTabs.codexCli'), icon: TerminalIcon },
        { id: 'codex-ws', label: t('keys.useKeyModal.cliTabs.codexCliWs'), icon: TerminalIcon },
        { id: 'claude', label: t('keys.useKeyModal.cliTabs.claudeCode'), icon: TerminalIcon },
        { id: 'opencode', label: t('keys.useKeyModal.cliTabs.opencode'), icon: TerminalIcon }
      ]
      break
    case 'gemini':
      cliTabs = [
        { id: 'gemini', label: t('keys.useKeyModal.cliTabs.geminiCli'), icon: SparkleIcon },
        { id: 'claude', label: t('keys.useKeyModal.cliTabs.claudeCode'), icon: TerminalIcon },
        { id: 'codex', label: t('keys.useKeyModal.cliTabs.codexCli'), icon: TerminalIcon },
        { id: 'opencode', label: t('keys.useKeyModal.cliTabs.opencode'), icon: TerminalIcon }
      ]
      break
    case 'antigravity':
      cliTabs = [
        { id: 'claude', label: t('keys.useKeyModal.cliTabs.claudeCode'), icon: TerminalIcon },
        { id: 'codex', label: t('keys.useKeyModal.cliTabs.codexCli'), icon: TerminalIcon },
        { id: 'gemini', label: t('keys.useKeyModal.cliTabs.geminiCli'), icon: SparkleIcon },
        { id: 'opencode', label: t('keys.useKeyModal.cliTabs.opencode'), icon: TerminalIcon }
      ]
      break
    case 'grok':
      cliTabs = [
        { id: 'grok', label: t('keys.useKeyModal.cliTabs.grokCli'), icon: TerminalIcon },
        { id: 'claude', label: t('keys.useKeyModal.cliTabs.claudeCode'), icon: TerminalIcon },
        { id: 'codex', label: t('keys.useKeyModal.cliTabs.codexCli'), icon: TerminalIcon },
        { id: 'opencode', label: t('keys.useKeyModal.cliTabs.opencode'), icon: TerminalIcon }
      ]
      break
    default:
      cliTabs = [
        { id: 'claude', label: t('keys.useKeyModal.cliTabs.claudeCode'), icon: TerminalIcon },
        { id: 'codex', label: t('keys.useKeyModal.cliTabs.codexCli'), icon: TerminalIcon },
        { id: 'opencode', label: t('keys.useKeyModal.cliTabs.opencode'), icon: TerminalIcon }
      ]
  }
  return [...cliTabs, ...universalTabs.value]
})

const shellTabs: TabConfig[] = [
  { id: 'unix', label: 'macOS / Linux', icon: AppleIcon },
  { id: 'cmd', label: 'Windows CMD', icon: WindowsIcon },
  { id: 'powershell', label: 'PowerShell', icon: WindowsIcon }
]

const openaiTabs: TabConfig[] = [
  { id: 'unix', label: 'macOS / Linux', icon: AppleIcon },
  { id: 'windows', label: 'Windows', icon: WindowsIcon }
]

const sdkLangTabs: TabConfig[] = [
  { id: 'python', label: 'Python' },
  { id: 'node', label: 'Node.js / TypeScript' }
]

const showCodexAuthMode = computed(() =>
  props.platform !== 'grok' &&
  (activeClientTab.value === 'codex' || activeClientTab.value === 'codex-ws')
)

const currentSubTabs = computed<TabConfig[]>(() => {
  if (activeClientTab.value === 'sdk') return sdkLangTabs
  if (['opencode', 'gui', 'ide'].includes(activeClientTab.value)) return []
  if (['codex', 'codex-ws', 'grok'].includes(activeClientTab.value)) return openaiTabs
  return shellTabs
})

const activeSubTab = computed(() =>
  activeClientTab.value === 'sdk' ? activeSdkLang.value : activeTab.value
)

function selectSubTab(id: string) {
  if (activeClientTab.value === 'sdk') {
    activeSdkLang.value = id as SdkLanguage
  } else {
    activeTab.value = id
  }
}

const platformDescription = computed(() => {
  if (activeClientTab.value === 'gui') return t('keys.useKeyModal.gui.description')
  if (activeClientTab.value === 'ide') return t('keys.useKeyModal.ide.description')
  if (activeClientTab.value === 'sdk') return t('keys.useKeyModal.sdk.description')

  switch (props.platform) {
    case 'typesafe': return t('keys.useKeyModal.typesafe.description')
    case 'multimodal': return t('keys.useKeyModal.multimodal.description')
    case 'grok':
      if (activeClientTab.value === 'claude') return t('keys.useKeyModal.grok.claudeDescription')
      if (activeClientTab.value === 'codex') return t('keys.useKeyModal.grok.codexDescription')
      return t('keys.useKeyModal.grok.description')
    case 'gemini':
      if (activeClientTab.value === 'claude') return t('keys.useKeyModal.description')
      return t('keys.useKeyModal.gemini.description')
    case 'antigravity':
      if (activeClientTab.value === 'codex') return t('keys.useKeyModal.openai.description')
      return t('keys.useKeyModal.antigravity.description')
    default:
      return activeClientTab.value === 'codex' || activeClientTab.value === 'codex-ws'
        ? t('keys.useKeyModal.openai.description')
        : t('keys.useKeyModal.description')
  }
})

const platformNote = computed(() => {
  if (props.platform === 'multimodal') return t('keys.useKeyModal.multimodal.note')
  if (props.platform === 'gemini' && activeClientTab.value === 'codex') {
    return t('keys.useKeyModal.gemini.codexNote')
  }
  if (props.platform === 'openai' && activeClientTab.value === 'claude' && !props.allowMessagesDispatch) {
    return t('keys.useKeyModal.openai.messagesDispatchNote')
  }
  if (activeClientTab.value === 'gui') return t('keys.useKeyModal.gui.note')
  if (activeClientTab.value === 'ide') return t('keys.useKeyModal.ide.note')
  if (activeClientTab.value === 'sdk') return t('keys.useKeyModal.sdk.note')

  if (
    props.platform !== 'grok' &&
    props.platform !== 'typesafe' &&
    (activeClientTab.value === 'codex' || activeClientTab.value === 'codex-ws')
  ) {
    if (codexAuthMode.value === 'api-key') {
      return activeTab.value === 'windows'
        ? t('keys.useKeyModal.openai.apiKeyNoteWindows')
        : t('keys.useKeyModal.openai.apiKeyNote')
    }
    return activeTab.value === 'windows'
      ? t('keys.useKeyModal.openai.noteWindows')
      : t('keys.useKeyModal.openai.note')
  }

  switch (props.platform) {
    case 'typesafe': return t('keys.useKeyModal.typesafe.note')
    case 'openai':
      return t('keys.useKeyModal.note')
    case 'gemini':
      return activeClientTab.value === 'claude'
        ? t('keys.useKeyModal.note')
        : t('keys.useKeyModal.gemini.note')
    case 'antigravity':
      return activeClientTab.value === 'claude'
        ? t('keys.useKeyModal.antigravity.claudeNote')
        : t('keys.useKeyModal.antigravity.geminiNote')
    case 'grok':
      if (activeClientTab.value === 'claude') return t('keys.useKeyModal.grok.claudeNote')
      if (activeClientTab.value === 'codex') {
        return activeTab.value === 'windows'
          ? t('keys.useKeyModal.grok.codexNoteWindows')
          : t('keys.useKeyModal.grok.codexNote')
      }
      return activeTab.value === 'windows'
        ? t('keys.useKeyModal.grok.noteWindows')
        : t('keys.useKeyModal.grok.note')
    default:
      return t('keys.useKeyModal.note')
  }
})

const showPlatformNote = computed(() => activeClientTab.value !== 'opencode')

const templateInput = computed(() => ({
  platform: (props.platform || 'anthropic') as GroupPlatform,
  baseUrl: props.baseUrl || (typeof window !== 'undefined' ? window.location.origin : ''),
  apiKey: props.apiKey,
  providerName: props.siteName
}))

const guiCards = computed(() => resolveGuiImportCards(templateInput.value))
const ideGuides = computed(() => resolveIdeGuides(templateInput.value))

const createOpenCodeFile = (
  platform: OpenCodeProviderId,
  baseUrl: string,
  apiKey: string,
  pathLabel?: string
): FileConfig => generateOpenCodeConfig({
  platform,
  baseUrl,
  apiKey,
  pathLabel,
  hint: t('keys.useKeyModal.opencode.hint')
})

const currentFiles = computed((): FileConfig[] => {
  if (!props.platform) return []

  if (activeClientTab.value === 'sdk') {
    return resolveSdkFiles(templateInput.value, activeSdkLang.value)
  }

  if (activeClientTab.value === 'opencode') {
    const { apiBase, antigravityBase, antigravityGeminiBase, geminiBase } =
      normalizeGatewayBaseUrls(props.baseUrl)
    switch (props.platform) {
      case 'anthropic': return [createOpenCodeFile('anthropic', apiBase, props.apiKey)]
      case 'openai': return [createOpenCodeFile('openai', apiBase, props.apiKey)]
      case 'gemini': return [createOpenCodeFile('gemini', geminiBase, props.apiKey)]
      case 'antigravity':
        return [
          createOpenCodeFile('antigravity-claude', antigravityBase, props.apiKey, 'opencode.json (Claude)'),
          createOpenCodeFile('antigravity-gemini', antigravityGeminiBase, props.apiKey, 'opencode.json (Gemini)')
        ]
      case 'grok': return [createOpenCodeFile('grok', apiBase, props.apiKey)]
      default: return [createOpenCodeFile('openai', apiBase, props.apiKey)]
    }
  }

  return resolveCliFiles({
    platform: props.platform,
    clientTab: activeClientTab.value,
    shellTab: activeTab.value,
    baseUrl: props.baseUrl,
    apiKey: props.apiKey,
    codexAuthMode: codexAuthMode.value,
    codexRemoteModelCatalog: codexRemoteModelCatalog.value,
    t
  })
})

const copyContent = async (content: string, key: string) => {
  const success = await clipboardCopy(content, t('keys.copied'))
  if (success) {
    copiedKey.value = key
    setTimeout(() => {
      copiedKey.value = null
    }, 2000)
  }
}
</script>
