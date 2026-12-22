<template>
  <section class="mx-auto flex w-full max-w-7xl flex-col gap-5 py-2 sm:py-4">
    <header class="flex flex-col gap-2 sm:flex-row sm:items-end sm:justify-between">
      <div>
        <h4 class="text-xl font-semibold tracking-tight text-gray-900 dark:text-white">{{ t('admin.modelProviders.chooseProvider') }}</h4>
        <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ hint }}</p>
      </div>
      <div
        v-if="current"
        class="inline-flex w-fit items-center gap-2 rounded-full border px-3 py-1 text-xs font-medium"
        :class="platformBadgeClass(current)"
      >
        <PlatformIcon :platform="current" size="xs" aria-hidden="true" />
        <span>{{ t('admin.modelProviders.current') }}: {{ currentPreset?.label ?? modelProviderLabel(t, current) }}</span>
      </div>
    </header>

    <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
      <div class="inline-flex w-fit rounded-full bg-gray-100 p-1 dark:bg-dark-900" :aria-label="t('admin.modelProviders.category')" role="group">
        <button
          v-for="filter in categories" :key="filter" type="button" :aria-pressed="category === filter"
          class="rounded-full px-3 py-1.5 text-sm font-medium focus-visible:outline-primary-500"
          :class="category === filter ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-white' : 'text-gray-600 hover:text-gray-900 dark:text-gray-400 dark:hover:text-white'"
          @click="category = filter"
        >{{ t(categoryKeys[filter]) }}</button>
      </div>
      <div class="relative sm:w-80">
        <Icon name="search" size="md" aria-hidden="true" class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-gray-400" />
        <input v-model="query" type="search" class="input pl-9" :placeholder="t('admin.modelProviders.search')" :aria-label="t('admin.modelProviders.search')" />
      </div>
    </div>

    <div v-if="matches.length" :data-tour="gridTour" class="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
      <button
        v-for="option in matches" :key="option.id" type="button" :data-testid="`account-platform-${option.id}`"
        class="group flex min-w-0 flex-col rounded-xl border p-4 text-left transition-all focus-visible:outline-primary-500 enabled:hover:border-primary-400 enabled:hover:bg-primary-50/50 disabled:cursor-default disabled:opacity-60 dark:enabled:hover:border-primary-500 dark:enabled:hover:bg-primary-900/15"
        :class="option.id === currentId ? 'border-primary-500 bg-primary-50/60 ring-2 ring-primary-500/25 dark:border-primary-400 dark:bg-primary-900/20 dark:ring-primary-400/25' : 'border-gray-200 bg-white dark:border-dark-600 dark:bg-dark-800'"
        :disabled="configured.includes(option.platform) && option.id !== currentId"
        @click="selectProvider(option)"
      >
        <span class="flex w-full items-center gap-3">
          <span :class="['grid h-9 w-9 shrink-0 place-items-center rounded-xl', platformBadgeLightClass(option.platform)]">
            <PlatformIcon :platform="option.platform" size="lg" aria-hidden="true" />
          </span>
          <span class="flex-1 font-semibold text-gray-900 dark:text-white">{{ option.label }}</span>
          <span
            v-if="option.id === currentId"
            class="rounded-full bg-primary-100 px-2 py-0.5 text-[11px] font-semibold text-primary-700 dark:bg-primary-900/50 dark:text-primary-300"
          >
            {{ t('admin.modelProviders.current') }}
          </span>
          <Icon v-else :name="configured.includes(option.platform) ? 'check' : 'chevronRight'" size="sm" class="text-gray-400 group-hover:text-primary-600" aria-hidden="true" />
        </span>
        <span class="mt-3 text-sm text-gray-600 dark:text-gray-300">{{ option.description }}</span>
        <span class="mt-auto pt-3 text-xs text-gray-500 dark:text-gray-400">
          {{ option.id === currentId ? t('admin.modelProviders.current') : configured.includes(option.platform) ? t('admin.modelProviders.configured') : t(categoryKeys[option.category]) }}
        </span>
      </button>
    </div>
    <div v-else class="rounded-xl border border-dashed border-gray-200 py-12 text-center dark:border-dark-600" role="status">
      <p class="text-sm text-gray-600 dark:text-gray-300">{{ t('admin.modelProviders.noMatches') }}</p>
      <button type="button" class="mt-2 text-sm font-medium text-primary-600 dark:text-primary-400" @click="clearFilters">{{ t('admin.modelProviders.clearFilters') }}</button>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import PlatformIcon from '@/common/widgets/icons/PlatformIcon.vue'
import { platformBadgeClass, platformBadgeLightClass } from '@/core/utils/platformColors'
import type { AccountPlatform } from '@/types'
import { modelProviderLabel, modelProviderPlatforms, providerCategories, type ModelProviderPreset, type ProviderCategory } from '@/core/constants/modelProviders'

const props = withDefaults(defineProps<{
  hint: string
  gridTour?: string
  current?: AccountPlatform | null
  configured?: AccountPlatform[]
  presets?: ModelProviderPreset[]
  currentPreset?: ModelProviderPreset
}>(), { current: null, configured: () => [], presets: () => [] })
const emit = defineEmits<{ select: [platform: AccountPlatform, preset?: ModelProviderPreset] }>()
const { t } = useI18n()
const categoryKeys = {
  all: 'admin.modelProviders.all',
  vendors: 'admin.modelProviders.vendors',
  platforms: 'admin.modelProviders.platforms',
} as const
const descriptionKeys = {
  anthropic: 'admin.modelProviders.descriptions.anthropic',
  openai: 'admin.modelProviders.descriptions.openai',
  gemini: 'admin.modelProviders.descriptions.gemini',
  antigravity: 'admin.modelProviders.descriptions.antigravity',
  grok: 'admin.modelProviders.descriptions.grok',
  kimi: 'admin.modelProviders.descriptions.kimi',
  zhipu: 'admin.modelProviders.descriptions.zhipu',
  deepseek: 'admin.modelProviders.descriptions.deepseek',
  minimax: 'admin.modelProviders.descriptions.minimax',
  ollama_cloud: 'admin.modelProviders.descriptions.ollama_cloud',
  opencode_go: 'admin.modelProviders.descriptions.opencode_go',
  command_code: 'admin.modelProviders.descriptions.command_code',
  cline: 'admin.modelProviders.descriptions.cline',
  typesafe: 'admin.modelProviders.descriptions.typesafe',
  multimodal: 'admin.modelProviders.descriptions.multimodal',
} satisfies Record<AccountPlatform, string>
const categories = ['all', 'vendors', 'platforms'] as const
const category = ref<ProviderCategory | 'all'>('all')
const query = ref('')
const currentId = computed(() => props.currentPreset?.id ?? props.current)
const providers = computed<ModelProviderPreset[]>(() => [
  ...modelProviderPlatforms.map(platform => ({
    id: platform,
    platform,
    label: modelProviderLabel(t, platform),
    description: t(descriptionKeys[platform]),
    category: providerCategories[platform],
  })),
  ...props.presets,
])

function selectProvider(option: ModelProviderPreset) {
  if (option.id === option.platform) emit('select', option.platform)
  else emit('select', option.platform, option)
}

const matches = computed(() => {
  const term = query.value.trim().toLowerCase()
  return providers.value.filter(option => {
    if (category.value !== 'all' && option.category !== category.value) return false
    const keywords = [option.id, option.label, option.description]
    return keywords.some(keyword => keyword.toLowerCase().includes(term))
  })
})

function clearFilters() {
  category.value = 'all'
  query.value = ''
}
</script>
