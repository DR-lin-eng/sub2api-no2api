<script setup lang="ts">
import { RouterView, useRouter, useRoute } from 'vue-router'
import { computed, defineAsyncComponent, onMounted, onBeforeUnmount, onErrorCaptured, watch } from 'vue'
import { assetRetryURL, handleAssetNavigationError, isAssetLoadError } from '@/core/services/frontendAssets'
import Toast from '@/common/widgets/feedback/Toast.vue'
import NavigationProgress from '@/common/widgets/feedback/NavigationProgress.vue'
import { resolveRouteDocumentTitle } from '@/core/routes/title'
import { syncRouteSeoMeta } from '@/core/routes/seo'
import { useAppStore } from '@/core/stores/appStore'
import { useAuthStore } from '@/features/auth/presentation/stores/authStore'
import { useSubscriptionStore } from '@/features/subscriptions/presentation/stores/subscriptionsStore'
import { useAnnouncementStore } from '@/features/announcements/presentation/stores/announcementsStore'
import { useAdminComplianceStore } from '@/features/admin-settings/presentation/stores/adminComplianceStore'
import { useAdminSettingsStore } from '@/features/admin-settings/presentation/stores/adminSettingsStore'
import { resetBatchImageAccess } from '@/features/batch-image/access'
import { getSetupStatus } from '@/features/setup/data/datasources/setupDatasource'
import { useSupportUnreadPolling } from '@/features/support-chat/presentation/composables/useSupportUnreadPolling'
import { useSupportBrowserNotifications } from '@/features/support-chat/presentation/composables/useSupportBrowserNotifications'
import { updateFavicon } from '@/core/services/branding'
import { isOpaqueDocument } from '@/core/utils/embedded-url'

const AnnouncementPopup = defineAsyncComponent(
  () => import('@/common/widgets/data/AnnouncementPopup.vue'),
)
const AdminComplianceDialog = defineAsyncComponent(
  () => import('@/features/admin-settings/presentation/widgets/AdminComplianceDialog.vue'),
)

// A failed async panel must not discard edits or silently leave an empty tab.
onErrorCaptured((error) => {
  if (error instanceof Error && isAssetLoadError(error) && handleAssetNavigationError()) return false
})

const router = useRouter()
const route = useRoute()
const appStore = useAppStore()
const authStore = useAuthStore()
const subscriptionStore = useSubscriptionStore()
const announcementStore = useAnnouncementStore()
const adminComplianceStore = useAdminComplianceStore()
const adminSettingsStore = useAdminSettingsStore()
const hasAnnouncementPopup = computed(() => announcementStore.currentPopup !== null)
const needsAdminCompliance = computed(
  () => authStore.isAuthenticated && authStore.canAccessAdmin && adminComplianceStore.shouldShow,
)
useSupportUnreadPolling({
  isAuthenticated: () => authStore.isAuthenticated,
  isAdmin: () => authStore.hasPermission('support.read'),
})
useSupportBrowserNotifications({
  isAuthenticated: () => authStore.isAuthenticated,
  canReadSupport: () => authStore.hasPermission('support.read'),
  isSupportInboxActive: () => route.name === 'AdminSupportChat',
  openConversation: async (conversationID) => {
    await router.push({
      name: 'AdminSupportChat',
      query: { conversation: String(conversationID) },
    })
  },
})

function updateDocumentTitle() {
  const customMenuItems = [
    ...(appStore.cachedPublicSettings?.custom_menu_items ?? []),
    ...(authStore.isAdmin ? adminSettingsStore.customMenuItems : []),
  ]
  const title = resolveRouteDocumentTitle(route, appStore.siteName, customMenuItems)
  document.title = title
  syncRouteSeoMeta({
    route,
    title,
    siteName: appStore.siteName,
    siteSubtitle: appStore.cachedPublicSettings?.site_subtitle,
    siteLogo: appStore.siteLogo,
  })
}

// Watch for site settings changes and update favicon/title
watch(
  () => appStore.siteLogo,
  (newLogo) => {
    if (newLogo) {
      updateFavicon(newLogo)
    }
  },
  { immediate: true }
)

watch(
  [
    () => route.fullPath,
    () => route.meta.title,
    () => route.meta.titleKey,
    () => route.meta.descriptionKey,
    () => appStore.siteName,
    () => appStore.cachedPublicSettings?.site_subtitle,
    () => appStore.siteLogo,
    () => appStore.cachedPublicSettings?.custom_menu_items,
    () => authStore.isAdmin,
    () => adminSettingsStore.customMenuItems,
  ],
  updateDocumentTitle,
  { deep: true }
)

// Watch for authentication state and manage subscription data + announcements
function onVisibilityChange() {
  if (document.visibilityState === 'visible' && authStore.isAuthenticated) {
    announcementStore.fetchAnnouncements()
  }
}

function onAdminComplianceRequired(event: Event) {
  const detail = (event as CustomEvent<Record<string, string>>).detail || {}
  adminComplianceStore.requireAcknowledgement(detail)
}

let announcementLoginTimer: ReturnType<typeof setTimeout> | null = null

function clearAnnouncementLoginTimer() {
  if (announcementLoginTimer !== null) {
    clearTimeout(announcementLoginTimer)
    announcementLoginTimer = null
  }
}

watch(
  () => authStore.isAuthenticated,
  (isAuthenticated, oldValue) => {
    clearAnnouncementLoginTimer()
    if (isAuthenticated) {
      if (authStore.canAccessAdmin) {
        adminComplianceStore.fetchStatus().catch((error) => {
          console.error('Failed to fetch admin compliance status:', error)
        })
      }

      // User logged in: preload subscriptions and start polling
      subscriptionStore.fetchActiveSubscriptions().catch((error) => {
        console.error('Failed to preload subscriptions:', error)
      })
      subscriptionStore.startPolling()

      // Announcements: new login vs page refresh restore
      if (oldValue === false) {
        // New login: delay 3s then force fetch
        announcementLoginTimer = setTimeout(() => {
          announcementLoginTimer = null
          if (authStore.isAuthenticated) {
            announcementStore.fetchAnnouncements(true)
          }
        }, 3000)
      } else {
        // Page refresh restore (oldValue was undefined)
        announcementStore.fetchAnnouncements()
      }

      // Register visibility change listener
      document.addEventListener('visibilitychange', onVisibilityChange)
    } else {
      // User logged out: clear data and stop polling
      subscriptionStore.clear()
      announcementStore.reset()
      adminComplianceStore.reset()
      adminSettingsStore.reset()
      resetBatchImageAccess()
      document.removeEventListener('visibilitychange', onVisibilityChange)
    }
  },
  { immediate: true }
)

// Route change trigger (throttled by store)
router.afterEach(() => {
  if (authStore.isAuthenticated) {
    announcementStore.fetchAnnouncements()
  }
})

onBeforeUnmount(() => {
  clearAnnouncementLoginTimer()
  document.removeEventListener('visibilitychange', onVisibilityChange)
  window.removeEventListener('admin-compliance-required', onAdminComplianceRequired)
})

onMounted(async () => {
  window.addEventListener('admin-compliance-required', onAdminComplianceRequired)

  if (isOpaqueDocument()) return

  // Check if setup is needed
  try {
    const status = await getSetupStatus()
    if (status.needs_setup && route.path !== '/setup') {
      await router.replace('/setup')
      return
    }
  } catch {
    // If setup endpoint fails, assume normal mode and continue
  }

  // Load public settings into appStore (will be cached for other components)
  await appStore.fetchPublicSettings()

  // Re-resolve document title now that site settings are available
  updateDocumentTitle()
})
</script>

<template>
  <NavigationProgress />
  <div v-if="assetRetryURL" role="alert" class="fixed inset-x-0 top-0 z-[10000] flex flex-wrap items-center justify-center gap-3 bg-amber-100 px-4 py-3 text-sm text-amber-950">
    <span>{{ $t('common.assetLoadFailure') }}</span>
    <a :href="assetRetryURL" class="font-semibold underline">{{ $t('common.retryLocalAssets') }}</a>
    <button type="button" class="underline" @click="assetRetryURL = ''">{{ $t('common.close') }}</button>
  </div>
  <RouterView />
  <Toast />
  <AnnouncementPopup v-if="hasAnnouncementPopup" />
  <AdminComplianceDialog v-if="needsAdminCompliance" />
</template>
