<template>
  <!-- API Key IP ACL Settings -->
  <div class="card" data-settings-section="security-ip-acl">
    <div
      class="border-b border-gray-100 px-6 py-4 dark:border-dark-700"
    >
      <h2 class="text-lg font-semibold text-gray-900 dark:text-white">
        {{ t("admin.settings.apiKeyAcl.title") }}
      </h2>
      <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
        {{ t("admin.settings.apiKeyAcl.description") }}
      </p>
    </div>
    <div class="space-y-5 p-6">
      <div class="grid gap-3 md:grid-cols-[minmax(0,1fr)_minmax(240px,360px)] md:items-center">
        <div>
          <label class="font-medium text-gray-900 dark:text-white">
            {{ t("admin.settings.apiKeyAcl.resolutionMode") }}
          </label>
          <p class="text-sm text-gray-500 dark:text-gray-400">
            {{ t("admin.settings.apiKeyAcl.resolutionModeHint") }}
          </p>
        </div>
        <Select
          :modelValue="form.client_ip_resolution_mode"
          @update:modelValue="form.client_ip_resolution_mode = $event as ClientIPResolutionMode"
          :options="clientIPResolutionModeOptions"
          :searchable="false"
        />
      </div>

      <div v-if="form.client_ip_resolution_mode !== 'direct'">
        <label class="mb-1 block text-sm font-medium text-gray-900 dark:text-white">
          {{ t("admin.settings.apiKeyAcl.trustedProxies") }}
        </label>
        <textarea
          v-model="clientIPTrustedProxiesText"
          class="input min-h-24 font-mono text-sm"
          :placeholder="t('admin.settings.apiKeyAcl.trustedProxiesPlaceholder')"
          spellcheck="false"
        ></textarea>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          {{ t("admin.settings.apiKeyAcl.trustedProxiesHint") }}
        </p>
      </div>

      <dl class="grid gap-3 border-t border-gray-100 pt-4 text-sm dark:border-dark-700 sm:grid-cols-2 lg:grid-cols-4">
        <div>
          <dt class="text-gray-500 dark:text-gray-400">{{ t("admin.settings.apiKeyAcl.activeMode") }}</dt>
          <dd class="mt-1 font-medium text-gray-900 dark:text-white">
            {{ clientIPResolutionModeLabel(t, form.client_ip_resolution_status.mode || form.client_ip_resolution_mode) }}
          </dd>
        </div>
        <div>
          <dt class="text-gray-500 dark:text-gray-400">{{ t("admin.settings.apiKeyAcl.customRules") }}</dt>
          <dd class="mt-1 font-medium text-gray-900 dark:text-white">
            {{ form.client_ip_resolution_status.custom_prefix_count }}
          </dd>
        </div>
        <div>
          <dt class="text-gray-500 dark:text-gray-400">{{ t("admin.settings.apiKeyAcl.cloudflareRules") }}</dt>
          <dd class="mt-1 font-medium text-gray-900 dark:text-white">
            {{ form.client_ip_resolution_status.cloudflare_prefix_count }}
          </dd>
        </div>
        <div>
          <dt class="text-gray-500 dark:text-gray-400">{{ t("admin.settings.apiKeyAcl.cloudflareSource") }}</dt>
          <dd class="mt-1 font-medium text-gray-900 dark:text-white">
            {{ clientIPRangesSourceLabel(t, form.client_ip_resolution_status.cloudflare_ranges_source || 'embedded') }}
          </dd>
        </div>
      </dl>
      <p
        v-if="form.client_ip_resolution_status.cloudflare_last_success_at"
        class="text-xs text-gray-500 dark:text-gray-400"
      >
        {{ t("admin.settings.apiKeyAcl.lastRefresh", { time: clientIPLastRefreshText }) }}
      </p>
    </div>
  </div>
</template>

<script setup lang="ts">
import Select from '@/common/widgets/forms/Select.vue'
import { useSettingsPageContext } from '@/features/admin-settings/presentation/composables/settingsPageContext'
import type { ClientIPResolutionMode } from '@/features/admin-settings/data/dtos/systemSettingsDtos'
import {
  clientIPRangesSourceLabel,
  clientIPResolutionModeLabel,
} from '@/features/admin-settings/presentation/clientIpResolutionLocale'

const {
  clientIPLastRefreshText,
  clientIPResolutionModeOptions,
  clientIPTrustedProxiesText,
  form,
  t,
} = useSettingsPageContext()
</script>
