<template>
  <!-- Temp Unschedulable Rules -->
  <AccountSectionCard
    icon="shieldExclamation"
    :title="t('admin.accounts.tempUnschedulable.title')"
    :subtitle="t('admin.accounts.tempUnschedulable.hint')"
  >
    <template #header>
      <Toggle
        v-model="tempUnschedEnabled"
        :aria-label="t('admin.accounts.tempUnschedulable.title')"
      />
    </template>

    <div v-if="tempUnschedEnabled" class="space-y-3">
      <div class="rounded-lg bg-blue-50 p-3 dark:bg-blue-900/20">
        <p class="text-xs text-blue-700 dark:text-blue-400">
          <Icon name="exclamationTriangle" size="sm" class="mr-1 inline" :stroke-width="2" />
          {{ t('admin.accounts.tempUnschedulable.notice') }}
        </p>
      </div>

      <div class="flex flex-wrap gap-2">
        <button
          v-for="preset in tempUnschedPresets"
          :key="preset.label"
          type="button"
          @click="addTempUnschedRule(preset.rule)"
          class="rounded-lg bg-gray-100 px-3 py-1.5 text-xs font-medium text-gray-600 transition-colors hover:bg-gray-200 dark:bg-dark-600 dark:text-gray-300 dark:hover:bg-dark-500"
        >
          + {{ preset.label }}
        </button>
      </div>

      <div v-if="tempUnschedRules.length > 0" class="space-y-3">
        <div
          v-for="(rule, index) in tempUnschedRules"
          :key="getTempUnschedRuleKey(rule)"
          class="rounded-lg border border-gray-200 p-3 dark:border-dark-600"
        >
          <div class="mb-2 flex items-center justify-between">
            <span class="text-xs font-medium text-gray-500 dark:text-gray-400">
              {{ t('admin.accounts.tempUnschedulable.ruleIndex', { index: index + 1 }) }}
            </span>
            <div class="flex items-center gap-2">
              <button
                type="button"
                :disabled="index === 0"
                @click="moveTempUnschedRule(index, -1)"
                class="rounded p-1 text-gray-400 transition-colors hover:text-gray-600 disabled:cursor-not-allowed disabled:opacity-40 dark:hover:text-gray-200"
              >
                <Icon name="chevronUp" size="sm" :stroke-width="2" />
              </button>
              <button
                type="button"
                :disabled="index === tempUnschedRules.length - 1"
                @click="moveTempUnschedRule(index, 1)"
                class="rounded p-1 text-gray-400 transition-colors hover:text-gray-600 disabled:cursor-not-allowed disabled:opacity-40 dark:hover:text-gray-200"
              >
                <Icon name="chevronDown" size="sm" :stroke-width="2" />
              </button>
              <button
                type="button"
                @click="removeTempUnschedRule(index)"
                class="rounded p-1 text-red-500 transition-colors hover:text-red-600"
              >
                <Icon name="x" size="sm" :stroke-width="2" />
              </button>
            </div>
          </div>

          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div class="sm:col-span-2">
              <label class="input-label">{{ t('admin.accounts.tempUnschedulable.scope') }}</label>
              <select v-model="rule.scope" class="input">
                <option value="">{{ t('admin.accounts.tempUnschedulable.scopeAuto') }}</option>
                <option value="account">{{ t('admin.accounts.tempUnschedulable.scopeAccount') }}</option>
                <option value="model">{{ t('admin.accounts.tempUnschedulable.scopeModel') }}</option>
              </select>
              <p class="input-hint">{{ t('admin.accounts.tempUnschedulable.scopeHint') }}</p>
            </div>
            <div>
              <label class="input-label">{{ t('admin.accounts.tempUnschedulable.errorCode') }}</label>
              <input
                v-model.number="rule.error_code"
                type="number"
                min="100"
                max="599"
                class="input"
                :placeholder="t('admin.accounts.tempUnschedulable.errorCodePlaceholder')"
              />
            </div>
            <div>
              <label class="input-label">{{ t('admin.accounts.tempUnschedulable.durationMinutes') }}</label>
              <input
                v-model.number="rule.duration_minutes"
                type="number"
                min="1"
                class="input"
                :placeholder="t('admin.accounts.tempUnschedulable.durationPlaceholder')"
              />
            </div>
            <div class="sm:col-span-2">
              <label class="input-label">{{ t('admin.accounts.tempUnschedulable.keywords') }}</label>
              <input
                v-model="rule.keywords"
                type="text"
                class="input"
                :placeholder="t('admin.accounts.tempUnschedulable.keywordsPlaceholder')"
              />
              <p class="input-hint">{{ t('admin.accounts.tempUnschedulable.keywordsHint') }}</p>
            </div>
            <div class="sm:col-span-2">
              <label class="input-label">{{ t('admin.accounts.tempUnschedulable.description') }}</label>
              <input
                v-model="rule.description"
                type="text"
                class="input"
                :placeholder="t('admin.accounts.tempUnschedulable.descriptionPlaceholder')"
              />
            </div>
          </div>
        </div>
      </div>

      <button
        type="button"
        @click="addTempUnschedRule()"
        class="w-full rounded-lg border-2 border-dashed border-gray-300 px-4 py-2 text-sm text-gray-600 transition-colors hover:border-gray-400 hover:text-gray-700 dark:border-dark-500 dark:text-gray-400 dark:hover:border-dark-400 dark:hover:text-gray-300"
      >
        + {{ t('admin.accounts.tempUnschedulable.addRule') }}
      </button>
    </div>
    <p v-else class="text-xs text-gray-500 dark:text-gray-400">
      {{ t('admin.accounts.providerSetup.tempUnschedOffHint') }}
    </p>
  </AccountSectionCard>

  <!-- Upstream Request ID Header -->
  <AccountSectionCard
    icon="search"
    :title="t('admin.accounts.upstreamRequestIdHeader.title')"
    :subtitle="t('admin.accounts.upstreamRequestIdHeader.hint')"
  >
    <div>
      <input
        v-model="upstreamRequestIdHeader"
        type="text"
        maxlength="64"
        data-testid="upstream-request-id-header-input"
        class="input font-mono"
        :class="upstreamRequestIdHeaderInvalid && 'border-red-500 focus:border-red-500 focus:ring-red-500 dark:border-red-500'"
        :placeholder="t('admin.accounts.upstreamRequestIdHeader.placeholder')"
      />
      <p
        v-if="upstreamRequestIdHeaderInvalid"
        role="alert"
        class="mt-1 text-xs text-red-600 dark:text-red-400"
      >
        {{ t('admin.accounts.upstreamRequestIdHeader.invalid') }}
      </p>
      <p v-else class="input-hint">
        {{ t('admin.accounts.upstreamRequestIdHeader.desc') }}
      </p>
    </div>
  </AccountSectionCard>

  <!-- Platform-Specific Advanced Policies -->
  <AccountSectionCard
    v-if="showPlatformPoliciesCard"
    icon="cog"
    :title="t('admin.accounts.providerSetup.platformPoliciesGroup')"
  >
    <!-- Intercept Warmup Requests (Anthropic/Antigravity) -->
    <div
      v-if="account?.platform === 'anthropic' || account?.platform === 'antigravity'"
      class="flex items-center justify-between gap-4"
    >
      <div class="min-w-0">
        <label class="input-label mb-0">{{ t('admin.accounts.interceptWarmupRequests') }}</label>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          {{ t('admin.accounts.interceptWarmupRequestsDesc') }}
        </p>
      </div>
      <Toggle
        v-model="interceptWarmupRequests"
        :aria-label="t('admin.accounts.interceptWarmupRequests')"
      />
    </div>

    <EditResponsesSettings v-if="account.platform !== 'openai'" :context="context" />
    <OllamaCloudUsageSettings
      v-if="account?.ollama_cloud_usage?.eligible"
      :account="account"
      @updated="handleOllamaCloudUsageUpdated"
    />

    <!-- Anthropic API Key Auto Passthrough -->
    <div
      v-if="account?.platform === 'anthropic' && account?.type === 'apikey'"
      class="flex items-center justify-between gap-4 border-t border-gray-100 pt-4 dark:border-dark-700"
    >
      <div class="min-w-0">
        <label class="input-label mb-0">{{ t('admin.accounts.anthropic.apiKeyPassthrough') }}</label>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          {{ t('admin.accounts.anthropic.apiKeyPassthroughDesc') }}
        </p>
      </div>
      <Toggle
        v-model="anthropicPassthroughEnabled"
        :aria-label="t('admin.accounts.anthropic.apiKeyPassthrough')"
      />
    </div>

    <!-- Anthropic API Key Auth Scheme -->
    <div
      v-if="account?.platform === 'anthropic' && account?.type === 'apikey'"
      class="flex flex-col gap-3 border-t border-gray-100 pt-4 dark:border-dark-700 sm:flex-row sm:items-center sm:justify-between"
    >
      <div class="min-w-0">
        <label class="input-label mb-0">{{ t('admin.accounts.anthropic.apiKeyAuthScheme') }}</label>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          {{ t('admin.accounts.anthropic.apiKeyAuthSchemeDesc') }}
        </p>
      </div>
      <select v-model="anthropicAPIKeyAuthScheme" class="input w-full text-sm sm:w-52">
        <option value="x_api_key">{{ t('admin.accounts.anthropic.apiKeyAuthSchemeXApiKey') }}</option>
        <option value="authorization_bearer">{{ t('admin.accounts.anthropic.apiKeyAuthSchemeBearer') }}</option>
      </select>
    </div>

    <!-- Anthropic / OpenAI API Key: Web Search Emulation -->
    <div
      v-if="(account?.platform === 'anthropic' || account?.platform === 'openai') && account?.type === 'apikey' && webSearchGlobalEnabled"
      class="flex items-center justify-between gap-4"
      :class="account?.platform === 'anthropic' ? 'border-t border-gray-100 pt-4 dark:border-dark-700' : ''"
    >
      <div class="min-w-0">
        <label class="input-label mb-0">{{ t('admin.accounts.anthropic.webSearchEmulation') }}</label>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          {{ t('admin.accounts.anthropic.webSearchEmulationDesc') }}
        </p>
      </div>
      <select v-model="webSearchEmulationMode" class="input w-28 shrink-0 text-sm">
        <option value="default">{{ t('admin.accounts.anthropic.webSearchDefault') }}</option>
        <option value="enabled">{{ t('admin.accounts.anthropic.webSearchEnabled') }}</option>
        <option value="disabled">{{ t('admin.accounts.anthropic.webSearchDisabled') }}</option>
      </select>
    </div>
  </AccountSectionCard>

  <!-- Quota Limits Card (API Key / Bedrock / Service Account) -->
  <AccountSectionCard
    v-if="showQuotaCard"
    icon="calculator"
    :title="t('admin.accounts.quotaControl.title')"
    :subtitle="account?.platform === 'anthropic' ? t('admin.accounts.quotaControl.hint') : t('admin.accounts.quotaLimitHint')"
  >
    <QuotaLimitCard
      :totalLimit="editQuotaLimit"
      :dailyLimit="editQuotaDailyLimit"
      :weeklyLimit="editQuotaWeeklyLimit"
      :dailyResetMode="editDailyResetMode"
      :dailyResetHour="editDailyResetHour"
      :weeklyResetMode="editWeeklyResetMode"
      :weeklyResetDay="editWeeklyResetDay"
      :weeklyResetHour="editWeeklyResetHour"
      :resetTimezone="editResetTimezone"
      :quotaNotifyGlobalEnabled="quotaNotifyGlobalEnabled"
      :quotaNotifyDailyEnabled="quotaNotifyState.daily.enabled"
      :quotaNotifyDailyThreshold="quotaNotifyState.daily.threshold"
      :quotaNotifyDailyThresholdType="quotaNotifyState.daily.thresholdType"
      :quotaNotifyWeeklyEnabled="quotaNotifyState.weekly.enabled"
      :quotaNotifyWeeklyThreshold="quotaNotifyState.weekly.threshold"
      :quotaNotifyWeeklyThresholdType="quotaNotifyState.weekly.thresholdType"
      :quotaNotifyTotalEnabled="quotaNotifyState.total.enabled"
      :quotaNotifyTotalThreshold="quotaNotifyState.total.threshold"
      :quotaNotifyTotalThresholdType="quotaNotifyState.total.thresholdType"
      @update:totalLimit="editQuotaLimit = $event"
      @update:dailyLimit="editQuotaDailyLimit = $event"
      @update:weeklyLimit="editQuotaWeeklyLimit = $event"
      @update:dailyResetMode="editDailyResetMode = $event"
      @update:dailyResetHour="editDailyResetHour = $event"
      @update:weeklyResetMode="editWeeklyResetMode = $event"
      @update:weeklyResetDay="editWeeklyResetDay = $event"
      @update:weeklyResetHour="editWeeklyResetHour = $event"
      @update:resetTimezone="editResetTimezone = $event"
      @update:quotaNotifyDailyEnabled="quotaNotifyState.daily.enabled = $event"
      @update:quotaNotifyDailyThreshold="quotaNotifyState.daily.threshold = $event"
      @update:quotaNotifyDailyThresholdType="quotaNotifyState.daily.thresholdType = $event"
      @update:quotaNotifyWeeklyEnabled="quotaNotifyState.weekly.enabled = $event"
      @update:quotaNotifyWeeklyThreshold="quotaNotifyState.weekly.threshold = $event"
      @update:quotaNotifyWeeklyThresholdType="quotaNotifyState.weekly.thresholdType = $event"
      @update:quotaNotifyTotalEnabled="quotaNotifyState.total.enabled = $event"
      @update:quotaNotifyTotalThreshold="quotaNotifyState.total.threshold = $event"
      @update:quotaNotifyTotalThresholdType="quotaNotifyState.total.thresholdType = $event"
    />
  </AccountSectionCard>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import EditResponsesSettings from './EditResponsesSettings.vue'
import { supportsAccountQuota } from '@/features/admin-accounts/presentation/accountQuota'
import Icon from '@/common/widgets/icons/Icon.vue'
import OllamaCloudUsageSettings from '../OllamaCloudUsageSettings.vue'
import QuotaLimitCard from '../QuotaLimitCard.vue'
import Toggle from '@/common/widgets/forms/Toggle.vue'
import AccountSectionCard from '../AccountSectionCard.vue'
import { isValidUpstreamRequestIDHeader } from '../../credentialsBuilder'
import { isUpstreamBillingProbeEligible } from '../../upstreamBillingProbeEligibility'
import type { EditAccountAdvancedContext } from '../../accountEditorContext'

const props = defineProps<{ context: EditAccountAdvancedContext }>()
const {
  account, addTempUnschedRule, anthropicAPIKeyAuthScheme, anthropicPassthroughEnabled,
  editDailyResetHour, editDailyResetMode, editQuotaDailyLimit, editQuotaLimit, editQuotaWeeklyLimit,
  editResetTimezone, editWeeklyResetDay, editWeeklyResetHour, editWeeklyResetMode,
  getTempUnschedRuleKey, handleOllamaCloudUsageUpdated, interceptWarmupRequests,
  moveTempUnschedRule, quotaNotifyGlobalEnabled, quotaNotifyState,
  removeTempUnschedRule, t, tempUnschedEnabled, tempUnschedPresets, tempUnschedRules,
  upstreamRequestIdHeader, webSearchEmulationMode, webSearchGlobalEnabled,
} = props.context

const upstreamRequestIdHeaderInvalid = computed(
  () => !isValidUpstreamRequestIDHeader(upstreamRequestIdHeader.value)
)

const showPlatformPoliciesCard = computed(() =>
  account.value?.platform === 'anthropic' ||
  account.value?.platform === 'antigravity' ||
  Boolean(account.value?.ollama_cloud_usage?.eligible) ||
  (account.value?.platform !== 'openai' && isUpstreamBillingProbeEligible(account.value.platform, account.value.type)) ||
  (account.value?.platform === 'openai' && account.value?.type === 'apikey' && webSearchGlobalEnabled.value)
)

const showQuotaCard = computed(() =>
  (account.value?.platform === 'anthropic' && (account.value?.type === 'apikey' || account.value?.type === 'bedrock')) ||
  supportsAccountQuota(account.value?.type)
)
</script>
