<template>
  <AppLayout>
    <div class="mx-auto max-w-5xl space-y-6">
      <!-- Top Navigation Bar -->
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex flex-wrap items-center gap-2">
          <RouterLink to="/admin/affiliates/dashboard" class="btn btn-secondary btn-sm">
            <Icon name="chart" size="xs" class="mr-1" />
            {{ t('nav.affiliateDashboard') }}
          </RouterLink>
          <RouterLink to="/admin/affiliates/invites" class="btn btn-secondary btn-sm">
            <Icon name="userPlus" size="xs" class="mr-1" />
            {{ t('nav.affiliateInviteRecords') }}
          </RouterLink>
          <RouterLink to="/admin/affiliates/rebates" class="btn btn-secondary btn-sm">
            <Icon name="dollar" size="xs" class="mr-1" />
            {{ t('nav.affiliateRebateRecords') }}
          </RouterLink>
          <RouterLink to="/admin/affiliates/transfers" class="btn btn-secondary btn-sm">
            <Icon name="creditCard" size="xs" class="mr-1" />
            {{ t('nav.affiliateTransferRecords') }}
          </RouterLink>
        </div>

        <RouterLink
          to="/admin/settings?tab=features&section=feature-affiliate"
          class="inline-flex items-center gap-1.5 text-xs font-medium text-primary-600 hover:underline dark:text-primary-400"
        >
          <Icon name="sliders" size="xs" />
          {{ t('admin.affiliates.settingsPage.featureSwitchLink') }}
        </RouterLink>
      </div>

      <!-- Loading state -->
      <div v-if="settingsLoading" class="flex items-center justify-center py-12">
        <LoadingSpinner />
      </div>

      <template v-else>
        <!-- Feature disabled notice -->
        <div
          v-if="!settings.affiliate_enabled"
          data-testid="affiliate-disabled-banner"
          class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-800 dark:border-amber-700/40 dark:bg-amber-900/20 dark:text-amber-300"
        >
          <div class="flex items-center gap-2">
            <Icon name="exclamationTriangle" size="sm" class="shrink-0" />
            <span>{{ t('admin.affiliates.settingsPage.disabledBanner') }}</span>
          </div>
          <RouterLink
            to="/admin/settings?tab=features&section=feature-affiliate"
            class="font-medium underline hover:no-underline"
          >
            {{ t('admin.affiliates.settingsPage.goEnable') }} →
          </RouterLink>
        </div>

        <!-- Card 1: Global Rebate Rules -->
        <form class="card" @submit.prevent="saveSettings">
          <div class="flex flex-wrap items-center justify-between gap-3 border-b border-gray-100 px-6 py-4 dark:border-dark-700">
            <div>
              <h2 class="text-lg font-semibold text-gray-900 dark:text-white">
                {{ t('admin.affiliates.settingsPage.rulesTitle') }}
              </h2>
              <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
                {{ t('admin.affiliates.settingsPage.rulesDescription') }}
              </p>
            </div>
            <span
              class="inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-medium"
              :class="settings.affiliate_enabled
                ? 'bg-emerald-100 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300'
                : 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300'"
            >
              <span
                class="h-1.5 w-1.5 rounded-full"
                :class="settings.affiliate_enabled ? 'bg-emerald-500' : 'bg-gray-400'"
              />
              {{ settings.affiliate_enabled
                ? t('admin.affiliates.settingsPage.statusEnabled')
                : t('admin.affiliates.settingsPage.statusDisabled') }}
            </span>
          </div>

          <div class="space-y-6 p-6">
            <div class="flex items-center justify-between gap-6">
              <div>
                <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
                  {{ t('admin.settings.features.affiliate.adminRechargeRebate') }}
                </label>
                <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
                  {{ t('admin.settings.features.affiliate.adminRechargeRebateHint') }}
                </p>
              </div>
              <Toggle v-model="settings.affiliate_admin_recharge_enabled" />
            </div>

            <div class="grid grid-cols-1 gap-5 md:grid-cols-2">
              <div>
                <label class="input-label">
                  {{ t('admin.settings.features.affiliate.rebateRate') }}
                </label>
                <div class="relative">
                  <input
                    v-model.number="settings.affiliate_rebate_rate"
                    data-testid="affiliate-rebate-rate-input"
                    type="number"
                    step="0.01"
                    min="0"
                    max="100"
                    class="input pr-8"
                    placeholder="20"
                  />
                  <span class="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-gray-400">%</span>
                </div>
                <p class="mt-1 text-xs text-gray-400">
                  {{ t('admin.settings.features.affiliate.rebateRateHint') }}
                </p>
              </div>

              <div>
                <label class="input-label">
                  {{ t('admin.settings.features.affiliate.freezeHours') }}
                </label>
                <input
                  v-model.number="settings.affiliate_rebate_freeze_hours"
                  data-testid="affiliate-freeze-hours-input"
                  type="number"
                  step="1"
                  min="0"
                  max="720"
                  class="input"
                />
                <p class="mt-1 text-xs text-gray-400">
                  {{ t('admin.settings.features.affiliate.freezeHoursDesc') }}
                </p>
              </div>

              <div>
                <label class="input-label">
                  {{ t('admin.settings.features.affiliate.durationDays') }}
                </label>
                <input
                  v-model.number="settings.affiliate_rebate_duration_days"
                  data-testid="affiliate-duration-days-input"
                  type="number"
                  step="1"
                  min="0"
                  max="3650"
                  class="input"
                />
                <p class="mt-1 text-xs text-gray-400">
                  {{ t('admin.settings.features.affiliate.durationDaysDesc') }}
                </p>
              </div>

              <div>
                <label class="input-label">
                  {{ t('admin.settings.features.affiliate.perInviteeCap') }}
                </label>
                <input
                  v-model.number="settings.affiliate_rebate_per_invitee_cap"
                  data-testid="affiliate-per-invitee-cap-input"
                  type="number"
                  step="0.01"
                  min="0"
                  class="input"
                />
                <p class="mt-1 text-xs text-gray-400">
                  {{ t('admin.settings.features.affiliate.perInviteeCapDesc') }}
                </p>
              </div>
            </div>
          </div>

          <div class="flex justify-end border-t border-gray-100 bg-gray-50/50 px-6 py-3.5 dark:border-dark-700 dark:bg-dark-800/40">
            <button
              type="submit"
              data-testid="save-affiliate-settings"
              class="btn btn-primary"
              :disabled="settingsSaving"
            >
              {{ settingsSaving ? t('common.saving') : t('common.save') }}
            </button>
          </div>
        </form>

        <!-- Card 2: Exclusive Per-User Overrides -->
        <div class="card" data-testid="affiliate-custom-users-card">
          <div class="flex flex-wrap items-center justify-between gap-3 border-b border-gray-100 px-6 py-4 dark:border-dark-700">
            <div>
              <h2 class="text-lg font-semibold text-gray-900 dark:text-white">
                {{ t('admin.settings.features.affiliate.customUsers.title') }}
              </h2>
              <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
                {{ t('admin.settings.features.affiliate.customUsers.description') }}
              </p>
            </div>
            <button
              type="button"
              data-testid="add-custom-affiliate-user"
              class="btn btn-primary btn-sm"
              @click="openAffiliateModal(null)"
            >
              + {{ t('admin.settings.features.affiliate.customUsers.addButton') }}
            </button>
          </div>

          <div class="space-y-4 p-6">
            <div class="flex flex-wrap items-center gap-2">
              <input
                v-model="affiliateState.search"
                type="text"
                class="input flex-1"
                :placeholder="t('admin.settings.features.affiliate.customUsers.searchPlaceholder')"
                @input="onAffiliateSearchInput"
              />
              <button
                v-if="affiliateState.selected.length > 0"
                type="button"
                class="btn btn-secondary btn-sm"
                @click="openAffiliateBatchModal"
              >
                {{ t('admin.settings.features.affiliate.customUsers.batchButton', { count: affiliateState.selected.length }) }}
              </button>
            </div>

            <div class="overflow-x-auto rounded-lg border border-gray-200 dark:border-dark-700">
              <table class="min-w-full divide-y divide-gray-200 dark:divide-dark-700">
                <thead class="bg-gray-50 dark:bg-dark-800">
                  <tr>
                    <th class="px-3 py-2 text-left">
                      <input
                        type="checkbox"
                        :checked="affiliateState.entries.length > 0 && affiliateState.selected.length === affiliateState.entries.length"
                        @change="toggleAffiliateSelectAll"
                      />
                    </th>
                    <th class="px-3 py-2 text-left text-xs font-medium uppercase text-gray-500">{{ t('admin.settings.features.affiliate.customUsers.col.email') }}</th>
                    <th class="px-3 py-2 text-left text-xs font-medium uppercase text-gray-500">{{ t('admin.settings.features.affiliate.customUsers.col.username') }}</th>
                    <th class="px-3 py-2 text-left text-xs font-medium uppercase text-gray-500">{{ t('admin.settings.features.affiliate.customUsers.col.code') }}</th>
                    <th class="px-3 py-2 text-left text-xs font-medium uppercase text-gray-500">{{ t('admin.settings.features.affiliate.customUsers.col.rate') }}</th>
                    <th class="px-3 py-2 text-left text-xs font-medium uppercase text-gray-500">{{ t('admin.settings.features.affiliate.customUsers.col.actions') }}</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-gray-200 bg-white dark:divide-dark-700 dark:bg-dark-900">
                  <tr v-if="affiliateState.loading">
                    <td colspan="6" class="px-3 py-6 text-center text-sm text-gray-500">
                      {{ t('common.loading') }}
                    </td>
                  </tr>
                  <tr v-else-if="affiliateState.entries.length === 0">
                    <td colspan="6" class="px-3 py-6 text-center text-sm text-gray-500">
                      {{ t('admin.settings.features.affiliate.customUsers.empty') }}
                    </td>
                  </tr>
                  <tr v-for="entry in affiliateState.entries" :key="entry.user_id">
                    <td class="px-3 py-2">
                      <input
                        type="checkbox"
                        :checked="affiliateState.selected.includes(entry.user_id)"
                        @change="toggleAffiliateSelect(entry.user_id)"
                      />
                    </td>
                    <td class="px-3 py-2 text-sm text-gray-900 dark:text-white">{{ entry.email }}</td>
                    <td class="px-3 py-2 text-sm text-gray-600 dark:text-gray-300">{{ entry.username }}</td>
                    <td class="px-3 py-2 text-sm font-mono">
                      {{ entry.aff_code }}
                      <span
                        v-if="entry.aff_code_custom"
                        class="ml-1 inline-block rounded bg-primary-100 px-1.5 py-0.5 text-[10px] font-medium text-primary-700 dark:bg-primary-900/30 dark:text-primary-300"
                      >{{ t('admin.settings.features.affiliate.customUsers.customBadge') }}</span>
                    </td>
                    <td class="px-3 py-2 text-sm">
                      <span v-if="entry.aff_rebate_rate_percent != null">{{ entry.aff_rebate_rate_percent }}%</span>
                      <span v-else class="text-gray-400">{{ t('admin.settings.features.affiliate.customUsers.useGlobal') }}</span>
                    </td>
                    <td class="px-3 py-2 text-sm">
                      <div class="flex items-center gap-2">
                        <button type="button" class="text-primary-600 hover:underline" @click="openAffiliateModal(entry)">
                          {{ t('common.edit') }}
                        </button>
                        <button
                          type="button"
                          class="text-red-600 hover:underline"
                          @click="askResetAffiliateUser(entry)"
                        >
                          {{ t('common.delete') }}
                        </button>
                      </div>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>

            <div v-if="affiliateState.total > affiliateState.pageSize" class="flex items-center justify-between text-sm">
              <span class="text-gray-500">
                {{ t('admin.settings.features.affiliate.customUsers.totalLabel', { total: affiliateState.total }) }}
              </span>
              <div class="flex items-center gap-2">
                <button
                  type="button"
                  class="btn btn-secondary btn-sm"
                  :disabled="affiliateState.page <= 1"
                  @click="changeAffiliatePage(affiliateState.page - 1)"
                >
                  {{ t('pagination.previous') }}
                </button>
                <span class="text-gray-500">{{ affiliateState.page }} / {{ Math.max(1, Math.ceil(affiliateState.total / affiliateState.pageSize)) }}</span>
                <button
                  type="button"
                  class="btn btn-secondary btn-sm"
                  :disabled="affiliateState.page >= Math.ceil(affiliateState.total / affiliateState.pageSize)"
                  @click="changeAffiliatePage(affiliateState.page + 1)"
                >
                  {{ t('pagination.next') }}
                </button>
              </div>
            </div>
          </div>
        </div>
      </template>

      <!-- Affiliate add/edit modal -->
      <div
        v-if="affiliateModal.open"
        class="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4"
        @click.self="closeAffiliateModal"
      >
        <div class="w-full max-w-md rounded-lg bg-white p-6 shadow-xl dark:bg-dark-900">
          <h3 class="mb-4 text-lg font-semibold">
            {{ affiliateModal.mode === 'add' ? t('admin.settings.features.affiliate.modal.addTitle') : t('admin.settings.features.affiliate.modal.editTitle') }}
          </h3>
          <div class="space-y-4">
            <div v-if="affiliateModal.mode === 'add'">
              <label class="input-label">{{ t('admin.settings.features.affiliate.modal.userLabel') }}</label>
              <div
                v-if="affiliateModal.selectedUser"
                class="flex items-center justify-between rounded-md border border-primary-200 bg-primary-50 px-3 py-2 dark:border-primary-700/50 dark:bg-primary-900/20"
              >
                <div class="text-sm">
                  <span class="font-medium text-gray-900 dark:text-white">{{ affiliateModal.selectedUser.email }}</span>
                  <span class="ml-1 text-xs text-gray-500">({{ affiliateModal.selectedUser.username }})</span>
                </div>
                <button
                  type="button"
                  class="text-lg leading-none text-gray-400 hover:text-red-600"
                  :title="t('admin.settings.features.affiliate.modal.changeUser')"
                  @click="clearSelectedAffiliateUser"
                >
                  ×
                </button>
              </div>
              <template v-else>
                <input
                  v-model="affiliateModal.userQuery"
                  type="text"
                  class="input"
                  :placeholder="t('admin.settings.features.affiliate.modal.userPlaceholder')"
                  @input="onAffiliateUserSearchInput"
                />
                <div
                  v-if="affiliateModal.userResults.length > 0"
                  class="mt-1 max-h-40 overflow-y-auto rounded border border-gray-200 dark:border-dark-700"
                >
                  <button
                    v-for="u in affiliateModal.userResults"
                    :key="u.id"
                    type="button"
                    class="w-full px-3 py-1.5 text-left text-sm hover:bg-gray-100 dark:hover:bg-dark-800"
                    @click="selectAffiliateUser(u)"
                  >
                    {{ u.email }} <span class="text-xs text-gray-500">({{ u.username }})</span>
                  </button>
                </div>
              </template>
            </div>
            <div v-else>
              <label class="input-label">{{ t('admin.settings.features.affiliate.modal.userLabel') }}</label>
              <input
                type="text"
                class="input"
                :value="affiliateModal.editingEntry ? affiliateModal.editingEntry.email : ''"
                disabled
              />
            </div>

            <div>
              <label class="input-label">{{ t('admin.settings.features.affiliate.modal.codeLabel') }}</label>
              <input
                v-model="affiliateModal.code"
                type="text"
                class="input font-mono"
                :placeholder="t('admin.settings.features.affiliate.modal.codePlaceholder')"
                maxlength="32"
              />
              <p class="mt-1 text-xs text-gray-400">
                {{ t('admin.settings.features.affiliate.modal.codeHint') }}
              </p>
            </div>

            <div>
              <label class="input-label">{{ t('admin.settings.features.affiliate.modal.rateLabel') }}</label>
              <div class="relative">
                <input
                  v-model="affiliateModal.rate"
                  type="number"
                  step="0.01"
                  min="0"
                  max="100"
                  class="input pr-8"
                  :placeholder="t('admin.settings.features.affiliate.modal.ratePlaceholder')"
                />
                <span class="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-gray-400">%</span>
              </div>
              <p class="mt-1 text-xs text-gray-400">
                {{ t('admin.settings.features.affiliate.modal.rateHint') }}
              </p>
            </div>
          </div>

          <div class="mt-6 flex items-center justify-between gap-3">
            <p
              v-if="!affiliateModalCanSubmit"
              class="text-xs text-gray-500 dark:text-gray-400"
            >
              {{ t('admin.settings.features.affiliate.modal.errorEmpty') }}
            </p>
            <span v-else></span>
            <div class="flex gap-2">
              <button type="button" class="btn btn-secondary" @click="closeAffiliateModal">
                {{ t('common.cancel') }}
              </button>
              <button
                type="button"
                class="btn btn-primary"
                :disabled="affiliateModal.saving || !affiliateModalCanSubmit"
                @click="submitAffiliateModal"
              >
                {{ affiliateModal.saving ? t('common.saving') : t('common.save') }}
              </button>
            </div>
          </div>
        </div>
      </div>

      <!-- Affiliate batch rate modal -->
      <div
        v-if="affiliateBatchModal.open"
        class="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4"
        @click.self="affiliateBatchModal.open = false"
      >
        <div class="w-full max-w-md rounded-lg bg-white p-6 shadow-xl dark:bg-dark-900">
          <h3 class="mb-4 text-lg font-semibold">
            {{ t('admin.settings.features.affiliate.batchModal.title', { count: affiliateState.selected.length }) }}
          </h3>
          <p class="mb-4 text-sm text-gray-500">
            {{ t('admin.settings.features.affiliate.batchModal.hint') }}
          </p>
          <div class="relative">
            <input
              v-model="affiliateBatchModal.rate"
              type="number"
              step="0.01"
              min="0"
              max="100"
              class="input pr-8"
              :placeholder="t('admin.settings.features.affiliate.batchModal.placeholder')"
            />
            <span class="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-gray-400">%</span>
          </div>
          <p class="mt-2 text-xs text-gray-400">
            {{ t('admin.settings.features.affiliate.batchModal.clearHint') }}
          </p>
          <div class="mt-6 flex justify-end gap-2">
            <button type="button" class="btn btn-secondary" @click="affiliateBatchModal.open = false">
              {{ t('common.cancel') }}
            </button>
            <button
              type="button"
              class="btn btn-primary"
              :disabled="affiliateBatchModal.saving"
              @click="submitAffiliateBatchModal"
            >
              {{ affiliateBatchModal.saving ? t('common.saving') : t('common.save') }}
            </button>
          </div>
        </div>
      </div>

      <ConfirmDialog
        :show="affiliateConfirmDialog.show"
        :title="affiliateConfirmDialog.title"
        :message="affiliateConfirmDialog.message"
        :confirm-text="affiliateConfirmDialog.confirmText"
        danger
        @confirm="handleAffiliateConfirm"
        @cancel="cancelAffiliateConfirm"
      />
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { onMounted } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/common/widgets/layout/AppLayout.vue'
import Toggle from '@/common/widgets/forms/Toggle.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import LoadingSpinner from '@/common/widgets/feedback/LoadingSpinner.vue'
import ConfirmDialog from '@/common/widgets/feedback/ConfirmDialog.vue'
import { useAdminAffiliateSettings } from '@/features/affiliate/presentation/composables/useAdminAffiliateSettings'

const { t } = useI18n()
const {
  settings,
  settingsLoading,
  settingsSaving,
  loadSettings,
  saveSettings,
  affiliateBatchModal,
  affiliateConfirmDialog,
  affiliateModal,
  affiliateModalCanSubmit,
  affiliateState,
  askResetAffiliateUser,
  cancelAffiliateConfirm,
  changeAffiliatePage,
  clearSelectedAffiliateUser,
  closeAffiliateModal,
  handleAffiliateConfirm,
  loadAffiliateUsers,
  onAffiliateSearchInput,
  onAffiliateUserSearchInput,
  openAffiliateBatchModal,
  openAffiliateModal,
  selectAffiliateUser,
  submitAffiliateBatchModal,
  submitAffiliateModal,
  toggleAffiliateSelect,
  toggleAffiliateSelectAll,
} = useAdminAffiliateSettings()

onMounted(() => {
  void loadSettings()
  void loadAffiliateUsers()
})
</script>
