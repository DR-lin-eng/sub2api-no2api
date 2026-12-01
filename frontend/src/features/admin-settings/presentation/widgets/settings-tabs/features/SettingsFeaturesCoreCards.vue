<template>
  <div class="space-y-6">
        <div class="card" data-settings-section="feature-channel-monitor">
          <div class="border-b border-gray-100 px-6 py-4 dark:border-dark-700">
            <h2 class="text-lg font-semibold text-gray-900 dark:text-white">
              {{ t('admin.settings.features.channelMonitor.title') }}
            </h2>
            <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
              {{ t('admin.settings.features.channelMonitor.description') }}
            </p>
            <p class="mt-1.5 text-xs">
              <RouterLink
                to="/admin/channels/monitor"
                class="inline-flex items-center gap-1 text-primary-600 hover:underline dark:text-primary-400"
              >
                {{ t('admin.settings.features.channelMonitor.configureLink') }}
                <span aria-hidden="true">→</span>
              </RouterLink>
            </p>
          </div>
          <div class="space-y-5 p-6">
            <div class="flex items-center justify-between">
              <div>
                <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
                  {{ t('admin.settings.features.channelMonitor.enabled') }}
                </label>
                <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
                  {{ t('admin.settings.features.channelMonitor.enabledHint') }}
                </p>
              </div>
              <Toggle v-model="form.channel_monitor_enabled" />
            </div>

            <div v-if="form.channel_monitor_enabled">
              <label class="input-label">
                {{ t('admin.settings.features.channelMonitor.defaultInterval') }}
                <span class="text-red-500">*</span>
              </label>
              <input
                v-model.number="form.channel_monitor_default_interval_seconds"
                type="number"
                min="15"
                max="3600"
                class="input"
              />
              <p class="mt-1 text-xs text-gray-400">
                {{ t('admin.settings.features.channelMonitor.defaultIntervalHint') }}
              </p>
            </div>

            <div v-if="form.channel_monitor_enabled">
              <label class="input-label">
                {{ t('admin.settings.features.channelMonitor.timelinePoints') }}
              </label>
              <input
                v-model.number="form.channel_monitor_timeline_points"
                type="number"
                min="1"
                max="60"
                class="input"
              />
              <p class="mt-1 text-xs text-gray-400">
                {{ t('admin.settings.features.channelMonitor.timelinePointsHint') }}
              </p>
            </div>

            <div v-if="form.channel_monitor_enabled">
              <label class="input-label">
                {{ t('admin.settings.features.channelMonitor.latencyUnit') }}
              </label>
              <select
                v-model="form.channel_monitor_latency_unit"
                class="input"
              >
                <option value="ms">
                  {{ t('admin.settings.features.channelMonitor.latencyUnitMs') }}
                </option>
                <option value="s">
                  {{ t('admin.settings.features.channelMonitor.latencyUnitSeconds') }}
                </option>
              </select>
              <p class="mt-1 text-xs text-gray-400">
                {{ t('admin.settings.features.channelMonitor.latencyUnitHint') }}
              </p>
            </div>

            <div v-if="form.channel_monitor_enabled" class="flex items-center justify-between gap-6">
              <div>
                <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
                  {{ t('admin.settings.features.channelMonitor.publicShare') }}
                </label>
                <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
                  {{ t('admin.settings.features.channelMonitor.publicShareHint') }}
                </p>
              </div>
              <Toggle v-model="form.channel_monitor_public_share_enabled" />
            </div>

            <div
              v-if="form.channel_monitor_enabled && form.channel_monitor_public_share_enabled"
              class="flex items-center justify-between gap-6"
            >
              <div>
                <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
                  {{ t('admin.settings.features.channelMonitor.publicShareRequireAuth') }}
                </label>
                <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
                  {{ t('admin.settings.features.channelMonitor.publicShareRequireAuthHint') }}
                </p>
              </div>
              <Toggle v-model="form.channel_monitor_public_share_require_auth" />
            </div>

            <div v-if="form.channel_monitor_enabled" class="flex items-center justify-between gap-6">
              <div>
                <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
                  {{ t('admin.settings.features.channelMonitor.userGroupScope') }}
                </label>
                <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
                  {{ t('admin.settings.features.channelMonitor.userGroupScopeHint') }}
                </p>
              </div>
              <Toggle v-model="form.channel_monitor_user_group_scope" />
            </div>

            <div v-if="form.channel_monitor_enabled">
              <label class="input-label">
                {{ t('admin.settings.features.channelMonitor.passiveMinSamples') }}
              </label>
              <input
                v-model.number="form.channel_monitor_passive_min_samples"
                type="number"
                min="1"
                max="10000"
                class="input"
              />
              <p class="mt-1 text-xs text-gray-400">
                {{ t('admin.settings.features.channelMonitor.passiveMinSamplesHint') }}
              </p>
            </div>

            <div v-if="form.channel_monitor_enabled" class="flex items-center justify-between gap-6">
              <div>
                <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
                  {{ t('admin.settings.features.channelMonitor.userRanking') }}
                </label>
                <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
                  {{ t('admin.settings.features.channelMonitor.userRankingHint') }}
                </p>
              </div>
              <Toggle v-model="form.channel_monitor_user_ranking_enabled" />
            </div>
          </div>
        </div>

        <div class="card" data-settings-section="feature-subscriptions">
          <div class="border-b border-gray-100 px-6 py-4 dark:border-dark-700">
            <h2 class="text-lg font-semibold text-gray-900 dark:text-white">
              {{ t('admin.settings.features.subscriptions.title') }}
            </h2>
            <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
              {{ t('admin.settings.features.subscriptions.description') }}
            </p>
            <p class="mt-1.5 text-xs">
              <RouterLink
                to="/admin/subscriptions"
                class="inline-flex items-center gap-1 text-primary-600 hover:underline dark:text-primary-400"
              >
                {{ t('admin.settings.features.subscriptions.configureLink') }}
                <span aria-hidden="true">→</span>
              </RouterLink>
            </p>
          </div>
          <div class="space-y-5 p-6">
            <div class="flex items-center justify-between gap-6">
              <div>
                <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
                  {{ t('admin.settings.features.subscriptions.enabled') }}
                </label>
                <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
                  {{ t('admin.settings.features.subscriptions.enabledHint') }}
                </p>
              </div>
              <Toggle v-model="form.subscriptions_enabled" />
            </div>
          </div>
        </div>

        <div class="card" data-settings-section="feature-activity-center">
          <div class="border-b border-gray-100 px-6 py-4 dark:border-dark-700">
            <h2 class="text-lg font-semibold text-gray-900 dark:text-white">
              {{ t('admin.settings.features.activityCenter.title') }}
            </h2>
            <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
              {{ t('admin.settings.features.activityCenter.description') }}
            </p>
          </div>
          <div class="space-y-5 p-6">
            <div class="flex items-center justify-between gap-6">
              <div>
                <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
                  {{ t('admin.settings.features.activityCenter.enabled') }}
                </label>
                <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
                  {{ t('admin.settings.features.activityCenter.enabledHint') }}
                </p>
              </div>
              <Toggle v-model="form.activity_center_enabled" />
            </div>
          </div>
        </div>

        <div class="card" data-settings-section="feature-media-studio">
          <div class="border-b border-gray-100 px-6 py-4 dark:border-dark-700">
            <h2 class="text-lg font-semibold text-gray-900 dark:text-white">
              {{ t('admin.settings.features.mediaStudio.title') }}
            </h2>
            <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
              {{ t('admin.settings.features.mediaStudio.description') }}
            </p>
          </div>
          <div class="space-y-5 p-6">
            <div class="flex items-center justify-between gap-6">
              <div>
                <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
                  {{ t('admin.settings.features.mediaStudio.enabled') }}
                </label>
                <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
                  {{ t('admin.settings.features.mediaStudio.enabledHint') }}
                </p>
              </div>
              <Toggle v-model="form.media_studio_enabled" />
            </div>
          </div>
        </div>

        <div class="card" data-settings-section="feature-custom-model-config">
          <div class="border-b border-gray-100 px-6 py-4 dark:border-dark-700">
            <h2 class="text-lg font-semibold text-gray-900 dark:text-white">
              {{ t('admin.settings.features.customModelConfig.title') }}
            </h2>
            <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
              {{ t('admin.settings.features.customModelConfig.description') }}
            </p>
          </div>
          <div class="space-y-5 p-6">
            <div class="flex items-center justify-between gap-6">
              <div>
                <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
                  {{ t('admin.settings.features.customModelConfig.enabled') }}
                </label>
                <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
                  {{ t('admin.settings.features.customModelConfig.enabledHint') }}
                </p>
              </div>
              <Toggle v-model="form.custom_model_config_enabled" />
            </div>
          </div>
        </div>

        <div class="card" data-settings-section="feature-ipv6-egress">
          <div class="border-b border-gray-100 px-6 py-4 dark:border-dark-700">
            <h2 class="text-lg font-semibold text-gray-900 dark:text-white">
              {{ t('admin.settings.features.ipv6Egress.title') }}
            </h2>
            <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
              {{ t('admin.settings.features.ipv6Egress.description') }}
            </p>
          </div>
          <div class="space-y-5 p-6">
            <div class="flex items-center justify-between gap-6">
              <div>
                <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
                  {{ t('admin.settings.features.ipv6Egress.enabled') }}
                </label>
                <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
                  {{ t('admin.settings.features.ipv6Egress.enabledHint') }}
                </p>
              </div>
              <Toggle v-model="form.ipv6_egress_ui_enabled" />
            </div>
          </div>
        </div>

        <div class="card" data-settings-section="feature-support-chat">
          <div class="border-b border-gray-100 px-6 py-4 dark:border-dark-700">
            <h2 class="text-lg font-semibold text-gray-900 dark:text-white">
              {{ t('admin.settings.features.supportChat.title') }}
            </h2>
            <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
              {{ t('admin.settings.features.supportChat.description') }}
            </p>
          </div>
          <div class="space-y-5 p-6">
            <div class="flex items-center justify-between gap-6">
              <div>
                <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
                  {{ t('admin.settings.features.supportChat.enabled') }}
                </label>
                <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
                  {{ t('admin.settings.features.supportChat.enabledHint') }}
                </p>
              </div>
              <Toggle v-model="form.support_chat_enabled" />
            </div>

            <div class="flex items-center justify-between gap-6 border-t border-gray-100 pt-5 dark:border-dark-700">
              <div>
                <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
                  {{ t('admin.settings.features.supportChat.retentionEnabled') }}
                </label>
                <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
                  {{ t('admin.settings.features.supportChat.retentionEnabledHint') }}
                </p>
              </div>
              <Toggle v-model="form.support_chat_retention_enabled" />
            </div>

            <div :class="{ 'opacity-50': !form.support_chat_retention_enabled }">
              <label for="support-chat-retention-days" class="input-label">
                {{ t('admin.settings.features.supportChat.retentionDays') }}
              </label>
              <input
                id="support-chat-retention-days"
                v-model.number="form.support_chat_retention_days"
                type="number"
                min="0"
                max="3650"
                step="1"
                class="input"
                :disabled="!form.support_chat_retention_enabled"
                aria-describedby="support-chat-retention-hint"
              />
              <p id="support-chat-retention-hint" class="mt-1 text-xs text-gray-400">
                {{ t('admin.settings.features.supportChat.retentionDaysHint') }}
              </p>
              <p class="mt-1 text-xs text-amber-600 dark:text-amber-400">
                {{ t('admin.settings.features.supportChat.retentionFinancialHint') }}
              </p>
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
