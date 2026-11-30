<template>
  <div>
    <!-- Affiliate (邀请返利) feature toggle card -->
    <div class="card" data-settings-section="feature-affiliate">
      <div class="border-b border-gray-100 px-6 py-4 dark:border-dark-700">
        <h2 class="text-lg font-semibold text-gray-900 dark:text-white">
          {{ t('admin.settings.features.affiliate.title') }}
        </h2>
        <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
          {{ t('admin.settings.features.affiliate.description') }}
        </p>
        <p class="mt-1.5 text-xs">
          <RouterLink
            to="/admin/affiliates/settings"
            class="inline-flex items-center gap-1 text-primary-600 hover:underline dark:text-primary-400"
          >
            {{ t('admin.settings.features.affiliate.configureLink') }}
            <span aria-hidden="true">→</span>
          </RouterLink>
        </p>
      </div>
      <div class="space-y-5 p-6">
        <div class="flex items-center justify-between gap-6">
          <div>
            <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
              {{ t('admin.settings.features.affiliate.enabled') }}
            </label>
            <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.settings.features.affiliate.enabledHint') }}
            </p>
          </div>
          <Toggle v-model="form.affiliate_enabled" />
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { RouterLink } from 'vue-router'
import Toggle from '@/common/widgets/forms/Toggle.vue'
import { useSettingsPageContext } from '@/features/admin-settings/presentation/composables/settingsPageContext'

const { form, t } = useSettingsPageContext()
</script>
