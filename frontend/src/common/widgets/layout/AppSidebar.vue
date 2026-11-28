<template>
  <aside
    class="sidebar"
    :class="[
      effectiveCollapsed ? 'w-[72px]' : 'w-64',
      { '-translate-x-full lg:translate-x-0': !mobileOpen }
    ]"
  >
    <!-- Logo / Brand -->
    <div class="sidebar-header" :class="{ 'sidebar-header-collapsed': effectiveCollapsed }">
      <router-link
        :to="homePath"
        class="sidebar-logo flex h-9 w-9 items-center justify-center overflow-hidden rounded-xl shadow-glow transition-opacity hover:opacity-80"
        @click="handleMenuItemClick(homePath)"
      >
        <img v-if="settingsLoaded" :src="siteLogo || '/logo.svg'" alt="Logo" class="h-full w-full object-contain" />
      </router-link>
      <div
        class="sidebar-brand"
        :class="{ 'sidebar-brand-collapsed': effectiveCollapsed }"
        :aria-hidden="effectiveCollapsed ? 'true' : 'false'"
      >
        <router-link
          :to="homePath"
          class="sidebar-brand-title text-lg font-bold text-gray-900 transition-colors hover:text-primary-600 dark:text-white dark:hover:text-primary-400"
          @click="handleMenuItemClick(homePath)"
        >
          {{ siteName }}
        </router-link>
        <VersionBadge :version="siteVersion" />
      </div>
    </div>

    <!-- Quick Search Bar / Trigger -->
    <div
      v-if="hasVisibleNavigation"
      class="border-b border-gray-100 px-3 py-2.5 dark:border-dark-800"
    >
      <div v-if="!effectiveCollapsed" class="relative flex items-center">
        <Icon
          name="search"
          size="sm"
          class="pointer-events-none absolute left-2.5 text-gray-400 dark:text-dark-400"
        />
        <input
          v-model="filterQuery"
          type="text"
          class="w-full rounded-lg border border-gray-200/80 bg-gray-50/80 py-1.5 pl-8 pr-12 text-xs text-gray-700 placeholder:text-gray-400 transition-colors focus:border-primary-500 focus:bg-white focus:outline-none dark:border-dark-700 dark:bg-dark-800/80 dark:text-gray-200 dark:placeholder:text-dark-400 dark:focus:border-primary-500 dark:focus:bg-dark-800"
          :placeholder="t('nav.searchPlaceholder')"
          data-testid="sidebar-filter-input"
          @keydown.esc="filterQuery = ''"
        />
        <button
          v-if="filterQuery"
          type="button"
          class="absolute right-1.5 rounded p-0.5 text-gray-400 hover:bg-gray-200/70 hover:text-gray-600 dark:hover:bg-dark-700 dark:hover:text-gray-200"
          :aria-label="t('common.clear')"
          @click="filterQuery = ''"
        >
          <Icon name="x" size="xs" />
        </button>
        <button
          v-else
          type="button"
          class="absolute right-1.5 rounded border border-gray-200 bg-white px-1.5 py-0.5 font-mono text-[10px] font-medium text-gray-400 transition-colors hover:border-gray-300 hover:text-gray-600 dark:border-dark-600 dark:bg-dark-900 dark:text-dark-400 dark:hover:border-dark-500 dark:hover:text-gray-200"
          :title="`${t('nav.quickJump')} (${shortcutLabel})`"
          data-testid="sidebar-quick-jump-trigger"
          @click="openCommandPalette"
        >
          {{ shortcutLabel }}
        </button>
      </div>
      <button
        v-else
        type="button"
        class="sidebar-link sidebar-link-collapsed w-full"
        :title="`${t('nav.quickJump')} (${shortcutLabel})`"
        data-testid="sidebar-quick-jump-collapsed"
        @click="openCommandPalette"
      >
        <Icon name="search" size="md" class="flex-shrink-0" />
      </button>
    </div>

    <!-- Navigation -->
    <nav ref="sidebarNavRef" class="sidebar-nav scrollbar-hide">
      <template v-if="displayedSections.length > 0">
        <div
          v-for="(section, sectionIndex) in displayedSections"
          :key="section.id"
          class="sidebar-section"
          :class="{
            'mt-3 border-t border-gray-100 pt-3 dark:border-dark-800': section.collapsible && sectionIndex > 0,
          }"
        >
          <!-- Collapsible Section (e.g. Admin's bottom "My Account") -->
          <template v-if="section.collapsible">
            <button
              type="button"
              data-flyout-trigger
              :data-tour-expand="section.id"
              :data-testid="`sidebar-section-toggle-${section.id}`"
              class="sidebar-link mb-1 w-full"
              :class="{
                'sidebar-link-active': isNavSectionActive(section, route.path) && (effectiveCollapsed || !isSectionExpanded(section)),
                'sidebar-link-collapsed': effectiveCollapsed,
              }"
              :aria-expanded="!effectiveCollapsed && isSectionExpanded(section)"
              :title="effectiveCollapsed ? section.title : undefined"
              @click="handleCollapsibleSectionClick(section, $event)"
              @mouseenter="handleCollapsedHoverEnter(section.title || '', section.items, $event)"
              @mouseleave="scheduleFlyoutClose"
            >
              <span class="relative h-5 w-5 flex-shrink-0">
                <Icon :name="section.icon || 'userCircle'" size="md" />
                <span
                  v-if="sectionHasUnreadBadge(section) && (effectiveCollapsed || !isSectionExpanded(section))"
                  class="absolute -right-1 -top-1 h-2.5 w-2.5 rounded-full bg-red-500 ring-2 ring-white dark:ring-dark-900"
                ></span>
              </span>
              <span
                class="sidebar-label sidebar-label-flex"
                :class="{ 'sidebar-label-collapsed': effectiveCollapsed }"
                :aria-hidden="effectiveCollapsed ? 'true' : 'false'"
              >
                <span class="min-w-0 truncate">{{ section.title }}</span>
                <span class="ml-auto flex items-center gap-1.5">
                  <span class="rounded-md bg-gray-100 px-1.5 py-0.5 text-[10px] font-medium text-gray-500 dark:bg-dark-800 dark:text-dark-400">
                    {{ section.items.length }}
                  </span>
                  <Icon
                    name="chevronDown"
                    size="sm"
                    class="flex-shrink-0 transition-transform duration-200"
                    :class="isSectionExpanded(section) ? 'rotate-180' : ''"
                  />
                </span>
              </span>
            </button>

            <div
              v-if="!effectiveCollapsed && isSectionExpanded(section)"
              class="mb-1 ml-3.5 border-l border-gray-200/80 pl-2 dark:border-dark-700"
            >
              <router-link
                v-for="item in section.items"
                :key="item.id"
                :to="item.query ? { path: item.path, query: item.query } : item.path"
                class="sidebar-link mb-0.5 py-1.5 text-sm"
                :class="{ 'sidebar-link-active': isNavItemActive(item, route.path) }"
                :id="item.domId"
                :data-tour="item.tourId"
                @click="handleMenuItemClick(item.path)"
              >
                <span class="relative h-4 w-4 flex-shrink-0">
                  <span
                    v-if="item.iconSvg"
                    class="block h-4 w-4 sidebar-svg-icon-sm"
                    v-html="sanitizeSvg(item.iconSvg)"
                  ></span>
                  <Icon v-else-if="item.icon" :name="item.icon" size="sm" />
                </span>
                <span class="min-w-0 flex-1 truncate">{{ item.label }}</span>
                <span
                  v-if="shouldShowItemBadge(item)"
                  class="ml-auto h-2 w-2 flex-shrink-0 rounded-full bg-red-500 shadow-[0_0_0_3px_rgba(239,68,68,0.15)]"
                ></span>
              </router-link>
            </div>
          </template>

          <!-- Standard Semantic Section -->
          <template v-else>
            <div
              v-if="section.title"
              class="sidebar-section-title"
              :class="{ 'sidebar-section-title-collapsed': effectiveCollapsed }"
              :aria-hidden="effectiveCollapsed ? 'true' : 'false'"
            >
              <span
                class="sidebar-section-title-text"
                :class="{ 'sidebar-section-title-text-collapsed': effectiveCollapsed }"
              >
                {{ section.title }}
              </span>
            </div>

            <template v-for="item in section.items" :key="item.id">
              <!-- Collapsible Group (2nd level) -->
              <template v-if="item.children?.length">
                <button
                  type="button"
                  data-flyout-trigger
                  :data-testid="`sidebar-group-${item.id}`"
                  class="sidebar-link mb-0.5 w-full"
                  :class="{
                    'sidebar-link-active': isNavGroupActive(item, route.path) && (effectiveCollapsed || !isGroupExpanded(item)),
                    'sidebar-link-collapsed': effectiveCollapsed,
                  }"
                  :aria-expanded="!effectiveCollapsed && isGroupExpanded(item)"
                  :title="effectiveCollapsed ? item.label : undefined"
                  @click="handleGroupClick(item, $event)"
                  @mouseenter="handleCollapsedHoverEnter(item.label, item.children, $event)"
                  @mouseleave="scheduleFlyoutClose"
                >
                  <span class="relative h-5 w-5 flex-shrink-0">
                    <Icon v-if="item.icon" :name="item.icon" size="md" />
                    <span
                      v-if="groupHasUnreadBadge(item) && (effectiveCollapsed || !isGroupExpanded(item))"
                      class="absolute -right-1 -top-1 h-2.5 w-2.5 rounded-full bg-red-500 ring-2 ring-white dark:ring-dark-900"
                    ></span>
                  </span>
                  <span
                    class="sidebar-label sidebar-label-flex"
                    :class="{ 'sidebar-label-collapsed': effectiveCollapsed }"
                    :aria-hidden="effectiveCollapsed ? 'true' : 'false'"
                  >
                    <span class="min-w-0 truncate">{{ item.label }}</span>
                    <Icon
                      name="chevronDown"
                      size="sm"
                      class="flex-shrink-0 transition-transform duration-200"
                      :class="isGroupExpanded(item) ? 'rotate-180' : ''"
                    />
                  </span>
                </button>

                <div
                  v-if="!effectiveCollapsed && isGroupExpanded(item)"
                  class="mb-1 ml-4 border-l border-gray-200/80 pl-2 dark:border-dark-700"
                >
                  <router-link
                    v-for="child in item.children"
                    :key="child.id"
                    :to="child.query ? { path: child.path, query: child.query } : child.path"
                    class="sidebar-link mb-0.5 py-1.5 text-sm"
                    :class="{ 'sidebar-link-active': isNavItemActive(child, route.path) }"
                    :id="child.domId"
                    :data-tour="child.tourId"
                    @click="handleMenuItemClick(child.path)"
                  >
                    <Icon v-if="child.icon" :name="child.icon" size="sm" class="flex-shrink-0" />
                    <span class="min-w-0 flex-1 truncate">{{ child.label }}</span>
                    <span
                      v-if="shouldShowItemBadge(child)"
                      class="ml-auto h-2 w-2 flex-shrink-0 rounded-full bg-red-500 shadow-[0_0_0_3px_rgba(239,68,68,0.15)]"
                    ></span>
                  </router-link>
                </div>
              </template>

              <!-- Normal Leaf Link -->
              <router-link
                v-else
                :to="item.query ? { path: item.path, query: item.query } : item.path"
                class="sidebar-link mb-0.5"
                :class="{
                  'sidebar-link-active': isNavItemActive(item, route.path),
                  'sidebar-link-collapsed': effectiveCollapsed,
                }"
                :title="effectiveCollapsed ? item.label : undefined"
                :id="item.domId"
                :data-tour="item.tourId"
                @click="handleMenuItemClick(item.path)"
              >
                <span class="relative h-5 w-5 flex-shrink-0">
                  <span
                    v-if="item.iconSvg"
                    class="block h-5 w-5 sidebar-svg-icon"
                    v-html="sanitizeSvg(item.iconSvg)"
                  ></span>
                  <Icon v-else-if="item.icon" :name="item.icon" size="md" />
                  <span
                    v-if="effectiveCollapsed && shouldShowItemBadge(item)"
                    data-testid="sidebar-badge-collapsed"
                    class="absolute -right-1 -top-1 h-2.5 w-2.5 rounded-full bg-red-500 ring-2 ring-white dark:ring-dark-900"
                  ></span>
                </span>
                <span
                  class="sidebar-label"
                  :class="{ 'sidebar-label-collapsed': effectiveCollapsed }"
                  :aria-hidden="effectiveCollapsed ? 'true' : 'false'"
                >{{ item.label }}</span>
                <span
                  v-if="!effectiveCollapsed && shouldShowItemBadge(item)"
                  data-testid="sidebar-badge-expanded"
                  class="ml-auto h-2 w-2 flex-shrink-0 rounded-full bg-red-500 shadow-[0_0_0_3px_rgba(239,68,68,0.15)]"
                ></span>
              </router-link>
            </template>
          </template>
        </div>
      </template>

      <div
        v-else-if="filterQuery.trim()"
        class="px-3 py-8 text-center text-xs text-gray-400 dark:text-dark-400"
      >
        {{ t('nav.quickJumpEmpty') }}
      </div>

      <!-- Mobile-only Docs Link (hidden in AppHeader on < sm screens) -->
      <div
        v-if="docUrl && !effectiveCollapsed"
        class="mt-2 border-t border-gray-100 pt-2 dark:border-dark-800 sm:hidden"
      >
        <a
          :href="docUrl"
          target="_blank"
          rel="noopener noreferrer"
          class="sidebar-link mb-0.5"
          @click="closeMobile"
        >
          <Icon name="book" size="md" class="flex-shrink-0" />
          <span class="sidebar-label">{{ t('nav.docs') }}</span>
          <Icon name="externalLink" size="xs" class="ml-auto flex-shrink-0 opacity-60" />
        </a>
      </div>
    </nav>

    <!-- Bottom Section -->
    <div class="mt-auto border-t border-gray-100 p-3 dark:border-dark-800">
      <button
        type="button"
        class="sidebar-link mb-1.5 w-full"
        :class="{ 'sidebar-link-collapsed': effectiveCollapsed }"
        :title="effectiveCollapsed ? (isDark ? t('nav.lightMode') : t('nav.darkMode')) : undefined"
        @click="toggleTheme"
      >
        <Icon v-if="isDark" name="sun" size="md" class="flex-shrink-0 text-amber-500" />
        <Icon v-else name="moon" size="md" class="flex-shrink-0" />
        <span
          class="sidebar-label"
          :class="{ 'sidebar-label-collapsed': effectiveCollapsed }"
          :aria-hidden="effectiveCollapsed ? 'true' : 'false'"
        >{{ isDark ? t('nav.lightMode') : t('nav.darkMode') }}</span>
      </button>

      <!-- Desktop-only Collapse Button -->
      <button
        type="button"
        class="sidebar-link hidden w-full lg:flex"
        :class="{ 'sidebar-link-collapsed': effectiveCollapsed }"
        :title="effectiveCollapsed ? t('nav.expand') : t('nav.collapse')"
        @click="toggleSidebar"
      >
        <Icon v-if="!effectiveCollapsed" name="chevronDoubleLeft" size="md" class="flex-shrink-0" />
        <Icon v-else name="chevronDoubleRight" size="md" class="flex-shrink-0" />
        <span
          class="sidebar-label"
          :class="{ 'sidebar-label-collapsed': effectiveCollapsed }"
          :aria-hidden="effectiveCollapsed ? 'true' : 'false'"
        >{{ t('nav.collapse') }}</span>
      </button>
    </div>
  </aside>

  <!-- Collapsed-state Flyout Submenu -->
  <SidebarFlyoutMenu
    :open="flyoutState.open"
    :title="flyoutState.title"
    :items="flyoutState.items"
    :anchor-top="flyoutState.top"
    :anchor-left="flyoutState.left"
    :current-path="route.path"
    :support-inbox-unread="supportInboxHasUnread"
    :support-user-unread="supportUserHasUnread"
    @close="closeFlyout"
    @select="handleFlyoutSelect"
    @mouseenter="cancelFlyoutClose"
    @mouseleave="scheduleFlyoutClose"
  />

  <!-- Cmd/Ctrl+K Quick Jump Command Palette -->
  <SidebarCommandPalette
    :open="commandPaletteOpen"
    :entries="searchableEntries"
    :support-inbox-unread="supportInboxHasUnread"
    :support-user-unread="supportUserHasUnread"
    @close="commandPaletteOpen = false"
    @navigate="handleCommandNavigate"
  />

  <!-- Mobile Overlay -->
  <transition name="fade">
    <div
      v-if="mobileOpen"
      class="fixed inset-0 z-30 bg-black/50 lg:hidden"
      @click="closeMobile"
    ></div>
  </transition>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/features/auth'
import { useAppStore } from '@/core/stores/appStore'
import { useOnboardingStore } from '@/core/stores/onboardingStore'
import { useAdminSettingsStore } from '@/features/admin-settings/adminSettingsStore'
import { adminLandingPath } from '@/core/routes/adminPermissions'
import VersionBadge from '@/common/widgets/data/VersionBadge.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import { sanitizeSvg } from '@/core/utils/sanitize'
import { sanitizeUrl } from '@/core/utils/url'
import { FeatureFlags, isFeatureFlagEnabled, makeSidebarFlag } from '@/core/services/featureFlags'
import { safeLocalStorage } from '@/core/utils/safeStorage'
import { useBatchImageAccess } from '@/features/batch-image/presentation/composables/useBatchImageAccess'
import SidebarFlyoutMenu from './SidebarFlyoutMenu.vue'
import SidebarCommandPalette from './SidebarCommandPalette.vue'
import {
  buildAdminNavigationSections,
  buildUserNavigationSections,
  filterNavigationSections,
  flattenNavigationForSearch,
  isNavGroupActive,
  isNavItemActive,
  isNavSectionActive,
  type NavItem,
  type NavSection,
  type SearchableNavEntry,
  type SidebarFeatureFlags,
} from './sidebarNavigation'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const appStore = useAppStore()
const authStore = useAuthStore()
const onboardingStore = useOnboardingStore()
const adminSettingsStore = useAdminSettingsStore()
const { canUseBatchImage, refreshBatchImageAccess } = useBatchImageAccess()

const sidebarCollapsed = computed(() => appStore.sidebarCollapsed)
const mobileOpen = computed(() => appStore.mobileOpen)
// Mobile drawer always opens at full width regardless of desktop collapse preference.
const effectiveCollapsed = computed(() => sidebarCollapsed.value && !mobileOpen.value)
const isAdmin = computed(() => authStore.canAccessAdmin)

const sidebarNavRef = ref<HTMLElement | null>(null)
const isDark = ref(document.documentElement.classList.contains('dark'))
const filterQuery = ref('')
const commandPaletteOpen = ref(false)

const supportInboxHasUnread = computed(() => appStore.supportInboxHasUnread)
const supportUserHasUnread = computed(() => appStore.supportUserHasUnread)

const homePath = computed(() =>
  adminLandingPath(authStore, appStore.cachedPublicSettings?.support_chat_enabled === true),
)

const siteName = computed(() => appStore.siteName)
const siteLogo = computed(() => sanitizeUrl(appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const siteVersion = computed(() => appStore.siteVersion)
const docUrl = computed(() => sanitizeUrl(appStore.docUrl || ''))
const settingsLoaded = computed(() => appStore.publicSettingsLoaded)

const isMac = typeof navigator !== 'undefined' && /mac|iphone|ipad/i.test(navigator.platform || navigator.userAgent)
const shortcutLabel = isMac ? '⌘K' : 'Ctrl+K'

const sidebarFlags: SidebarFeatureFlags = {
  flagChannelMonitor: makeSidebarFlag(FeatureFlags.channelMonitor),
  flagPayment: makeSidebarFlag(FeatureFlags.payment),
  // Full admin honors live settings store updates once loaded; permission-group staff
  // (who cannot call /admin/settings) fall back directly to public settings.
  flagAdminPayment: () =>
    authStore.isAdmin
      ? (adminSettingsStore.loaded ? adminSettingsStore.paymentEnabled : isFeatureFlagEnabled(FeatureFlags.payment))
      : isFeatureFlagEnabled(FeatureFlags.payment),
  flagAvailableChannels: makeSidebarFlag(FeatureFlags.availableChannels),
  flagSupportChat: makeSidebarFlag(FeatureFlags.supportChat),
  flagAffiliate: makeSidebarFlag(FeatureFlags.affiliate),
  flagRiskControl: makeSidebarFlag(FeatureFlags.riskControl),
  flagCustomModelConfig: makeSidebarFlag(FeatureFlags.customModelConfig),
  flagOpsMonitoring: () => adminSettingsStore.opsMonitoringEnabled,
  flagBatchImageAccess: () => canUseBatchImage.value,
  flagMediaStudio: makeSidebarFlag(FeatureFlags.mediaStudio),
  flagActivityCenter: makeSidebarFlag(FeatureFlags.activityCenter),
  flagSubscriptions: makeSidebarFlag(FeatureFlags.subscriptions),
  flagIPv6Egress: makeSidebarFlag(FeatureFlags.ipv6Egress),
  flagMCP: makeSidebarFlag(FeatureFlags.mcp),
  flagModelPlaza: makeSidebarFlag(FeatureFlags.modelPlaza),
}

const customMenuItemsForUser = computed(() => {
  const items = appStore.cachedPublicSettings?.custom_menu_items ?? []
  return items
    .filter((item) => item.visibility === 'user')
    .sort((a, b) => a.sort_order - b.sort_order)
})

const customMenuItemsForAdmin = computed(() => {
  return adminSettingsStore.customMenuItems
    .filter((item) => item.visibility === 'admin')
    .sort((a, b) => a.sort_order - b.sort_order)
})

const navSections = computed<NavSection[]>(() => {
  const ctx = {
    t,
    access: authStore,
    isSimpleMode: authStore.isSimpleMode,
    flags: sidebarFlags,
    customMenuItemsForUser: customMenuItemsForUser.value,
    customMenuItemsForAdmin: customMenuItemsForAdmin.value,
    docUrl: docUrl.value,
  }
  if (isAdmin.value) {
    return buildAdminNavigationSections(ctx)
  }
  if (!appStore.backendModeEnabled) {
    return buildUserNavigationSections(ctx)
  }
  return []
})

const hasVisibleNavigation = computed(() => navSections.value.length > 0)

const displayedSections = computed<NavSection[]>(() =>
  filterNavigationSections(navSections.value, filterQuery.value),
)

const searchableEntries = computed<SearchableNavEntry[]>(() =>
  flattenNavigationForSearch(navSections.value),
)

// ==================== Expand / Collapse State ====================

function isGroupExpanded(item: NavItem): boolean {
  if (filterQuery.value.trim()) return true
  const override = appStore.sidebarGroupExpanded[item.id]
  if (override !== undefined) return override
  return isNavGroupActive(item, route.path)
}

function isSectionExpanded(section: NavSection): boolean {
  if (!section.collapsible) return true
  if (filterQuery.value.trim()) return true
  const override = appStore.sidebarGroupExpanded[section.id]
  if (override !== undefined) return override
  if (isNavSectionActive(section, route.path)) return true
  return section.defaultExpanded ?? false
}

function toggleGroup(item: NavItem) {
  appStore.setSidebarGroupExpanded(item.id, !isGroupExpanded(item))
}

function toggleSection(section: NavSection) {
  appStore.setSidebarGroupExpanded(section.id, !isSectionExpanded(section))
}

// ==================== Collapsed-State Flyout ====================

const flyoutState = reactive<{
  open: boolean
  title: string
  items: NavItem[]
  top: number
  left: number
}>({
  open: false,
  title: '',
  items: [],
  top: 0,
  left: 76,
})

let flyoutCloseTimer: ReturnType<typeof setTimeout> | null = null

function cancelFlyoutClose() {
  if (flyoutCloseTimer) {
    clearTimeout(flyoutCloseTimer)
    flyoutCloseTimer = null
  }
}

function closeFlyout() {
  cancelFlyoutClose()
  flyoutState.open = false
}

function scheduleFlyoutClose() {
  cancelFlyoutClose()
  flyoutCloseTimer = setTimeout(() => {
    flyoutState.open = false
    flyoutCloseTimer = null
  }, 140)
}

function openFlyoutForElement(title: string, items: NavItem[], event: MouseEvent) {
  cancelFlyoutClose()
  const target = event.currentTarget as HTMLElement | null
  const rect = target?.getBoundingClientRect()
  flyoutState.title = title
  flyoutState.items = items
  flyoutState.top = rect ? rect.top : 80
  flyoutState.left = rect ? rect.right + 8 : 76
  flyoutState.open = true
}

function handleCollapsedHoverEnter(title: string, items: NavItem[], event: MouseEvent) {
  if (!effectiveCollapsed.value || items.length === 0) return
  openFlyoutForElement(title, items, event)
}

function handleGroupClick(item: NavItem, event: MouseEvent) {
  if (effectiveCollapsed.value) {
    if (flyoutState.open && flyoutState.title === item.label) {
      closeFlyout()
    } else if (item.children?.length) {
      openFlyoutForElement(item.label, item.children, event)
    }
    return
  }
  if (item.expandOnly) {
    toggleGroup(item)
    return
  }
  if (route.path !== item.path) {
    void router.push(item.path)
  }
  appStore.setSidebarGroupExpanded(item.id, true)
}

function handleCollapsibleSectionClick(section: NavSection, event: MouseEvent) {
  if (effectiveCollapsed.value) {
    if (flyoutState.open && flyoutState.title === (section.title || '')) {
      closeFlyout()
    } else {
      openFlyoutForElement(section.title || '', section.items, event)
    }
    return
  }
  toggleSection(section)
}

function handleFlyoutSelect(itemPath: string) {
  closeFlyout()
  handleMenuItemClick(itemPath)
}

// ==================== Badges ====================

function shouldShowItemBadge(item: NavItem): boolean {
  if (item.badge === 'supportInbox') return supportInboxHasUnread.value
  if (item.badge === 'supportUser') return supportUserHasUnread.value
  return false
}

function groupHasUnreadBadge(item: NavItem): boolean {
  return Boolean(item.children?.some((child) => shouldShowItemBadge(child)))
}

function sectionHasUnreadBadge(section: NavSection): boolean {
  return section.items.some((item) =>
    item.children?.length ? groupHasUnreadBadge(item) : shouldShowItemBadge(item),
  )
}

// ==================== Actions & Shortcuts ====================

function toggleSidebar() {
  closeFlyout()
  appStore.toggleSidebar()
}

function toggleTheme() {
  isDark.value = !isDark.value
  document.documentElement.classList.toggle('dark', isDark.value)
  safeLocalStorage.setItem('theme', isDark.value ? 'dark' : 'light')
}

function closeMobile() {
  appStore.setMobileOpen(false)
}

function openCommandPalette() {
  closeFlyout()
  commandPaletteOpen.value = true
}

function handleCommandNavigate(entry: SearchableNavEntry) {
  closeMobile()
  const target = entry.query ? { path: entry.path, query: entry.query } : entry.path
  void router.push(target)
  handleMenuItemClick(entry.path)
}

function handleMenuItemClick(itemPath: string) {
  closeFlyout()
  if (mobileOpen.value) {
    setTimeout(() => {
      appStore.setMobileOpen(false)
    }, 150)
  }

  const pathToSelector: Record<string, string> = {
    '/admin/groups': '#sidebar-group-manage',
    '/admin/accounts': '#sidebar-channel-manage',
    '/keys': '[data-tour="sidebar-my-keys"]',
  }
  const selector = pathToSelector[itemPath]
  if (selector && onboardingStore.isCurrentStep(selector)) {
    onboardingStore.nextStep(500)
  }
}

function handleGlobalKeydown(event: KeyboardEvent) {
  if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
    if (!hasVisibleNavigation.value) return
    event.preventDefault()
    commandPaletteOpen.value = !commandPaletteOpen.value
    return
  }
  if (event.key === 'Escape' && mobileOpen.value) {
    closeMobile()
  }
}

// Initialize theme
const savedTheme = safeLocalStorage.getItem('theme')
if (
  savedTheme === 'dark' ||
  (!savedTheme && window.matchMedia('(prefers-color-scheme: dark)').matches)
) {
  isDark.value = true
  document.documentElement.classList.add('dark')
}

// Single consolidated watcher for admin settings fetch (no duplicate calls).
watch(
  () => authStore.isAuthenticated && authStore.isAdmin,
  (shouldFetch) => {
    if (shouldFetch) {
      void adminSettingsStore.fetch()
    }
  },
  { immediate: true },
)

onMounted(() => {
  void refreshBatchImageAccess()
  document.addEventListener('keydown', handleGlobalKeydown)
  // Restore sidebar scroll position after route change re-mounts the component
  if (appStore.sidebarScrollTop > 0 && sidebarNavRef.value) {
    void nextTick(() => {
      if (sidebarNavRef.value) {
        sidebarNavRef.value.scrollTop = appStore.sidebarScrollTop
      }
    })
  }
})

onBeforeUnmount(() => {
  cancelFlyoutClose()
  document.removeEventListener('keydown', handleGlobalKeydown)
  if (sidebarNavRef.value) {
    appStore.sidebarScrollTop = sidebarNavRef.value.scrollTop
  }
})
</script>

<style scoped>
.sidebar-logo {
  flex: 0 0 2.25rem;
  min-width: 2.25rem;
}

.sidebar-header-collapsed {
  gap: 0;
  padding-left: 1.125rem;
  padding-right: 1.125rem;
}

.sidebar-brand {
  min-width: 0;
  flex: 1 1 auto;
  white-space: nowrap;
  transition:
    max-width 0.22s ease,
    opacity 0.14s ease,
    transform 0.14s ease;
  max-width: 12rem;
}

.sidebar-brand-collapsed {
  max-width: 0;
  overflow: hidden;
  opacity: 0;
  transform: translateX(-4px);
  pointer-events: none;
}

.sidebar-brand-title {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sidebar-link-collapsed {
  gap: 0;
  padding-left: 0.875rem;
  padding-right: 0.875rem;
}

.sidebar-section-title {
  position: relative;
  display: flex;
  align-items: center;
  min-height: 1.25rem;
  overflow: hidden;
  white-space: nowrap;
}

.sidebar-section-title-text {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  transition:
    opacity 0.16s ease,
    transform 0.16s ease;
}

.sidebar-section-title::after {
  content: '';
  position: absolute;
  left: 0.75rem;
  right: 0.75rem;
  top: 50%;
  height: 1px;
  background: rgb(229 231 235);
  opacity: 0;
  transform: translateY(-50%);
  transition: opacity 0.18s ease;
}

.dark .sidebar-section-title::after {
  background: rgb(55 65 81);
}

.sidebar-section-title-text-collapsed {
  opacity: 0;
  transform: translateX(-4px);
}

.sidebar-section-title-collapsed::after {
  opacity: 1;
  transition-delay: 0.08s;
}

.sidebar-label {
  display: block;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  transition:
    max-width 0.2s ease,
    opacity 0.12s ease,
    transform 0.12s ease;
  max-width: 12rem;
}

.sidebar-label-flex {
  display: flex;
  flex: 1 1 auto;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
}

.sidebar-label-collapsed {
  max-width: 0;
  opacity: 0;
  transform: translateX(-4px);
  pointer-events: none;
}

/* Custom SVG icon in sidebar: constrain size without overriding uploaded SVG colors */
.sidebar-svg-icon {
  color: currentColor;
}

.sidebar-svg-icon :deep(svg) {
  display: block;
  width: 1.25rem;
  height: 1.25rem;
}

.sidebar-svg-icon-sm {
  color: currentColor;
}

.sidebar-svg-icon-sm :deep(svg) {
  display: block;
  width: 1rem;
  height: 1rem;
}
</style>
