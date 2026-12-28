<template>
  <Teleport to="body">
    <div
      v-if="show && group"
      data-testid="plaza-quick-connect-drawer"
      class="fixed inset-0 z-50 flex justify-end bg-gray-950/45 backdrop-blur-[2px] transition-opacity"
      @click.self="$emit('close')"
    >
      <aside
        class="flex h-full w-full max-w-lg flex-col bg-white shadow-2xl dark:bg-dark-900"
        role="dialog"
        aria-modal="true"
        :aria-label="t('modelPlaza.quickConnect.title')"
      >
        <!-- Header -->
        <div class="flex items-start justify-between gap-3 border-b border-gray-200 px-5 py-4 dark:border-dark-700">
          <div class="min-w-0">
            <h2 class="text-base font-semibold text-gray-900 dark:text-white">
              {{ t('modelPlaza.quickConnect.title') }}
            </h2>
            <p class="mt-0.5 text-xs text-gray-500 dark:text-dark-400">
              {{ t('modelPlaza.quickConnect.subtitle') }}
            </p>
          </div>
          <button
            type="button"
            data-testid="plaza-quick-connect-close"
            class="rounded-lg p-1.5 text-gray-400 transition hover:bg-gray-100 hover:text-gray-700 dark:text-dark-400 dark:hover:bg-dark-800 dark:hover:text-gray-200"
            @click="$emit('close')"
          >
            <Icon name="x" size="sm" />
          </button>
        </div>

        <!-- Body -->
        <div class="flex-1 space-y-5 overflow-y-auto px-5 py-5">
          <!-- Selected group & model summary -->
          <div class="rounded-2xl border border-gray-200 bg-gray-50/70 p-4 dark:border-dark-700 dark:bg-dark-800/60">
            <div class="flex flex-wrap items-center gap-2">
              <GroupBadge
                :name="group.name"
                :platform="group.platform as GroupPlatform"
                :subscription-type="(group.subscription_type || 'standard') as SubscriptionType"
                :rate-multiplier="group.rate_multiplier"
                :user-rate-multiplier="group.user_rate_multiplier ?? null"
                :peak-rate-enabled="group.peak_rate_enabled"
                :peak-start="group.peak_start"
                :peak-end="group.peak_end"
                :peak-rate-multiplier="group.peak_rate_multiplier"
                always-show-rate
              />
              <span
                v-if="group.is_exclusive"
                class="inline-flex items-center gap-1 rounded-md bg-purple-50 px-2 py-0.5 text-xs font-medium text-purple-600 dark:bg-purple-900/30 dark:text-purple-300"
              >
                <Icon name="shield" size="xs" />
                {{ t('modelPlaza.badges.exclusive') }}
              </span>
              <span
                v-if="group.subscription_type === 'subscription'"
                class="inline-flex items-center rounded-md bg-violet-50 px-2 py-0.5 text-xs font-medium text-violet-600 dark:bg-violet-900/30 dark:text-violet-300"
              >
                {{ t('modelPlaza.badges.subscription') }}
              </span>
              <PlazaHealthBadge
                v-if="currentHealth"
                :status="currentHealth.status"
                size="sm"
                :success-rate="currentHealth.success_rate"
                :p50-ttft-ms="currentHealth.p50_ttft_ms"
              />
            </div>
            <p v-if="group.description" class="mt-2 text-xs leading-relaxed text-gray-600 dark:text-dark-300">
              {{ group.description }}
            </p>

            <!-- Degraded / Unhealthy alert with healthy alternative group switcher -->
            <div
              v-if="isCurrentUnhealthyOrDegraded"
              data-testid="plaza-quick-connect-health-alert"
              class="mt-3 rounded-xl border border-amber-200 bg-amber-50/90 p-3 text-xs dark:border-amber-500/30 dark:bg-amber-900/20"
            >
              <div class="font-semibold text-amber-800 dark:text-amber-300">
                {{ t('modelPlaza.quickConnect.healthAlertTitle') }}
              </div>
              <p class="mt-0.5 text-[11px] text-amber-700/90 dark:text-amber-200/80">
                {{ t('modelPlaza.quickConnect.healthAlertDesc') }}
              </p>
              <div v-if="healthyAlternatives.length > 0" class="mt-2.5 space-y-1.5">
                <div class="text-[10px] font-semibold uppercase tracking-wider text-amber-700/80 dark:text-amber-300/80">
                  {{ t('modelPlaza.quickConnect.healthyAlternatives') }}
                </div>
                <div
                  v-for="alt in healthyAlternatives"
                  :key="alt.group.id"
                  class="flex items-center justify-between gap-2 rounded-lg border border-emerald-200/80 bg-white px-2.5 py-1.5 dark:border-emerald-500/30 dark:bg-dark-900"
                >
                  <div class="flex min-w-0 flex-wrap items-center gap-1.5">
                    <span class="truncate font-semibold text-gray-900 dark:text-white">{{ alt.group.name }}</span>
                    <span class="font-mono text-[11px] font-bold text-primary-600 dark:text-primary-400">
                      {{ alt.group.user_rate_multiplier ?? alt.group.rate_multiplier }}x
                    </span>
                    <PlazaHealthBadge
                      :status="alt.health.status"
                      size="sm"
                      :success-rate="alt.health.success_rate"
                      :p50-ttft-ms="alt.health.p50_ttft_ms"
                      :show-label="false"
                    />
                  </div>
                  <button
                    type="button"
                    data-testid="plaza-quick-connect-switch-alt"
                    class="shrink-0 rounded-md bg-emerald-600 px-2 py-0.5 text-[11px] font-semibold text-white transition hover:bg-emerald-700"
                    @click="$emit('switchGroup', alt.group, alt.model)"
                  >
                    {{ t('modelPlaza.quickConnect.switchGroupAction') }}
                  </button>
                </div>
              </div>
            </div>
            <div
              v-if="effectiveModelName"
              class="mt-3 flex items-center justify-between gap-2 rounded-xl border border-gray-200/80 bg-white px-3 py-2 dark:border-dark-700 dark:bg-dark-900"
            >
              <div class="min-w-0">
                <div class="text-[11px] font-medium text-gray-400 dark:text-dark-400">
                  {{ t('modelPlaza.quickConnect.selectedModel') }}
                </div>
                <div class="truncate font-mono text-sm font-semibold text-gray-900 dark:text-white">
                  {{ effectiveModelName }}
                </div>
              </div>
              <button
                type="button"
                class="inline-flex shrink-0 items-center gap-1 rounded-lg border border-gray-200 px-2.5 py-1 text-xs font-medium text-gray-700 transition hover:bg-gray-50 dark:border-dark-700 dark:text-dark-200 dark:hover:bg-dark-800"
                @click="copyToClipboard(effectiveModelName)"
              >
                <Icon name="copy" size="xs" />
                {{ t('common.copy') }}
              </button>
            </div>
          </div>

          <!-- Step 1: Primary CTA -> Create API Key pre-bound to this group -->
          <div class="space-y-2.5">
            <div class="text-xs font-semibold uppercase tracking-wider text-gray-500 dark:text-dark-400">
              1. {{ t('modelPlaza.quickConnect.stepKey') }}
            </div>
            <RouterLink
              :to="createKeyRoute"
              data-testid="plaza-quick-connect-create-key"
              class="inline-flex w-full items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-primary-500 to-primary-600 px-4 py-2.5 text-sm font-semibold text-white shadow-md shadow-primary-500/20 transition hover:from-primary-600 hover:to-primary-700"
              @click="$emit('close')"
            >
              <Icon name="key" size="sm" />
              <span>
                {{
                  isAuthenticated
                    ? t('modelPlaza.quickConnect.createKeyForGroup', { group: group.name })
                    : t('modelPlaza.quickConnect.loginToCreateKey')
                }}
              </span>
            </RouterLink>
            <p class="text-xs text-gray-500 dark:text-dark-400">
              {{ t('modelPlaza.quickConnect.createKeyHint') }}
            </p>
          </div>

          <!-- Step 2: Copy-ready client snippets -->
          <div class="space-y-2.5">
            <div class="flex items-center justify-between gap-2">
              <div class="text-xs font-semibold uppercase tracking-wider text-gray-500 dark:text-dark-400">
                2. {{ t('modelPlaza.quickConnect.stepSnippet') }}
              </div>
              <div class="inline-flex rounded-lg bg-gray-100 p-0.5 text-xs dark:bg-dark-800">
                <button
                  v-for="tab in snippetTabs"
                  :key="tab.id"
                  type="button"
                  class="rounded-md px-2.5 py-1 font-medium transition"
                  :class="
                    activeTab === tab.id
                      ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-white'
                      : 'text-gray-500 hover:text-gray-800 dark:text-dark-400 dark:hover:text-gray-200'
                  "
                  @click="activeTab = tab.id"
                >
                  {{ tab.label }}
                </button>
              </div>
            </div>

            <p v-if="video" class="text-xs leading-5 text-gray-500 dark:text-dark-300">
              {{ t('modelPlaza.quickConnect.videoHint') }}
            </p>
            <div class="relative overflow-hidden rounded-xl border border-gray-200 bg-gray-950 text-gray-100 dark:border-dark-700">
              <div class="flex items-center justify-between border-b border-gray-800 px-3.5 py-2 text-[11px] text-gray-400">
                <span class="font-mono">{{ activeSnippetMeta }}</span>
                <button
                  type="button"
                  data-testid="plaza-quick-connect-copy-snippet"
                  class="inline-flex items-center gap-1 rounded-md bg-gray-800 px-2 py-1 text-xs font-medium text-gray-200 transition hover:bg-gray-700"
                  @click="copySnippet"
                >
                  <Icon :name="copied ? 'check' : 'copy'" size="xs" />
                  <span>{{ copied ? t('common.copied') : t('common.copy') }}</span>
                </button>
              </div>
              <pre class="overflow-x-auto p-3.5 font-mono text-xs leading-relaxed text-gray-100"><code>{{ activeSnippet }}</code></pre>
            </div>
          </div>
        </div>
      </aside>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import GroupBadge from '@/common/widgets/data/GroupBadge.vue'
import PlazaHealthBadge from './PlazaHealthBadge.vue'
import { useClipboard } from '@/common/composables/useClipboard'
import { useAppStore } from '@/core/stores/appStore'
import { useAuthStore } from '@/features/auth'
import type { GroupPlatform, SubscriptionType } from '@/types'
import type {
  ModelPlazaGroup,
  PlazaHealthSnapshot,
  PlazaModel,
  PlazaModelHealth
} from '../../data/datasources/modelPlazaDatasource'
import { lookupGroupHealth, lookupModelHealth } from '../utils/plazaHealth'
import { supportsVideo } from '../utils/plazaPricing'

const props = defineProps<{
  show: boolean
  group: ModelPlazaGroup | null
  model?: PlazaModel | null
  allGroups?: ModelPlazaGroup[]
  health?: PlazaHealthSnapshot | null
}>()

const emit = defineEmits<{
  close: []
  switchGroup: [group: ModelPlazaGroup, model: PlazaModel]
}>()

const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const { copyToClipboard } = useClipboard()

type SnippetTab = 'curl' | 'claude_code' | 'codex'
const activeTab = ref<SnippetTab>('curl')
const copied = ref(false)

const isAuthenticated = computed(() => authStore.isAuthenticated)

const selectedModel = computed(() => props.model ?? props.group?.models?.[0])
const effectiveModelName = computed(() => selectedModel.value?.name || '')
const video = computed(() => !!selectedModel.value && supportsVideo(selectedModel.value))

const currentHealth = computed<PlazaModelHealth | null>(() => {
  if (!props.health || !props.group) return null
  if (effectiveModelName.value) {
    const mh = lookupModelHealth(props.health, props.group.id, effectiveModelName.value)
    if (mh) return mh
  }
  const gh = lookupGroupHealth(props.health, props.group.id)
  if (!gh) return null
  return {
    status: gh.status,
    success_rate: gh.success_rate,
    p50_ttft_ms: gh.p50_ttft_ms,
    p95_ttft_ms: null,
    avg_tps: null,
    avg_duration_ms: null,
    sample_count: gh.sample_count,
    window_used: gh.window_used,
    buckets_6h: gh.buckets_6h
  }
})

const isCurrentUnhealthyOrDegraded = computed(
  () => currentHealth.value?.status === 'unhealthy' || currentHealth.value?.status === 'degraded'
)

const healthyAlternatives = computed(() => {
  if (!props.health || !props.group || !effectiveModelName.value || !props.allGroups?.length) {
    return []
  }
  const targetKey = effectiveModelName.value.trim().toLowerCase()
  const out: Array<{ group: ModelPlazaGroup; model: PlazaModel; health: PlazaModelHealth }> = []
  for (const g of props.allGroups) {
    if (g.id === props.group.id) continue
    if (g.subscription_type === 'subscription') continue
    const matched = g.models.find((m) => m.name.trim().toLowerCase() === targetKey)
    if (!matched) continue
    const mh = lookupModelHealth(props.health, g.id, matched.name)
    if (mh?.status === 'healthy') {
      out.push({ group: g, model: matched, health: mh })
    }
  }
  return out
    .sort((a, b) => {
      const ra = a.group.user_rate_multiplier ?? a.group.rate_multiplier
      const rb = b.group.user_rate_multiplier ?? b.group.rate_multiplier
      if (ra !== rb) return ra - rb
      return (a.health.p50_ttft_ms ?? Number.POSITIVE_INFINITY) - (b.health.p50_ttft_ms ?? Number.POSITIVE_INFINITY)
    })
    .slice(0, 3)
})

const effectivePlatform = computed(() => {
  return props.model?.platform || props.group?.platform || 'openai'
})

const baseUrl = computed(() => {
  const configured = appStore.cachedPublicSettings?.api_base_url?.trim()
  if (configured) return configured.replace(/\/+$/, '')
  if (typeof window !== 'undefined' && window.location?.origin) {
    return window.location.origin
  }
  return 'https://api.example.com'
})

const createKeyRoute = computed(() => {
  if (!props.group) return '/keys'
  const target = {
    path: '/keys',
    query: { action: 'create', group_id: String(props.group.id) }
  }
  if (isAuthenticated.value) return target
  return {
    path: '/login',
    query: { redirect: `/keys?action=create&group_id=${props.group.id}` }
  }
})

const tabs: Array<{ id: SnippetTab; label: string }> = [
  { id: 'curl', label: 'cURL' },
  { id: 'claude_code', label: 'Claude Code' },
  { id: 'codex', label: 'Codex / OpenAI' }
]
const snippetTabs = computed(() => video.value ? tabs.slice(0, 1) : tabs)

watch(
  () => [props.show, effectivePlatform.value, video.value] as const,
  ([visible, plat, isVideo]) => {
    if (!visible) return
    copied.value = false
    if (isVideo) {
      activeTab.value = 'curl'
    } else if (plat === 'anthropic') {
      activeTab.value = 'claude_code'
    } else if (plat === 'openai') {
      activeTab.value = 'codex'
    } else {
      activeTab.value = 'curl'
    }
  }
)

const activeSnippetMeta = computed(() => {
  if (video.value) return 'POST /v1/videos/generations'
  if (activeTab.value === 'claude_code') return 'Shell · Claude Code'
  if (activeTab.value === 'codex') return 'Shell · OpenAI / Codex'
  return effectivePlatform.value === 'anthropic' ? 'POST /v1/messages' : 'POST /v1/chat/completions'
})

const activeSnippet = computed(() => {
  const modelId = effectiveModelName.value || 'claude-sonnet-4-6'
  const url = baseUrl.value

  if (video.value) {
    const payload = JSON.stringify({
      model: modelId,
      prompt: t('modelPlaza.quickConnect.videoPrompt'),
      duration: 5,
      resolution: '720p',
      aspect_ratio: '16:9'
    }, null, 2)
    const quote = (value: string) => `'${value.replace(/'/g, "'\\''")}'`
    return [
      `curl ${quote(url + '/v1/videos/generations')} \\`,
      '  -H "Authorization: Bearer sk-your-api-key" \\',
      '  -H "Content-Type: application/json" \\',
      `  -d ${quote(payload)}`
    ].join('\n')
  }

  if (activeTab.value === 'claude_code') {
    return [
      `export ANTHROPIC_BASE_URL="${url}"`,
      `export ANTHROPIC_AUTH_TOKEN="sk-your-api-key"`,
      `claude --model "${modelId}"`
    ].join('\n')
  }

  if (activeTab.value === 'codex') {
    return [
      `export OPENAI_BASE_URL="${url}/v1"`,
      `export OPENAI_API_KEY="sk-your-api-key"`,
      `codex --model "${modelId}"`
    ].join('\n')
  }

  if (effectivePlatform.value === 'anthropic') {
    return [
      `curl "${url}/v1/messages" \\`,
      `  -H "x-api-key: sk-your-api-key" \\`,
      `  -H "anthropic-version: 2023-06-01" \\`,
      `  -H "content-type: application/json" \\`,
      `  -d '{`,
      `    "model": "${modelId}",`,
      `    "max_tokens": 1024,`,
      `    "messages": [{"role": "user", "content": "Hello"}]`,
      `  }'`
    ].join('\n')
  }

  return [
    `curl "${url}/v1/chat/completions" \\`,
    `  -H "Authorization: Bearer sk-your-api-key" \\`,
    `  -H "Content-Type: application/json" \\`,
    `  -d '{`,
    `    "model": "${modelId}",`,
    `    "messages": [{"role": "user", "content": "Hello"}]`,
    `  }'`
  ].join('\n')
})

async function copySnippet() {
  const ok = await copyToClipboard(activeSnippet.value)
  if (ok) {
    copied.value = true
    setTimeout(() => {
      copied.value = false
    }, 1500)
  }
}

function onKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape' && props.show) {
    emit('close')
  }
}

onMounted(() => document.addEventListener('keydown', onKeydown))
onUnmounted(() => document.removeEventListener('keydown', onKeydown))
</script>
