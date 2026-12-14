<template>
  <AppLayout>
    <div class="mx-auto max-w-6xl space-y-6">
      <!-- Loading State -->
      <div v-if="loading" class="flex items-center justify-center py-12">
        <div
          class="h-8 w-8 animate-spin rounded-full border-b-2 border-primary-600"
        ></div>
      </div>

      <!-- Load Error Retry State -->
      <div
        v-else-if="loadFailed"
        data-testid="settings-load-error"
        role="alert"
        class="mx-auto max-w-2xl rounded-2xl border border-red-200 bg-white p-8 text-center shadow-sm dark:border-red-900/60 dark:bg-dark-800"
      >
        <div class="mx-auto flex h-12 w-12 items-center justify-center rounded-full bg-red-50 text-red-600 dark:bg-red-950/50 dark:text-red-400">
          <Icon name="exclamationTriangle" size="md" />
        </div>
        <h2 class="mt-4 text-lg font-semibold text-gray-900 dark:text-white">
          {{ t("admin.settings.sectionNav.loadErrorTitle") }}
        </h2>
        <p class="mt-2 text-sm text-gray-500 dark:text-gray-400">
          {{ t("admin.settings.sectionNav.loadErrorHint") }}
        </p>
        <p
          v-if="loadErrorMessage"
          class="mt-3 rounded-lg bg-red-50 px-3 py-2 text-xs text-red-700 dark:bg-red-950/40 dark:text-red-300"
        >
          {{ loadErrorMessage }}
        </p>
        <div class="mt-6 flex justify-center">
          <button
            type="button"
            data-testid="settings-retry-load"
            class="btn btn-primary inline-flex items-center gap-2"
            @click="retryLoadSettings"
          >
            <Icon name="refresh" size="sm" />
            {{ t("admin.settings.sectionNav.retryLoad") }}
          </button>
        </div>
      </div>

      <!-- Settings Form -->
      <form v-else @submit.prevent="activeTab !== 'notifications' && saveSettings()" class="space-y-6" novalidate>
        <!-- Tab Navigation + Always-visible Quick Search -->
        <div class="settings-tabs-shell">
          <div class="flex items-center gap-2">
            <nav
              ref="tabList"
              class="settings-tabs-scroll min-w-0 flex-1"
              role="tablist"
              :aria-label="t('admin.settings.title')"
            >
              <div class="settings-tabs">
                <button
                  v-for="tab in settingsTabs"
                  :key="tab.key"
                  :id="`settings-tab-${tab.key}`"
                  type="button"
                  role="tab"
                  :aria-selected="activeTab === tab.key"
                  :tabindex="activeTab === tab.key ? 0 : -1"
                  :class="[
                    'settings-tab',
                    activeTab === tab.key && 'settings-tab-active',
                  ]"
                  @click="selectSettingsTab(tab.key)"
                  @keydown="handleSettingsTabKeydown($event, tab.key)"
                >
                  <span class="settings-tab-icon">
                    <Icon :name="tab.icon" size="sm" />
                  </span>
                  <span class="settings-tab-label">{{
                    t(`admin.settings.tabs.${tab.key}`)
                  }}</span>
                </button>
              </div>
            </nav>

            <div class="h-5 w-px shrink-0 bg-gray-200/80 dark:bg-dark-600/80" aria-hidden="true" />

            <SettingsSearchTrigger
              :active-tab="activeTab"
              :nav-context="navContext"
              @select="selectSettingsTab"
            />
          </div>
        </div>

        <SettingsSectionLayout
          :active-tab="activeTab"
          :requested-section-id="requestedSectionId"
          :nav-context="navContext"
          @select-tab="selectSettingsTab"
          @select-section="updateSettingsSectionQuery"
        >
          <SettingsGeneralTab v-if="mountedTabs.has('general')" v-show="activeTab === 'general'" />
          <SettingsAgreementTab v-if="mountedTabs.has('agreement')" v-show="activeTab === 'agreement'" />
          <SettingsFeaturesTab v-if="mountedTabs.has('features')" v-show="activeTab === 'features'" />
          <SettingsSecurityTab v-if="mountedTabs.has('security')" v-show="activeTab === 'security'" />
          <SettingsUsersTab v-if="mountedTabs.has('users')" v-show="activeTab === 'users'" />
          <SettingsPermissionGroupsTab v-if="mountedTabs.has('permission-groups') && authStore.isAdmin" v-show="activeTab === 'permission-groups'" />
          <SettingsGatewayTab v-if="mountedTabs.has('gateway')" v-show="activeTab === 'gateway'" />
          <SettingsPerformanceTab v-if="mountedTabs.has('performance')" v-show="activeTab === 'performance'" />
          <SettingsPaymentTab v-if="mountedTabs.has('payment')" v-show="activeTab === 'payment'" />
          <SettingsEmailTab v-if="mountedTabs.has('email')" v-show="activeTab === 'email'" />
          <SettingsNotificationsTab v-if="mountedTabs.has('notifications') && authStore.isAdmin" v-show="activeTab === 'notifications'" />
          <SettingsBackupTab v-if="mountedTabs.has('backup')" v-show="activeTab === 'backup'" />

          <template #footer>
            <!-- Save Button -->
            <div v-show="activeTab !== 'backup' && activeTab !== 'permission-groups' && activeTab !== 'notifications'" class="sticky bottom-0 z-20 flex justify-end rounded-xl border border-gray-200 bg-white/95 p-4 shadow-sm backdrop-blur dark:border-dark-700 dark:bg-dark-800/95">
              <button
                type="submit"
                :disabled="saving || loadFailed"
                class="btn btn-primary"
              >
                <svg
                  v-if="saving"
                  class="h-4 w-4 animate-spin"
                  fill="none"
                  viewBox="0 0 24 24"
                >
                  <circle
                    class="opacity-25"
                    cx="12"
                    cy="12"
                    r="10"
                    stroke="currentColor"
                    stroke-width="4"
                  ></circle>
                  <path
                    class="opacity-75"
                    fill="currentColor"
                    d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"
                  ></path>
                </svg>
                {{
                  saving
                    ? t("admin.settings.saving")
                    : t("admin.settings.saveSettings")
                }}
              </button>
            </div>
          </template>
        </SettingsSectionLayout>
      </form>

      <!-- Provider dialogs placed outside the settings form to prevent form submission bubbling -->
      <PaymentProviderDialog
        v-if="showProviderDialog"
        :show="showProviderDialog"
        :saving="providerSaving"
        :editing="editingProvider"
        :all-key-options="providerKeyOptions"
        :enabled-key-options="enabledProviderKeyOptions"
        :all-payment-types="allPaymentTypes"
        :redirect-label="t('admin.settings.payment.easypayRedirect')"
        @close="showProviderDialog = false"
        @save="handleSaveProvider"
      />
      <ConfirmDialog
        :show="showDeleteProviderDialog"
        :title="t('admin.settings.payment.deleteProvider')"
        :message="t('admin.settings.payment.deleteProviderConfirm')"
        :confirm-text="t('common.delete')"
        danger
        @confirm="handleDeleteProvider"
        @cancel="showDeleteProviderDialog = false"
      />
      <!-- 关闭 step-up 开关等敏感保存操作触发的 TOTP 二次验证 -->
      <TotpStepUpDialog :controller="settingsStepUp" />
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import AppLayout from '@/common/widgets/layout/AppLayout.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import ConfirmDialog from '@/common/widgets/feedback/ConfirmDialog.vue'
import TotpStepUpDialog from '@/features/auth/totpStepUpDialog'
import SettingsSearchTrigger from '@/features/admin-settings/presentation/widgets/SettingsSearchTrigger.vue'
import SettingsSectionLayout from '@/features/admin-settings/presentation/widgets/SettingsSectionLayout.vue'
import SettingsGeneralTab from '@/features/admin-settings/presentation/widgets/settings-tabs/SettingsGeneralTab.vue'
import { useAuthStore } from '@/features/auth'
import { computed, defineAsyncComponent, ref, watchPostEffect } from 'vue'
import { useSettingsPage } from '@/features/admin-settings/presentation/composables/useSettingsPage'
import { provideSettingsPageContext } from '@/features/admin-settings/presentation/composables/settingsPageContext'

const PaymentProviderDialog = defineAsyncComponent(() => import('@/features/billing/paymentProviderDialog'))
const SettingsAgreementTab = defineAsyncComponent(() => import('../widgets/settings-tabs/SettingsAgreementTab.vue'))
const SettingsFeaturesTab = defineAsyncComponent(() => import('../widgets/settings-tabs/SettingsFeaturesTab.vue'))
const SettingsSecurityTab = defineAsyncComponent(() => import('../widgets/settings-tabs/SettingsSecurityTab.vue'))
const SettingsUsersTab = defineAsyncComponent(() => import('../widgets/settings-tabs/SettingsUsersTab.vue'))
const SettingsPermissionGroupsTab = defineAsyncComponent(() => import('../widgets/settings-tabs/SettingsPermissionGroupsTab.vue'))
const SettingsGatewayTab = defineAsyncComponent(() => import('../widgets/settings-tabs/SettingsGatewayTab.vue'))
const SettingsPerformanceTab = defineAsyncComponent(() => import('../widgets/settings-tabs/SettingsPerformanceTab.vue'))
const SettingsPaymentTab = defineAsyncComponent(() => import('../widgets/settings-tabs/SettingsPaymentTab.vue'))
const SettingsEmailTab = defineAsyncComponent(() => import('../widgets/settings-tabs/SettingsEmailTab.vue'))
const SettingsNotificationsTab = defineAsyncComponent(() => import('../widgets/settings-tabs/SettingsNotificationsTab.vue'))
const SettingsBackupTab = defineAsyncComponent(() => import('../widgets/settings-tabs/SettingsBackupTab.vue'))

const settingsPage = useSettingsPage()
provideSettingsPageContext(settingsPage)

const authStore = useAuthStore()
const { activeTab, allPaymentTypes, editingProvider, enabledProviderKeyOptions, form, handleDeleteProvider, handleSaveProvider, handleSettingsTabKeydown, loadErrorMessage, loadFailed, loading, mountedTabs, providerKeyOptions, providerSaving, requestedSectionId, retryLoadSettings, saveSettings, saving, selectSettingsTab, settingsStepUp, settingsTabs, showDeleteProviderDialog, showProviderDialog, t, updateSettingsSectionQuery } = settingsPage

const navContext = computed(() => ({
  form,
  isAdmin: authStore.isAdmin,
}))

// Deep links can open a tab beyond the horizontal viewport, especially on phones.
const tabList = ref<HTMLElement>()
watchPostEffect(() => {
  const nav = tabList.value
  const tab = nav?.querySelector<HTMLElement>(`#settings-tab-${activeTab.value}`)
  if (!nav || !tab) return
  const box = tab.getBoundingClientRect()
  const bounds = nav.getBoundingClientRect()
  if (box.left < bounds.left || box.right > bounds.right) {
    nav.scrollLeft += box.left - bounds.left - (bounds.width - box.width) / 2
  }
})
</script>

<style scoped>

/* ============ 系统设置 Tab 导航 ============ */
.settings-tabs-shell {
  @apply sticky z-20 -mx-1 rounded-2xl border border-white/80 bg-white/90 p-1.5 backdrop-blur-xl;
  top: 4.75rem;
  box-shadow:
    0 12px 28px rgb(15 23 42 / 0.07),
    0 1px 0 rgb(255 255 255 / 0.9) inset;
}

.settings-tabs-scroll {
  @apply overflow-x-auto;
  -ms-overflow-style: none;
  scrollbar-width: none;
}

.settings-tabs-scroll::-webkit-scrollbar {
  display: none;
}

.settings-tabs {
  @apply flex w-max min-w-full items-center gap-1;
}

.settings-tab {
  @apply relative isolate flex h-10 shrink-0 items-center justify-center gap-1.5 whitespace-nowrap rounded-xl border border-transparent px-3 text-sm font-medium text-gray-600 outline-none transition-colors duration-200 ease-out dark:text-gray-300;
  flex: 1 0 auto;
  min-width: max-content;
}

@media (min-width: 768px) {
  .settings-tab {
    @apply px-1.5 text-[13px];
  }

  .settings-tab-icon {
    @apply h-6 w-6;
  }
}

.settings-tab::before {
  @apply absolute inset-0 -z-10 rounded-xl opacity-0 transition-opacity duration-200;
  content: "";
  background: linear-gradient(135deg, rgb(248 250 252 / 0.95), rgb(241 245 249 / 0.8));
}

.settings-tab:hover::before,
.settings-tab:focus-visible::before {
  opacity: 1;
}

.settings-tab:focus-visible {
  @apply ring-2 ring-primary-500/40 ring-offset-2 ring-offset-white dark:ring-offset-dark-900;
}

.settings-tab-active {
  @apply border-primary-200/80 bg-white text-primary-700 shadow-sm dark:border-primary-400/30 dark:bg-dark-700/95 dark:text-primary-200;
  box-shadow:
    0 8px 18px rgb(15 23 42 / 0.08),
    0 1px 0 rgb(255 255 255 / 0.92) inset;
}

.settings-tab-active::before {
  opacity: 0;
}

.settings-tab-active::after {
  position: absolute;
  right: 0.75rem;
  bottom: 0.25rem;
  left: 0.75rem;
  height: 2px;
  border-radius: 9999px;
  content: "";
  background: linear-gradient(90deg, #14b8a6, #0ea5e9);
}

.settings-tab-icon {
  @apply flex h-7 w-7 shrink-0 items-center justify-center rounded-lg text-gray-500 transition-colors duration-200 dark:text-gray-400;
}

.settings-tab:hover .settings-tab-icon,
.settings-tab:focus-visible .settings-tab-icon {
  @apply text-gray-700 dark:text-gray-200;
}

.settings-tab-active .settings-tab-icon {
  @apply bg-primary-50 text-primary-600 dark:bg-primary-400/10 dark:text-primary-300;
}

.settings-tab-label {
  @apply whitespace-nowrap leading-none;
}
</style>

<style>
/* Dark-mode overrides for the settings tabs shell. Kept in an UNSCOPED block
   because Vue's scoped-CSS compiler was dropping the `:global(.dark) ...`
   rules in the production build, leaving inactive tabs unreadable on dark. */
.dark .settings-tabs-shell {
  border-color: rgb(51 65 85 / 0.65);
  background: rgb(15 23 42 / 0.86);
  box-shadow:
    0 16px 36px rgb(0 0 0 / 0.28),
    0 1px 0 rgb(255 255 255 / 0.06) inset;
}

.dark .settings-tab::before {
  background: linear-gradient(135deg, rgb(30 41 59 / 0.9), rgb(51 65 85 / 0.62));
}

.dark .settings-tab-active {
  box-shadow:
    0 12px 26px rgb(0 0 0 / 0.22),
    0 1px 0 rgb(255 255 255 / 0.08) inset;
}
</style>
