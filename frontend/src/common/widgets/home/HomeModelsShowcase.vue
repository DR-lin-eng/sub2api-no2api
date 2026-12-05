<script setup lang="ts">
import { computed, ref } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import { useI18n } from 'vue-i18n'

type ModelFilter = 'all' | 'coding' | 'media' | 'fast'

defineProps<{
  primaryCtaTo: RouteLocationRaw
  modelPlazaEnabled: boolean
}>()

const { t } = useI18n()

const activeFilter = ref<ModelFilter>('all')

const filterOptions = computed<Array<{ key: ModelFilter; label: string }>>(() => [
  { key: 'all', label: t('home.landing.models.filters.all') },
  { key: 'coding', label: t('home.landing.models.filters.coding') },
  { key: 'media', label: t('home.landing.models.filters.media') },
  { key: 'fast', label: t('home.landing.models.filters.fast') },
])

const modelCards = computed(() => [
  {
    id: 'claude',
    category: 'coding' as const,
    mark: 'Cl',
    gradient: 'from-orange-500 to-amber-600',
    name: t('home.landing.models.items.claude.name'),
    provider: t('home.landing.models.items.claude.provider'),
    badge: t('home.landing.models.items.claude.badge'),
    price: t('home.landing.models.items.claude.price'),
    desc: t('home.landing.models.items.claude.desc'),
  },
  {
    id: 'gpt',
    category: 'coding' as const,
    mark: 'GP',
    gradient: 'from-emerald-500 to-teal-600',
    name: t('home.landing.models.items.gpt.name'),
    provider: t('home.landing.models.items.gpt.provider'),
    badge: t('home.landing.models.items.gpt.badge'),
    price: t('home.landing.models.items.gpt.price'),
    desc: t('home.landing.models.items.gpt.desc'),
  },
  {
    id: 'gemini',
    category: 'fast' as const,
    mark: 'Ge',
    gradient: 'from-blue-500 to-indigo-600',
    name: t('home.landing.models.items.gemini.name'),
    provider: t('home.landing.models.items.gemini.provider'),
    badge: t('home.landing.models.items.gemini.badge'),
    price: t('home.landing.models.items.gemini.price'),
    desc: t('home.landing.models.items.gemini.desc'),
  },
  {
    id: 'image',
    category: 'media' as const,
    mark: 'IM',
    gradient: 'from-pink-500 to-rose-600',
    name: t('home.landing.models.items.image.name'),
    provider: t('home.landing.models.items.image.provider'),
    badge: t('home.landing.models.items.image.badge'),
    price: t('home.landing.models.items.image.price'),
    desc: t('home.landing.models.items.image.desc'),
  },
  {
    id: 'video',
    category: 'media' as const,
    mark: 'VD',
    gradient: 'from-violet-500 to-purple-600',
    name: t('home.landing.models.items.video.name'),
    provider: t('home.landing.models.items.video.provider'),
    badge: t('home.landing.models.items.video.badge'),
    price: t('home.landing.models.items.video.price'),
    desc: t('home.landing.models.items.video.desc'),
  },
  {
    id: 'fast',
    category: 'fast' as const,
    mark: 'AI',
    gradient: 'from-cyan-500 to-sky-600',
    name: t('home.landing.models.items.fast.name'),
    provider: t('home.landing.models.items.fast.provider'),
    badge: t('home.landing.models.items.fast.badge'),
    price: t('home.landing.models.items.fast.price'),
    desc: t('home.landing.models.items.fast.desc'),
  },
])

const visibleModels = computed(() =>
  activeFilter.value === 'all'
    ? modelCards.value
    : modelCards.value.filter((item) => item.category === activeFilter.value),
)
</script>

<template>
  <section
    id="models"
    class="border-t border-slate-200/70 bg-white py-16 dark:border-dark-800 dark:bg-dark-900/40 sm:py-20"
  >
    <div class="mx-auto max-w-6xl px-4 sm:px-6">
      <div class="flex flex-col items-start justify-between gap-4 sm:flex-row sm:items-end">
        <div class="min-w-0">
          <span class="text-xs font-semibold uppercase tracking-wider text-primary-600 dark:text-primary-400">
            {{ t('home.landing.models.eyebrow') }}
          </span>
          <h2 class="mt-1 text-2xl font-bold tracking-tight text-slate-900 dark:text-white sm:text-3xl">
            {{ t('home.landing.models.title') }}
          </h2>
          <p class="mt-2 text-sm text-slate-600 dark:text-slate-400">
            {{ t('home.landing.models.subtitle') }}
          </p>
        </div>

        <div
          class="flex max-w-full flex-wrap gap-1.5 rounded-xl bg-slate-100 p-1 dark:bg-dark-800/90"
          role="tablist"
        >
          <button
            v-for="option in filterOptions"
            :key="option.key"
            type="button"
            role="tab"
            :aria-selected="activeFilter === option.key"
            :data-testid="`model-filter-${option.key}`"
            :class="[
              'rounded-lg px-3 py-1.5 text-xs transition',
              activeFilter === option.key
                ? 'bg-white font-semibold text-slate-900 shadow-sm dark:bg-dark-700 dark:text-white'
                : 'font-medium text-slate-600 hover:text-slate-900 dark:text-slate-300 dark:hover:text-white'
            ]"
            @click="activeFilter = option.key"
          >
            {{ option.label }}
          </button>
        </div>
      </div>

      <div class="mt-8 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        <article
          v-for="model in visibleModels"
          :key="model.id"
          data-testid="home-model-card"
          class="group flex min-w-0 flex-col justify-between rounded-2xl border border-slate-200/80 bg-slate-50/70 p-5 transition hover:border-primary-300 hover:bg-white hover:shadow-md dark:border-dark-800 dark:bg-dark-900/70 dark:hover:border-primary-700/80 dark:hover:bg-dark-900"
        >
          <div>
            <div class="flex items-start justify-between gap-3">
              <div class="flex min-w-0 items-center gap-3">
                <div
                  :class="[
                    'flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-gradient-to-br text-xs font-extrabold text-white shadow-sm',
                    model.gradient
                  ]"
                >
                  {{ model.mark }}
                </div>
                <div class="min-w-0">
                  <h3 class="truncate text-sm font-bold text-slate-900 dark:text-white">
                    {{ model.name }}
                  </h3>
                  <span class="text-xs text-slate-500 dark:text-slate-400">
                    {{ model.provider }}
                  </span>
                </div>
              </div>
              <span class="shrink-0 rounded-full bg-primary-50 px-2.5 py-0.5 text-[11px] font-semibold text-primary-700 dark:bg-primary-950/60 dark:text-primary-300">
                {{ model.badge }}
              </span>
            </div>
            <p class="mt-3 text-xs leading-relaxed text-slate-600 dark:text-slate-400">
              {{ model.desc }}
            </p>
          </div>

          <div class="mt-4 flex items-center justify-between gap-2 border-t border-slate-200/70 pt-3 dark:border-dark-800">
            <span class="truncate text-xs font-semibold text-emerald-600 dark:text-emerald-400">
              {{ model.price }}
            </span>
            <router-link
              :to="primaryCtaTo"
              class="shrink-0 text-xs font-semibold text-primary-600 hover:underline dark:text-primary-400"
            >
              {{ t('home.landing.models.tryNow') }} &rarr;
            </router-link>
          </div>
        </article>
      </div>

      <div class="mt-8 text-center">
        <router-link
          v-if="modelPlazaEnabled"
          to="/model-plaza"
          data-testid="models-plaza-cta"
          class="inline-flex items-center gap-2 rounded-xl border border-slate-300 bg-white px-5 py-2.5 text-sm font-semibold text-slate-700 shadow-sm transition hover:border-primary-400 hover:text-primary-600 dark:border-dark-700 dark:bg-dark-900 dark:text-slate-200 dark:hover:border-primary-500 dark:hover:text-primary-400"
        >
          <span>{{ t('home.landing.models.viewAllPlaza') }}</span>
          <span aria-hidden="true">&rarr;</span>
        </router-link>
        <router-link
          v-else
          :to="primaryCtaTo"
          data-testid="models-start-cta"
          class="inline-flex items-center gap-2 rounded-xl border border-slate-300 bg-white px-5 py-2.5 text-sm font-semibold text-slate-700 shadow-sm transition hover:border-primary-400 hover:text-primary-600 dark:border-dark-700 dark:bg-dark-900 dark:text-slate-200 dark:hover:border-primary-500 dark:hover:text-primary-400"
        >
          <span>{{ t('home.landing.models.viewAllStart') }}</span>
          <span aria-hidden="true">&rarr;</span>
        </router-link>
      </div>
    </div>
  </section>
</template>
