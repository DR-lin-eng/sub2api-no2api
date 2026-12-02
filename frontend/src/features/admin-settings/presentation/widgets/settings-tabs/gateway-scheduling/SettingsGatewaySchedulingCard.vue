<template>
  <!-- Gateway Scheduling Settings -->
  <div class="card" data-settings-section="gateway-scheduling">
    <div
      class="border-b border-gray-100 px-6 py-4 dark:border-dark-700"
    >
      <h2 class="text-lg font-semibold text-gray-900 dark:text-white">
        {{ t("admin.settings.scheduling.title") }}
      </h2>
      <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
        {{ t("admin.settings.scheduling.description") }}
      </p>
    </div>
    <div class="space-y-5 p-6">
      <div class="flex items-center justify-between">
        <div>
          <label
            class="text-sm font-medium text-gray-700 dark:text-gray-300"
          >
            {{ t("admin.settings.scheduling.allowUngroupedKey") }}
          </label>
          <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
            {{ t("admin.settings.scheduling.allowUngroupedKeyHint") }}
          </p>
        </div>
        <Toggle v-model="form.allow_ungrouped_key_scheduling" />
      </div>

      <div
        class="flex items-center justify-between border-t border-gray-100 pt-5 dark:border-dark-700"
      >
        <div>
          <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
            {{ t("admin.settings.scheduling.contentSessionBurstBalance") }}
          </label>
          <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
            {{ t("admin.settings.scheduling.contentSessionBurstBalanceHint") }}
          </p>
        </div>
        <Toggle
          v-model="form.openai_content_session_burst_balance_enabled"
          data-testid="openai-content-session-burst-balance-toggle"
        />
      </div>

      <div class="flex items-center justify-between border-t border-gray-100 pt-5 dark:border-dark-700">
        <div>
          <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
            {{ t("admin.settings.scheduling.sessionIDRateLimit") }}
          </label>
          <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
            {{ t("admin.settings.scheduling.sessionIDRateLimitHint") }}
          </p>
        </div>
        <Toggle v-model="form.openai_session_id_rate_limit_enabled" data-testid="openai-session-id-rate-limit-toggle" />
      </div>

      <div v-if="form.openai_session_id_rate_limit_enabled" class="flex flex-col gap-2 border-t border-gray-100 pt-5 dark:border-dark-700 sm:flex-row sm:items-center sm:justify-between">
        <label for="openai-session-id-rate-limit-per-minute" class="text-sm text-gray-700 dark:text-gray-300">
          {{ t("admin.settings.scheduling.sessionIDRateLimitPerMinute") }}
        </label>
        <input id="openai-session-id-rate-limit-per-minute" v-model.number="form.openai_session_id_rate_limit_per_minute" class="input w-full sm:w-32" type="number" min="0" max="1000000" step="1" data-testid="openai-session-id-rate-limit-per-minute" />
      </div>

      <div class="flex items-center justify-between border-t border-gray-100 pt-5 dark:border-dark-700">
        <div>
          <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
            {{ t("admin.settings.scheduling.oauthGatewayRateLimit") }}
          </label>
          <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
            {{ t("admin.settings.scheduling.oauthGatewayRateLimitHint") }}
          </p>
        </div>
        <Toggle v-model="form.openai_oauth_gateway_rate_limit_enabled" data-testid="openai-oauth-gateway-rate-limit-toggle" />
      </div>

      <div v-if="form.openai_oauth_gateway_rate_limit_enabled" class="grid grid-cols-1 gap-4 border-t border-gray-100 pt-5 dark:border-dark-700 sm:grid-cols-2">
        <label class="text-sm text-gray-700 dark:text-gray-300">
          <span class="mb-2 block">{{ t("admin.settings.scheduling.oauthGatewayRateLimitRPM") }}</span>
          <input v-model.number="form.openai_oauth_gateway_rate_limit_rpm" class="input w-full" type="number" min="1" max="1000000" step="1" data-testid="openai-oauth-gateway-rate-limit-rpm" />
        </label>
        <label class="text-sm text-gray-700 dark:text-gray-300">
          <span class="mb-2 block">{{ t("admin.settings.scheduling.oauthGatewayRateLimitBurst") }}</span>
          <input v-model.number="form.openai_oauth_gateway_rate_limit_burst" class="input w-full" type="number" min="1" max="1000000" step="1" data-testid="openai-oauth-gateway-rate-limit-burst" />
        </label>
      </div>

      <div class="flex items-center justify-between border-t border-gray-100 pt-5 dark:border-dark-700">
        <div>
          <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
            {{ t("admin.settings.scheduling.requestIntegrityObserve") }}
          </label>
          <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
            {{ t("admin.settings.scheduling.requestIntegrityObserveHint") }}
          </p>
        </div>
        <Toggle v-model="form.openai_request_integrity_observe_enabled" data-testid="openai-request-integrity-observe-toggle" />
      </div>

      <div
        v-if="!form.openai_advanced_scheduler_enabled"
        class="flex items-center justify-between border-t border-gray-100 pt-5 dark:border-dark-700"
      >
        <div>
          <label
            class="text-sm font-medium text-gray-700 dark:text-gray-300"
          >
            {{ t("admin.settings.openaiExperimentalScheduler.lowRatePriorityTitle") }}
          </label>
          <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
            {{
              t("admin.settings.openaiExperimentalScheduler.lowRatePriorityDescription")
            }}
          </p>
        </div>
        <Toggle
          v-model="form.openai_low_upstream_rate_priority_enabled"
          data-testid="openai-low-rate-priority-toggle"
        />
      </div>

      <div
        v-if="!form.openai_advanced_scheduler_enabled && form.openai_low_upstream_rate_priority_enabled"
        class="flex flex-col items-stretch gap-3 border-t border-gray-100 pt-5 sm:flex-row sm:items-start sm:justify-between sm:gap-6 dark:border-dark-700"
      >
        <div class="min-w-0">
          <label
            class="text-sm font-medium text-gray-700 dark:text-gray-300"
            for="openai-oauth-scheduling-rate-multiplier"
          >
            {{ t("admin.settings.openaiExperimentalScheduler.oauthRateTitle") }}
          </label>
          <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
            {{ t("admin.settings.openaiExperimentalScheduler.oauthRatePriorityDescription") }}
          </p>
        </div>
        <div class="relative w-full shrink-0 sm:w-32">
          <input
            id="openai-oauth-scheduling-rate-multiplier"
            v-model.number="form.openai_oauth_scheduling_rate_multiplier"
            class="input pr-8"
            data-testid="openai-oauth-scheduling-rate-multiplier"
            min="0"
            required
            step="0.01"
            type="number"
          />
          <span
            class="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-sm text-gray-400"
          >x</span>
        </div>
      </div>

      <div
        v-if="form.openai_advanced_scheduler_enabled || form.openai_low_upstream_rate_priority_enabled"
        class="space-y-4 border-t border-gray-100 pt-5 dark:border-dark-700"
      >
        <div class="flex items-center justify-between gap-4">
          <div class="min-w-0">
            <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
              {{ t("admin.settings.openaiExperimentalScheduler.oauthUseAccountRateTitle") }}
            </label>
            <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
              {{ t("admin.settings.openaiExperimentalScheduler.oauthUseAccountRateDescription") }}
            </p>
          </div>
          <Toggle
            v-model="form.openai_oauth_scheduling_use_account_rate"
            data-testid="openai-oauth-scheduling-use-account-rate-toggle"
          />
        </div>
        <div class="flex items-center justify-between gap-4">
          <div class="min-w-0">
            <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
              {{ t("admin.settings.openaiExperimentalScheduler.accountRateFallbackTitle") }}
            </label>
            <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
              {{ t("admin.settings.openaiExperimentalScheduler.accountRateFallbackDescription") }}
            </p>
          </div>
          <Toggle
            v-model="form.openai_scheduling_account_rate_fallback_enabled"
            data-testid="openai-scheduling-account-rate-fallback-toggle"
          />
        </div>
      </div>

      <div class="border-t border-gray-100 pt-5 dark:border-dark-700">
        <div class="flex items-start justify-between gap-4">
          <div class="min-w-0">
            <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
              {{ t("admin.settings.scheduling.requestPriorityAdmission") }}
            </label>
            <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
              {{ t("admin.settings.scheduling.requestPriorityAdmissionHint") }}
            </p>
          </div>
          <Toggle
            v-model="form.request_priority_admission_enabled"
            data-testid="request-priority-admission-toggle"
          />
        </div>

        <div
          v-if="form.request_priority_admission_enabled"
          class="mt-4 grid grid-cols-1 gap-4 sm:grid-cols-2"
        >
          <label class="block">
            <span class="input-label">{{
              t("admin.settings.scheduling.requestPriorityPendingLimit")
            }}</span>
            <input
              v-model.number="form.request_priority_pending_limit_per_instance"
              type="number"
              min="1"
              required
              class="input"
              data-testid="request-priority-pending-limit"
            />
            <span class="mt-1 block text-xs text-gray-500 dark:text-gray-400">
              {{ t("admin.settings.scheduling.requestPriorityPendingLimitHint") }}
            </span>
          </label>
          <label class="block">
            <span class="input-label">{{
              t("admin.settings.scheduling.requestPriorityPendingMiB")
            }}</span>
            <input
              v-model.number="form.request_priority_pending_mib_per_instance"
              type="number"
              min="1"
              required
              class="input"
              data-testid="request-priority-pending-mib"
            />
            <span class="mt-1 block text-xs text-gray-500 dark:text-gray-400">
              {{ t("admin.settings.scheduling.requestPriorityPendingMiBHint") }}
            </span>
          </label>
        </div>
      </div>

      <div class="border-t border-gray-100 pt-5 dark:border-dark-700">
        <div class="flex items-start justify-between">
          <div class="min-w-0 pr-4">
            <div class="flex flex-wrap items-center gap-2">
              <label
                class="text-sm font-medium text-gray-700 dark:text-gray-300"
              >
                {{ t("admin.settings.schedulerV2.title") }}
              </label>
              <span class="text-xs font-medium" :class="schedulerV2StatusClass">
                {{ schedulerV2StatusLabel }}
              </span>
            </div>
            <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
              {{ t("admin.settings.schedulerV2.description") }}
            </p>
            <p
              v-if="form.scheduler_v2_error"
              class="mt-1 break-words text-xs text-red-600 dark:text-red-400"
            >
              {{ form.scheduler_v2_error }}
            </p>
          </div>
          <Toggle
            v-model="form.scheduler_v2_enabled"
            data-testid="scheduler-v2-toggle"
          />
        </div>
        <div
          v-if="form.scheduler_v2_enabled"
          class="mt-4 grid grid-cols-1 gap-4 sm:grid-cols-2"
        >
          <label class="block">
            <span class="input-label">{{
              t("admin.settings.schedulerV2.candidateLimit")
            }}</span>
            <input
              v-model.number="form.scheduler_v2_candidate_limit"
              type="number"
              min="1"
              max="4096"
              required
              class="input"
              data-testid="scheduler-v2-candidate-limit"
            />
            <span class="mt-1 block text-xs text-gray-500 dark:text-gray-400">
              {{ t("admin.settings.schedulerV2.candidateLimitHelp") }}
            </span>
          </label>
          <label class="block">
            <span class="input-label">{{
              t("admin.settings.schedulerV2.scanLimit")
            }}</span>
            <input
              v-model.number="form.scheduler_v2_scan_limit"
              type="number"
              :min="Math.max(1, Number(form.scheduler_v2_candidate_limit) || 1)"
              max="65536"
              required
              class="input"
              data-testid="scheduler-v2-scan-limit"
            />
            <span class="mt-1 block text-xs text-gray-500 dark:text-gray-400">
              {{ t("admin.settings.schedulerV2.scanLimitHelp") }}
            </span>
          </label>
        </div>
      </div>

      <div
        class="flex items-center justify-between border-t border-gray-100 pt-5 dark:border-dark-700"
      >
        <div>
          <label
            class="text-sm font-medium text-gray-700 dark:text-gray-300"
          >
            {{ t("admin.settings.openaiExperimentalScheduler.title") }}
          </label>
          <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
            {{
              t("admin.settings.openaiExperimentalScheduler.description")
            }}
          </p>
        </div>
        <Toggle
          v-model="form.openai_advanced_scheduler_enabled"
          data-testid="openai-advanced-scheduler-toggle"
        />
      </div>

      <div
        v-if="form.openai_advanced_scheduler_enabled"
        class="flex items-center justify-between border-t border-gray-100 pt-5 dark:border-dark-700"
      >
        <div>
          <label
            class="text-sm font-medium text-gray-700 dark:text-gray-300"
          >
            {{ t("admin.settings.openaiExperimentalScheduler.stickyWeightedTitle") }}
          </label>
          <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
            {{
              t("admin.settings.openaiExperimentalScheduler.stickyWeightedDescription")
            }}
          </p>
        </div>
        <Toggle v-model="form.openai_advanced_scheduler_sticky_weighted_enabled" />
      </div>

      <div
        v-if="form.openai_advanced_scheduler_enabled"
        class="flex items-center justify-between border-t border-gray-100 pt-5 dark:border-dark-700"
      >
        <div>
          <label
            class="text-sm font-medium text-gray-700 dark:text-gray-300"
          >
            {{ t("admin.settings.openaiExperimentalScheduler.subscriptionPriorityTitle") }}
          </label>
          <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
            {{
              t("admin.settings.openaiExperimentalScheduler.subscriptionPriorityDescription")
            }}
          </p>
        </div>
        <Toggle v-model="form.openai_advanced_scheduler_subscription_priority_enabled" />
      </div>

      <div
        v-if="form.openai_advanced_scheduler_enabled"
        class="flex flex-col items-stretch gap-3 border-t border-gray-100 pt-5 sm:flex-row sm:items-start sm:justify-between sm:gap-6 dark:border-dark-700"
      >
        <div class="min-w-0">
          <label
            class="text-sm font-medium text-gray-700 dark:text-gray-300"
            for="openai-oauth-scheduling-rate-multiplier"
          >
            {{ t("admin.settings.openaiExperimentalScheduler.oauthRateTitle") }}
          </label>
          <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
            {{ t("admin.settings.openaiExperimentalScheduler.oauthRateWeightedDescription") }}
          </p>
        </div>
        <div class="relative w-full shrink-0 sm:w-32">
          <input
            id="openai-oauth-scheduling-rate-multiplier"
            v-model.number="form.openai_oauth_scheduling_rate_multiplier"
            class="input pr-8"
            data-testid="openai-oauth-scheduling-rate-multiplier"
            min="0"
            required
            step="0.01"
            type="number"
          />
          <span
            class="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-sm text-gray-400"
          >x</span>
        </div>
      </div>

      <div
        v-if="form.openai_advanced_scheduler_enabled"
        class="border-t border-gray-100 pt-5 dark:border-dark-700"
      >
        <div>
          <label
            class="text-sm font-medium text-gray-700 dark:text-gray-300"
          >
            {{ t("admin.settings.openaiExperimentalScheduler.weightsTitle") }}
          </label>
          <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
            {{
              t("admin.settings.openaiExperimentalScheduler.weightsDescription")
            }}
          </p>
        </div>

        <div class="mt-4 grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-5">
          <label
            v-for="field in openAIAdvancedSchedulerWeightFields"
            :key="field.key"
            class="block"
          >
            <span class="text-xs font-medium text-gray-600 dark:text-gray-400">
              {{ field.label }}
            </span>
            <input
              v-model="form[field.key]"
              class="input mt-1"
              inputmode="decimal"
              :placeholder="field.placeholder"
              type="text"
            />
          </label>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import Toggle from '@/common/widgets/forms/Toggle.vue'
import { useSettingsPageContext } from '@/features/admin-settings/presentation/composables/settingsPageContext'

const {
  form,
  openAIAdvancedSchedulerWeightFields,
  schedulerV2StatusClass,
  schedulerV2StatusLabel,
  t,
} = useSettingsPageContext()
</script>
