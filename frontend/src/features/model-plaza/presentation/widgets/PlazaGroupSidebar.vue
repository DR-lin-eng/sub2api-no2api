<template>
  <div class="flex h-full flex-col" data-testid="plaza-group-sidebar">
    <!-- Sidebar mini group search -->
    <div class="border-b border-gray-100 p-2.5 dark:border-dark-700/60">
      <div class="relative">
        <Icon
          name="search"
          size="xs"
          class="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-gray-400 dark:text-dark-400"
        />
        <input
          v-model="sidebarSearch"
          type="text"
          data-testid="plaza-sidebar-search"
          :placeholder="t('modelPlaza.workbench.filterGroupsPlaceholder', { count: groups.length })"
          class="h-8 w-full rounded-lg border border-gray-200 bg-gray-50/80 pl-8 pr-7 text-xs text-gray-900 placeholder:text-gray-400 focus:border-teal-500 focus:bg-white focus:outline-none dark:border-dark-700 dark:bg-dark-800 dark:text-white dark:placeholder:text-dark-400"
        />
        <button
          v-if="sidebarSearch"
          type="button"
          class="absolute right-2 top-1/2 -translate-y-1/2 text-gray-400 hover:text-gray-600 dark:text-dark-400"
          @click="sidebarSearch = ''"
        >
          <Icon name="x" size="xs" />
        </button>
      </div>
    </div>

    <!-- Scrollable group list (grouped by platform when > 1 platform and not searching) -->
    <div class="flex-1 overflow-y-auto p-2 space-y-2">
      <div
        v-if="visibleGroups.length === 0"
        class="px-3 py-8 text-center text-xs text-gray-400 dark:text-dark-500"
      >
        {{ t('modelPlaza.workbench.noMatchingGroups') }}
      </div>

      <template v-else-if="groupedByPlatform.length > 1 && !sidebarSearch.trim()">
        <div
          v-for="section in groupedByPlatform"
          :key="section.platform"
          class="space-y-1"
        >
          <button
            type="button"
            class="flex w-full items-center justify-between rounded-lg px-2 py-1 text-[11px] font-semibold uppercase tracking-wider text-gray-500 transition hover:bg-gray-100 dark:text-dark-400 dark:hover:bg-dark-800"
            @click="togglePlatformCollapse(section.platform)"
          >
            <span class="inline-flex items-center gap-1.5">
              <PlatformIcon :platform="section.platform as GroupPlatform" size="xs" />
              <span>{{ platformLabel(section.platform) }}</span>
              <span class="font-mono text-[10px] text-gray-400">({{ section.groups.length }})</span>
            </span>
            <Icon
              name="chevronDown"
              size="xs"
              class="transition-transform"
              :class="collapsedPlatforms.has(section.platform) ? '-rotate-90' : ''"
            />
          </button>

          <div v-if="!collapsedPlatforms.has(section.platform)" class="space-y-1">
            <button
              v-for="g in section.groups"
              :key="g.id"
              type="button"
              :data-testid="`plaza-sidebar-group-${g.id}`"
              class="group flex w-full flex-col gap-1 rounded-xl border px-3 py-2 text-left transition"
              :class="groupItemClass(g.id)"
              @click="$emit('select', g.id)"
            >
              <div class="flex items-center justify-between gap-2">
                <span class="inline-flex min-w-0 items-center gap-1.5">
                  <PlazaHealthBadge
                    v-if="groupHealth(g.id)"
                    :status="groupHealth(g.id)!.status"
                    size="dot"
                    :success-rate="groupHealth(g.id)!.success_rate"
                    :p50-ttft-ms="groupHealth(g.id)!.p50_ttft_ms"
                  />
                  <span class="truncate text-xs font-semibold">
                    {{ g.name }}
                  </span>
                </span>
                <span
                  class="shrink-0 font-mono text-[11px] font-bold"
                  :class="activeGroupId === g.id ? 'text-teal-50' : 'text-teal-700 dark:text-teal-400'"
                >
                  {{ displayRate(g).rate }}x
                </span>
              </div>
              <div
                class="flex flex-wrap items-center gap-1.5 text-[11px]"
                :class="activeGroupId === g.id ? 'text-teal-100/90' : 'text-gray-500 dark:text-dark-400'"
              >
                <span class="font-mono">{{ t('modelPlaza.workbench.modelCount', { count: g.models.length }) }}</span>
                <span
                  v-if="g.is_exclusive"
                  class="rounded px-1 py-0.2 text-[10px] font-medium"
                  :class="activeGroupId === g.id ? 'bg-white/20 text-white' : 'bg-purple-50 text-purple-600 dark:bg-purple-900/30 dark:text-purple-300'"
                >
                  {{ t('modelPlaza.badges.exclusive') }}
                </span>
                <span
                  v-if="g.subscription_type === 'subscription'"
                  class="rounded px-1 py-0.2 text-[10px] font-medium"
                  :class="activeGroupId === g.id ? 'bg-white/20 text-white' : 'bg-violet-50 text-violet-600 dark:bg-violet-900/30 dark:text-violet-300'"
                >
                  {{ t('modelPlaza.badges.subscription') }}
                </span>
                <span
                  v-if="hasPeakActive(g)"
                  class="inline-flex items-center gap-0.5 text-[10px] font-medium"
                  :class="activeGroupId === g.id ? 'text-amber-200' : 'text-amber-600 dark:text-amber-400'"
                >
                  <span class="h-1.5 w-1.5 rounded-full bg-amber-400" />
                  {{ t('modelPlaza.peak.shortPeak') }}
                </span>
                <span
                  v-else-if="hasPeakPricing(g)"
                  class="inline-flex items-center gap-0.5 text-[10px] font-medium"
                  :class="activeGroupId === g.id ? 'text-teal-100' : 'text-sky-600 dark:text-sky-400'"
                >
                  <span class="h-1.5 w-1.5 rounded-full bg-sky-400" />
                  {{ t('modelPlaza.peak.shortPeakOffPeak') }}
                </span>
              </div>
            </button>
          </div>
        </div>
      </template>

      <div v-else class="space-y-1">
        <button
          v-for="g in visibleGroups"
          :key="g.id"
          type="button"
          :data-testid="`plaza-sidebar-group-${g.id}`"
          class="group flex w-full flex-col gap-1 rounded-xl border px-3 py-2 text-left transition"
          :class="groupItemClass(g.id)"
          @click="$emit('select', g.id)"
        >
          <div class="flex items-center justify-between gap-2">
            <span class="inline-flex min-w-0 items-center gap-1.5">
              <PlazaHealthBadge
                v-if="groupHealth(g.id)"
                :status="groupHealth(g.id)!.status"
                size="dot"
                :success-rate="groupHealth(g.id)!.success_rate"
                :p50-ttft-ms="groupHealth(g.id)!.p50_ttft_ms"
              />
              <PlatformIcon :platform="g.platform as GroupPlatform" size="xs" />
              <span class="truncate text-xs font-semibold">{{ g.name }}</span>
            </span>
            <span
              class="shrink-0 font-mono text-[11px] font-bold"
              :class="activeGroupId === g.id ? 'text-teal-50' : 'text-teal-700 dark:text-teal-400'"
            >
              {{ displayRate(g).rate }}x
            </span>
          </div>
          <div
            class="flex flex-wrap items-center gap-1.5 text-[11px]"
            :class="activeGroupId === g.id ? 'text-teal-100/90' : 'text-gray-500 dark:text-dark-400'"
          >
            <span class="font-mono">{{ t('modelPlaza.workbench.modelCount', { count: g.models.length }) }}</span>
            <span
              v-if="g.is_exclusive"
              class="rounded px-1 py-0.2 text-[10px] font-medium"
              :class="activeGroupId === g.id ? 'bg-white/20 text-white' : 'bg-purple-50 text-purple-600 dark:bg-purple-900/30 dark:text-purple-300'"
            >
              {{ t('modelPlaza.badges.exclusive') }}
            </span>
            <span
              v-if="g.subscription_type === 'subscription'"
              class="rounded px-1 py-0.2 text-[10px] font-medium"
              :class="activeGroupId === g.id ? 'bg-white/20 text-white' : 'bg-violet-50 text-violet-600 dark:bg-violet-900/30 dark:text-violet-300'"
            >
              {{ t('modelPlaza.badges.subscription') }}
            </span>
            <span
              v-if="hasPeakActive(g)"
              class="inline-flex items-center gap-0.5 text-[10px] font-medium"
              :class="activeGroupId === g.id ? 'text-amber-200' : 'text-amber-600 dark:text-amber-400'"
            >
              <span class="h-1.5 w-1.5 rounded-full bg-amber-400" />
              {{ t('modelPlaza.peak.shortPeak') }}
            </span>
            <span
              v-else-if="hasPeakPricing(g)"
              class="inline-flex items-center gap-0.5 text-[10px] font-medium"
              :class="activeGroupId === g.id ? 'text-teal-100' : 'text-sky-600 dark:text-sky-400'"
            >
              <span class="h-1.5 w-1.5 rounded-full bg-sky-400" />
              {{ t('modelPlaza.peak.shortPeakOffPeak') }}
            </span>
          </div>
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import PlatformIcon from '@/common/widgets/icons/PlatformIcon.vue'
import PlazaHealthBadge from './PlazaHealthBadge.vue'
import { platformLabel } from '@/core/utils/platformColors'
import type { GroupPlatform } from '@/types'
import type {
  ModelPlazaGroup,
  PlazaGroupHealth,
  PlazaHealthSnapshot
} from '../../data/datasources/modelPlazaDatasource'
import {
  effectiveGroupDisplayRate,
  groupHasAnyPeakActiveNow,
  groupHasAnyPeakPricing
} from '../utils/plazaPricing'
import { lookupGroupHealth } from '../utils/plazaHealth'

const props = defineProps<{
  groups: ModelPlazaGroup[]
  health?: PlazaHealthSnapshot | null
  activeGroupId: number | null
  realtimePeak: boolean
  serverUtcOffset?: string | null
}>()

defineEmits<{
  select: [groupId: number]
}>()

const { t } = useI18n()
const sidebarSearch = ref('')
const collapsedPlatforms = ref<Set<string>>(new Set())

const visibleGroups = computed(() => {
  const q = sidebarSearch.value.trim().toLowerCase()
  if (!q) return props.groups
  return props.groups.filter(
    (g) =>
      g.name.toLowerCase().includes(q) ||
      g.platform.toLowerCase().includes(q) ||
      platformLabel(g.platform).toLowerCase().includes(q)
  )
})

const groupedByPlatform = computed(() => {
  const map = new Map<string, ModelPlazaGroup[]>()
  for (const g of visibleGroups.value) {
    const list = map.get(g.platform) ?? []
    list.push(g)
    map.set(g.platform, list)
  }
  return [...map.entries()].map(([platform, groups]) => ({ platform, groups }))
})

function togglePlatformCollapse(platform: string) {
  const next = new Set(collapsedPlatforms.value)
  if (next.has(platform)) {
    next.delete(platform)
  } else {
    next.add(platform)
  }
  collapsedPlatforms.value = next
}

function displayRate(group: ModelPlazaGroup) {
  return effectiveGroupDisplayRate(group, {
    realtimePeak: props.realtimePeak,
    serverUtcOffset: props.serverUtcOffset
  })
}

function hasPeakPricing(group: ModelPlazaGroup): boolean {
  return groupHasAnyPeakPricing(group)
}

function hasPeakActive(group: ModelPlazaGroup): boolean {
  return groupHasAnyPeakActiveNow(group, {
    serverUtcOffset: props.serverUtcOffset
  })
}

function groupHealth(groupId: number): PlazaGroupHealth | null {
  return lookupGroupHealth(props.health, groupId)
}

function groupItemClass(id: number): string {
  if (props.activeGroupId === id) {
    return 'border-teal-600 bg-teal-600 text-white shadow-sm'
  }
  return 'border-transparent bg-white text-gray-800 hover:border-gray-200 hover:bg-gray-50 dark:bg-dark-800/40 dark:text-gray-100 dark:hover:border-dark-700 dark:hover:bg-dark-800'
}
</script>
