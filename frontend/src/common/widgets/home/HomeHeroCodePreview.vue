<script setup lang="ts">
import { computed, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'

type CodeTabId = 'claude' | 'codex' | 'python' | 'image'

const props = defineProps<{
  apiBaseUrl: string
}>()

const { t } = useI18n()

const activeTab = ref<CodeTabId>('claude')
const copied = ref(false)
let copyTimer: ReturnType<typeof setTimeout> | null = null

const normalizedBaseUrl = computed(() => {
  const configured = props.apiBaseUrl?.trim()
  if (configured) return configured.replace(/\/+$/, '')
  if (typeof window !== 'undefined' && window.location?.origin && window.location.origin !== 'null') {
    return window.location.origin.replace(/\/+$/, '')
  }
  return 'https://api.example.com'
})

const tabs = computed<Array<{
  id: CodeTabId
  label: string
  footnote: string
  code: string
}>>(() => {
  const baseUrl = normalizedBaseUrl.value
  return [
    {
      id: 'claude',
      label: t('home.landing.codePreview.tabs.claude'),
      footnote: t('home.landing.codePreview.footnotes.claude'),
      code: `# 1. Set gateway endpoint & API key\nexport ANTHROPIC_BASE_URL="${baseUrl}"\nexport ANTHROPIC_AUTH_TOKEN="sk-sub2api-xxxxxxxx"\n\n# 2. Launch Claude Code with auto-failover\nclaude`,
    },
    {
      id: 'codex',
      label: t('home.landing.codePreview.tabs.codex'),
      footnote: t('home.landing.codePreview.footnotes.codex'),
      code: `# ~/.codex/config.toml\nmodel_provider = "sub2api"\n\n[model_providers.sub2api]\nname = "Sub2API"\nbase_url = "${baseUrl}/v1"\nenv_key = "SUB2API_KEY"`,
    },
    {
      id: 'python',
      label: t('home.landing.codePreview.tabs.python'),
      footnote: t('home.landing.codePreview.footnotes.python'),
      code: `from openai import OpenAI\n\nclient = OpenAI(\n    base_url="${baseUrl}/v1",\n    api_key="sk-sub2api-xxxxxxxx",\n)\nres = client.chat.completions.create(\n    model="claude-sonnet-4-5",\n    messages=[{"role": "user", "content": "Hello!"}]\n)`,
    },
    {
      id: 'image',
      label: t('home.landing.codePreview.tabs.image'),
      footnote: t('home.landing.codePreview.footnotes.image'),
      code: `curl -X POST ${baseUrl}/v1/images/generations \\\n  -H "Authorization: Bearer sk-sub2api-xxxxxxxx" \\\n  -H "Content-Type: application/json" \\\n  -d '{\n    "model": "gpt-image-1",\n    "prompt": "Minimalist studio poster"\n  }'`,
    },
  ]
})

const currentTab = computed(
  () => tabs.value.find((tab) => tab.id === activeTab.value) ?? tabs.value[0],
)

function fallbackCopy(text: string): boolean {
  const textarea = document.createElement('textarea')
  textarea.value = text
  textarea.setAttribute('readonly', 'true')
  textarea.style.cssText = 'position:fixed;left:0;top:0;width:1px;height:1px;opacity:0;pointer-events:none'
  document.body.appendChild(textarea)
  textarea.focus({ preventScroll: true })
  textarea.select()
  try {
    return document.execCommand('copy')
  } catch {
    return false
  } finally {
    document.body.removeChild(textarea)
  }
}

async function copyCode() {
  const text = currentTab.value.code
  let success = false
  if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText && window.isSecureContext) {
    try {
      await navigator.clipboard.writeText(text)
      success = true
    } catch {
      success = fallbackCopy(text)
    }
  } else {
    success = fallbackCopy(text)
  }
  if (success) {
    copied.value = true
    if (copyTimer) clearTimeout(copyTimer)
    copyTimer = setTimeout(() => {
      copied.value = false
    }, 1500)
  }
}

onUnmounted(() => {
  if (copyTimer) {
    clearTimeout(copyTimer)
    copyTimer = null
  }
})
</script>

<template>
  <div class="terminal-container w-full min-w-0 max-w-full lg:max-w-[560px]">
    <div
      class="terminal-window w-full overflow-hidden rounded-2xl border border-slate-800 bg-slate-900 text-slate-100 shadow-2xl"
    >
      <!-- Window Header + Client Tabs -->
      <div class="flex flex-wrap items-center justify-between gap-2 border-b border-slate-800 bg-slate-950/70 px-3.5 py-2.5 sm:px-4 sm:py-3">
        <div class="hidden items-center gap-1.5 sm:flex" aria-hidden="true">
          <span class="h-2.5 w-2.5 rounded-full bg-rose-500/90" />
          <span class="h-2.5 w-2.5 rounded-full bg-amber-400/90" />
          <span class="h-2.5 w-2.5 rounded-full bg-emerald-500/90" />
        </div>

        <div class="flex min-w-0 flex-wrap items-center gap-1" role="tablist">
          <button
            v-for="tab in tabs"
            :key="tab.id"
            type="button"
            role="tab"
            :aria-selected="activeTab === tab.id"
            :data-testid="`hero-code-tab-${tab.id}`"
            :class="[
              'rounded-md px-2.5 py-1 text-xs font-medium transition',
              activeTab === tab.id
                ? 'bg-primary-500/20 text-primary-300'
                : 'text-slate-400 hover:bg-slate-800 hover:text-slate-200'
            ]"
            @click="activeTab = tab.id"
          >
            {{ tab.label }}
          </button>
        </div>

        <button
          type="button"
          data-testid="hero-code-copy"
          class="inline-flex shrink-0 items-center gap-1 rounded-md border border-slate-700 bg-slate-800/80 px-2.5 py-1 text-xs font-medium text-slate-300 transition hover:border-primary-500/50 hover:text-white"
          @click="copyCode"
        >
          <Icon :name="copied ? 'check' : 'copy'" size="xs" :class="copied ? 'text-emerald-400' : ''" />
          <span>{{ copied ? t('home.landing.codePreview.copied') : t('home.landing.codePreview.copy') }}</span>
        </button>
      </div>

      <!-- Code Content -->
      <div class="overflow-x-auto p-4 font-mono text-xs leading-relaxed sm:p-5 sm:text-[13px]">
        <pre data-testid="hero-code-display" class="whitespace-pre text-slate-200">{{ currentTab.code }}</pre>
      </div>

      <!-- Routing Footer -->
      <div class="flex flex-wrap items-center justify-between gap-2 border-t border-slate-800 bg-slate-950/60 px-4 py-2.5 text-[11px] text-slate-400">
        <div class="flex min-w-0 items-center gap-2">
          <span class="inline-block h-1.5 w-1.5 shrink-0 rounded-full bg-emerald-400" />
          <span class="truncate" data-testid="hero-code-footnote">{{ currentTab.footnote }}</span>
        </div>
        <span class="shrink-0 font-mono text-emerald-400">{{ t('home.landing.codePreview.statusReady') }}</span>
      </div>
    </div>
  </div>
</template>

<style scoped>
.terminal-window {
  box-shadow:
    0 24px 50px -12px rgba(15, 23, 42, 0.35),
    0 0 0 1px rgba(255, 255, 255, 0.08);
}

:global(.dark) .terminal-window {
  box-shadow:
    0 24px 60px -12px rgba(0, 0, 0, 0.65),
    0 0 0 1px rgba(45, 212, 191, 0.2),
    0 0 40px rgba(20, 184, 166, 0.08);
}
</style>
