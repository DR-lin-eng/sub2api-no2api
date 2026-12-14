<template>
  <section
    v-if="form.frontend_assets && form.frontend_asset_origins?.length"
    aria-labelledby="asset-delivery-title"
    class="card"
    data-settings-section="frontend-assets"
    data-testid="frontend-assets"
  >
    <div class="flex items-center justify-between gap-4 border-b border-gray-100 px-6 py-4 dark:border-dark-700">
      <div>
        <h2 id="asset-delivery-title" class="text-lg font-semibold text-gray-900 dark:text-white">
          {{ t('admin.settings.site.assets.title') }}
        </h2>
        <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
          {{ t('admin.settings.site.assets.description') }}
        </p>
      </div>
      <Toggle
        v-model="form.frontend_assets.enabled"
        :aria-label="t('admin.settings.site.assets.title')"
        data-testid="frontend-assets-enable"
      />
    </div>
    <div class="space-y-4 px-4 py-5 sm:px-6">
      <div class="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <label
          v-for="source in sources"
          :key="source.key"
          class="min-w-0 text-sm font-medium text-gray-700 dark:text-gray-300"
        >
          {{ t(source.label) }}
          <select
            v-model="form.frontend_assets[source.key]"
            class="input mt-2 w-full truncate"
            :data-testid="'frontend-assets-' + source.key"
          >
            <option value="local">{{ t('admin.settings.site.assets.local') }}</option>
            <option v-for="url in form.frontend_asset_origins" :key="url" :value="url">{{ url }}</option>
          </select>
        </label>
      </div>
      <label class="block text-sm font-medium text-gray-700 dark:text-gray-300">
        {{ t('admin.settings.site.assets.unknown') }}
        <select v-model="form.frontend_assets.unknown_region" class="input mt-2 w-full" data-testid="frontend-assets-unknown">
          <option value="local">{{ t('admin.settings.site.assets.local') }}</option>
          <option value="cn">{{ t('admin.settings.site.assets.followChina') }}</option>
          <option value="global">{{ t('admin.settings.site.assets.followGlobal') }}</option>
        </select>
      </label>
      <p class="text-sm text-gray-500 dark:text-gray-400">
        {{ form.frontend_assets.enabled ? t('admin.settings.site.assets.hint') : t('admin.settings.site.assets.disabled') }}
      </p>
      <p class="break-words text-xs leading-5 text-amber-700 dark:text-amber-400">
        {{ t('admin.settings.site.assets.trust') }}
      </p>
    </div>
  </section>
</template>

<script setup lang="ts">
import Toggle from '@/common/widgets/forms/Toggle.vue'
import { useSettingsPageContext } from '@/features/admin-settings/presentation/composables/settingsPageContext'

const { form, t } = useSettingsPageContext()
const sources = [
  { key: 'china_origin', label: 'admin.settings.site.assets.china' },
  { key: 'global_origin', label: 'admin.settings.site.assets.global' },
] as const
</script>
