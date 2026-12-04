<template>
  <div data-testid="plaza-master-detail-view" class="space-y-3">
    <!-- Mobile (<1024px) sticky group selector trigger -->
    <div v-if="activeGroup" class="lg:hidden">
      <button
        type="button"
        data-testid="plaza-mobile-group-trigger"
        class="flex w-full items-center justify-between gap-2 rounded-2xl border border-gray-200 bg-white px-4 py-3 text-left shadow-sm transition hover:bg-gray-50 dark:border-dark-700 dark:bg-dark-800 dark:hover:bg-dark-700"
        @click="showMobileSheet = true"
      >
        <div class="flex min-w-0 items-center gap-2">
          <PlatformIcon :platform="activeGroup.platform as GroupPlatform" size="sm" />
          <div class="min-w-0">
            <div class="text-[11px] font-medium text-gray-400 dark:text-dark-400">
              {{ t('modelPlaza.workbench.currentGroup') }} ({{ sortedGroups.length }})
            </div>
            <div class="flex items-center gap-2">
              <span class="truncate text-sm font-semibold text-gray-900 dark:text-white">{{ activeGroup.name }}</span>
              <span class="font-mono text-xs font-bold text-teal-600 dark:text-teal-400">
                {{ activeGroupRate }}x
              </span>
            </div>
          </div>
        </div>
        <span class="inline-flex shrink-0 items-center gap-1 rounded-lg bg-gray-100 px-2.5 py-1 text-xs font-medium text-gray-700 dark:bg-dark-700 dark:text-dark-200">
          {{ t('modelPlaza.workbench.switchGroup') }}
          <Icon name="chevronDown" size="xs" />
        </span>
      </button>
    </div>

    <!-- Desktop Master-Detail Split Layout -->
    <div v-if="activeGroup" class="flex flex-col gap-4 lg:flex-row lg:items-start">
      <!-- Left Fixed Rail (Desktop only) -->
      <aside
        class="hidden w-[272px] shrink-0 overflow-hidden rounded-2xl border border-gray-200/80 bg-white shadow-card lg:sticky lg:flex lg:flex-col dark:border-dark-700/60 dark:bg-dark-800/50"
        :class="embedded ? 'lg:top-[68px] lg:max-h-[calc(100vh-5.5rem)]' : 'lg:top-[132px] lg:max-h-[calc(100vh-9.5rem)]'"
      >
        <PlazaGroupSidebar
          :groups="sortedGroups"
          :health="health ?? null"
          :active-group-id="activeGroup.id"
          :realtime-peak="realtimePeak"
          :server-utc-offset="serverUtcOffset"
          @select="$emit('update:selectedGroupId', $event)"
        />
      </aside>

      <!-- Right Single-Group Detail Pane -->
      <PlazaGroupDetailPane
        :group="activeGroup"
        :health="health ?? null"
        :realtime-peak="realtimePeak"
        :server-utc-offset="serverUtcOffset"
        @quick-connect="(g, m) => $emit('quickConnect', g, m)"
        @inspect-health="(gn, mn, d) => $emit('inspectHealth', gn, mn, d)"
      />
    </div>

    <!-- Empty state -->
    <div
      v-else
      class="rounded-2xl border border-dashed border-gray-300 px-5 py-12 text-center text-sm text-gray-500 dark:border-dark-600 dark:text-dark-400"
    >
      {{ t('modelPlaza.noSearchResult') }}
    </div>

    <!-- Mobile Bottom Sheet Drawer -->
    <Teleport to="body">
      <div
        v-if="showMobileSheet"
        data-testid="plaza-mobile-group-sheet"
        class="fixed inset-0 z-50 flex items-end bg-gray-950/50 backdrop-blur-[2px] lg:hidden"
        @click.self="showMobileSheet = false"
      >
        <div class="flex max-h-[80vh] w-full flex-col overflow-hidden rounded-t-3xl bg-white shadow-2xl dark:bg-dark-900">
          <div class="flex items-center justify-between border-b border-gray-200 px-4 py-3.5 dark:border-dark-700">
            <span class="text-sm font-semibold text-gray-900 dark:text-white">
              {{ t('modelPlaza.workbench.selectGroupTitle', { count: sortedGroups.length }) }}
            </span>
            <button
              type="button"
              class="rounded-lg p-1 text-gray-400 hover:bg-gray-100 hover:text-gray-700 dark:hover:bg-dark-800"
              @click="showMobileSheet = false"
            >
              <Icon name="x" size="sm" />
            </button>
          </div>
          <div class="min-h-0 flex-1 overflow-hidden">
            <PlazaGroupSidebar
              :groups="sortedGroups"
              :health="health ?? null"
              :active-group-id="activeGroup?.id ?? null"
              :realtime-peak="realtimePeak"
              :server-utc-offset="serverUtcOffset"
              @select="selectFromMobile"
            />
          </div>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import PlatformIcon from '@/common/widgets/icons/PlatformIcon.vue'
import PlazaGroupSidebar from './PlazaGroupSidebar.vue'
import PlazaGroupDetailPane from './PlazaGroupDetailPane.vue'
import type { GroupPlatform } from '@/types'
import type {
  ModelPlazaGroup,
  PlazaHealthSnapshot,
  PlazaModel,
  PlazaModelHealth
} from '../../data/datasources/modelPlazaDatasource'
import { effectiveGroupDisplayRate, sortPlazaGroupsForSidebar } from '../utils/plazaPricing'

const props = defineProps<{
  groups: ModelPlazaGroup[]
  health?: PlazaHealthSnapshot | null
  selectedGroupId: number | null
  realtimePeak: boolean
  serverUtcOffset?: string | null
  embedded?: boolean
}>()

const emit = defineEmits<{
  'update:selectedGroupId': [groupId: number]
  quickConnect: [group: ModelPlazaGroup, model: PlazaModel | null]
  inspectHealth: [groupName: string, modelName: string, detail: PlazaModelHealth]
}>()

const { t } = useI18n()
const showMobileSheet = ref(false)

const sortedGroups = computed(() =>
  sortPlazaGroupsForSidebar(props.groups, {
    realtimePeak: props.realtimePeak,
    serverUtcOffset: props.serverUtcOffset
  })
)

const activeGroup = computed(() => {
  if (sortedGroups.value.length === 0) return null
  if (props.selectedGroupId != null) {
    const matched = sortedGroups.value.find((g) => g.id === props.selectedGroupId)
    if (matched) return matched
  }
  return sortedGroups.value[0]
})

const activeGroupRate = computed(() => {
  if (!activeGroup.value) return 1
  return effectiveGroupDisplayRate(activeGroup.value, {
    realtimePeak: props.realtimePeak,
    serverUtcOffset: props.serverUtcOffset
  }).rate
})

function selectFromMobile(groupId: number) {
  emit('update:selectedGroupId', groupId)
  showMobileSheet.value = false
}
</script>
