<template>
  <!-- Usage Records Settings -->
  <div class="card" data-settings-section="gateway-usage-records">
    <div class="border-b border-gray-100 px-6 py-4 dark:border-dark-700">
      <h2 class="text-lg font-semibold text-gray-900 dark:text-white">
        {{ t('admin.settings.usageRecords.title') }}
      </h2>
      <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
        {{ t('admin.settings.usageRecords.description') }}
      </p>
    </div>
    <div class="space-y-4 p-6">
      <!-- User usage details visibility -->
      <div class="flex items-center justify-between gap-4">
        <div>
          <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
            {{ t('admin.settings.user_usage_detail_view.label') }}
          </label>
          <p class="text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.settings.user_usage_detail_view.description') }}
          </p>
        </div>
        <label class="toggle shrink-0">
          <input
            v-model="form.allow_user_view_usage_details"
            data-testid="allow-user-view-usage-details"
            type="checkbox"
          />
          <span class="toggle-slider"></span>
        </label>
      </div>
      <!-- User error requests visibility -->
      <div class="flex items-center justify-between gap-4 border-t border-gray-100 pt-4 dark:border-dark-700">
        <div>
          <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
            {{ t('admin.settings.user_error_view.label') }}
          </label>
          <p class="text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.settings.user_error_view.description') }}
          </p>
        </div>
        <label class="toggle shrink-0">
          <input v-model="form.allow_user_view_error_requests" type="checkbox" />
          <span class="toggle-slider"></span>
        </label>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useSettingsPageContext } from '@/features/admin-settings/presentation/composables/settingsPageContext'

const { form, t } = useSettingsPageContext()
</script>
