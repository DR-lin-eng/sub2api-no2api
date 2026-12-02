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
      v-if="form.platform === 'anthropic' || form.platform === 'antigravity'"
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

    <!-- Anthropic API Key Auto Passthrough -->
    <div
      v-if="form.platform === 'anthropic' && accountCategory === 'apikey'"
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
      v-if="form.platform === 'anthropic' && accountCategory === 'apikey'"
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
      v-if="(form.platform === 'anthropic' || form.platform === 'openai') && accountCategory === 'apikey' && webSearchGlobalEnabled"
      class="flex items-center justify-between gap-4"
      :class="form.platform === 'anthropic' ? 'border-t border-gray-100 pt-4 dark:border-dark-700' : ''"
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

  <!-- Quota Control (Anthropic OAuth / SetupToken) -->
  <AccountSectionCard
    v-if="form.platform === 'anthropic' && accountCategory === 'oauth-based'"
    icon="shield"
    :title="t('admin.accounts.quotaControl.title')"
    :subtitle="t('admin.accounts.quotaControl.hint')"
  >
    <!-- Window Cost Limit -->
    <div class="rounded-lg border border-gray-200 bg-gray-50/50 p-3.5 dark:border-dark-600 dark:bg-dark-900/30">
      <div class="flex items-center justify-between gap-4">
        <div class="min-w-0">
          <label class="input-label mb-0">{{ t('admin.accounts.quotaControl.windowCost.label') }}</label>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.accounts.quotaControl.windowCost.hint') }}
          </p>
        </div>
        <Toggle v-model="windowCostEnabled" :aria-label="t('admin.accounts.quotaControl.windowCost.label')" />
      </div>

      <div v-if="windowCostEnabled" class="mt-3 grid grid-cols-1 gap-4 sm:grid-cols-2">
        <div>
          <label class="input-label">{{ t('admin.accounts.quotaControl.windowCost.limit') }}</label>
          <div class="relative">
            <span class="absolute left-3 top-1/2 -translate-y-1/2 text-gray-500 dark:text-gray-400">$</span>
            <input
              v-model.number="windowCostLimit"
              type="number"
              min="0"
              step="1"
              class="input pl-7"
              :placeholder="t('admin.accounts.quotaControl.windowCost.limitPlaceholder')"
            />
          </div>
          <p class="input-hint">{{ t('admin.accounts.quotaControl.windowCost.limitHint') }}</p>
        </div>
        <div>
          <label class="input-label">{{ t('admin.accounts.quotaControl.windowCost.stickyReserve') }}</label>
          <div class="relative">
            <span class="absolute left-3 top-1/2 -translate-y-1/2 text-gray-500 dark:text-gray-400">$</span>
            <input
              v-model.number="windowCostStickyReserve"
              type="number"
              min="0"
              step="1"
              class="input pl-7"
              :placeholder="t('admin.accounts.quotaControl.windowCost.stickyReservePlaceholder')"
            />
          </div>
          <p class="input-hint">{{ t('admin.accounts.quotaControl.windowCost.stickyReserveHint') }}</p>
        </div>
      </div>
    </div>

    <!-- Session Limit -->
    <div class="rounded-lg border border-gray-200 bg-gray-50/50 p-3.5 dark:border-dark-600 dark:bg-dark-900/30">
      <div class="flex items-center justify-between gap-4">
        <div class="min-w-0">
          <label class="input-label mb-0">{{ t('admin.accounts.quotaControl.sessionLimit.label') }}</label>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.accounts.quotaControl.sessionLimit.hint') }}
          </p>
        </div>
        <Toggle v-model="sessionLimitEnabled" :aria-label="t('admin.accounts.quotaControl.sessionLimit.label')" />
      </div>

      <div v-if="sessionLimitEnabled" class="mt-3 grid grid-cols-1 gap-4 sm:grid-cols-2">
        <div>
          <label class="input-label">{{ t('admin.accounts.quotaControl.sessionLimit.maxSessions') }}</label>
          <input
            v-model.number="maxSessions"
            type="number"
            min="1"
            step="1"
            class="input"
            :placeholder="t('admin.accounts.quotaControl.sessionLimit.maxSessionsPlaceholder')"
          />
          <p class="input-hint">{{ t('admin.accounts.quotaControl.sessionLimit.maxSessionsHint') }}</p>
        </div>
        <div>
          <label class="input-label">{{ t('admin.accounts.quotaControl.sessionLimit.idleTimeout') }}</label>
          <div class="relative">
            <input
              v-model.number="sessionIdleTimeout"
              type="number"
              min="1"
              step="1"
              class="input pr-12"
              :placeholder="t('admin.accounts.quotaControl.sessionLimit.idleTimeoutPlaceholder')"
            />
            <span class="absolute right-3 top-1/2 -translate-y-1/2 text-gray-500 dark:text-gray-400">{{ t('common.minutes') }}</span>
          </div>
          <p class="input-hint">{{ t('admin.accounts.quotaControl.sessionLimit.idleTimeoutHint') }}</p>
        </div>
      </div>
    </div>

    <!-- RPM Limit & UMQ -->
    <div class="rounded-lg border border-gray-200 bg-gray-50/50 p-3.5 dark:border-dark-600 dark:bg-dark-900/30">
      <div class="flex items-center justify-between gap-4">
        <div class="min-w-0">
          <label class="input-label mb-0">{{ t('admin.accounts.quotaControl.rpmLimit.label') }}</label>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.accounts.quotaControl.rpmLimit.hint') }}
          </p>
        </div>
        <Toggle v-model="rpmLimitEnabled" :aria-label="t('admin.accounts.quotaControl.rpmLimit.label')" />
      </div>

      <div v-if="rpmLimitEnabled" class="mt-3 space-y-4">
        <div>
          <label class="input-label">{{ t('admin.accounts.quotaControl.rpmLimit.baseRpm') }}</label>
          <input
            v-model.number="baseRpm"
            type="number"
            min="1"
            max="1000"
            step="1"
            class="input"
            :placeholder="t('admin.accounts.quotaControl.rpmLimit.baseRpmPlaceholder')"
          />
          <p class="input-hint">{{ t('admin.accounts.quotaControl.rpmLimit.baseRpmHint') }}</p>
        </div>
        <div>
          <label class="input-label">{{ t('admin.accounts.quotaControl.rpmLimit.strategy') }}</label>
          <div class="flex gap-2">
            <button
              type="button"
              @click="rpmStrategy = 'tiered'"
              :class="[
                'flex-1 rounded-lg px-3 py-2 text-sm font-medium transition-all',
                rpmStrategy === 'tiered'
                  ? 'bg-primary-100 text-primary-700 dark:bg-primary-900/30 dark:text-primary-400'
                  : 'bg-gray-100 text-gray-600 hover:bg-gray-200 dark:bg-dark-600 dark:text-gray-400 dark:hover:bg-dark-500'
              ]"
            >
              <div class="text-center">
                <div>{{ t('admin.accounts.quotaControl.rpmLimit.strategyTiered') }}</div>
                <div class="mt-0.5 text-[10px] opacity-70">{{ t('admin.accounts.quotaControl.rpmLimit.strategyTieredHint') }}</div>
              </div>
            </button>
            <button
              type="button"
              @click="rpmStrategy = 'sticky_exempt'"
              :class="[
                'flex-1 rounded-lg px-3 py-2 text-sm font-medium transition-all',
                rpmStrategy === 'sticky_exempt'
                  ? 'bg-primary-100 text-primary-700 dark:bg-primary-900/30 dark:text-primary-400'
                  : 'bg-gray-100 text-gray-600 hover:bg-gray-200 dark:bg-dark-600 dark:text-gray-400 dark:hover:bg-dark-500'
              ]"
            >
              <div class="text-center">
                <div>{{ t('admin.accounts.quotaControl.rpmLimit.strategyStickyExempt') }}</div>
                <div class="mt-0.5 text-[10px] opacity-70">{{ t('admin.accounts.quotaControl.rpmLimit.strategyStickyExemptHint') }}</div>
              </div>
            </button>
          </div>
        </div>
        <div v-if="rpmStrategy === 'tiered'">
          <label class="input-label">{{ t('admin.accounts.quotaControl.rpmLimit.stickyBuffer') }}</label>
          <input
            v-model.number="rpmStickyBuffer"
            type="number"
            min="1"
            step="1"
            class="input"
            :placeholder="t('admin.accounts.quotaControl.rpmLimit.stickyBufferPlaceholder')"
          />
          <p class="input-hint">{{ t('admin.accounts.quotaControl.rpmLimit.stickyBufferHint') }}</p>
        </div>
      </div>

      <div class="mt-4 border-t border-gray-200 pt-3 dark:border-dark-600">
        <label class="input-label">{{ t('admin.accounts.quotaControl.rpmLimit.userMsgQueue') }}</label>
        <p class="mb-2 mt-1 text-xs text-gray-500 dark:text-gray-400">
          {{ t('admin.accounts.quotaControl.rpmLimit.userMsgQueueHint') }}
        </p>
        <div class="flex flex-wrap gap-2">
          <button
            v-for="opt in umqModeOptions"
            :key="opt.value"
            type="button"
            @click="userMsgQueueMode = opt.value"
            :class="[
              'rounded-md border px-3 py-1.5 text-sm transition-colors',
              userMsgQueueMode === opt.value
                ? 'border-primary-600 bg-primary-600 text-white'
                : 'border-gray-300 bg-white text-gray-700 hover:bg-gray-50 dark:border-dark-500 dark:bg-dark-700 dark:text-gray-300 dark:hover:bg-dark-600'
            ]"
          >
            {{ opt.label }}
          </button>
        </div>
      </div>
    </div>

    <!-- TLS Fingerprint (Anthropic OAuth) -->
    <div class="rounded-lg border border-gray-200 bg-gray-50/50 p-3.5 dark:border-dark-600 dark:bg-dark-900/30">
      <div class="flex items-center justify-between gap-4">
        <div class="min-w-0">
          <label class="input-label mb-0">{{ t('admin.accounts.quotaControl.tlsFingerprint.label') }}</label>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.accounts.quotaControl.tlsFingerprint.hint') }}
          </p>
        </div>
        <Toggle v-model="tlsFingerprintEnabled" :aria-label="t('admin.accounts.quotaControl.tlsFingerprint.label')" />
      </div>
      <div v-if="tlsFingerprintEnabled" class="mt-3">
        <select v-model="tlsFingerprintProfileId" class="input">
          <option :value="null">{{ t('admin.accounts.quotaControl.tlsFingerprint.defaultProfile') }}</option>
          <option v-if="tlsFingerprintProfiles.length > 0" :value="-1">{{ t('admin.accounts.quotaControl.tlsFingerprint.randomProfile') }}</option>
          <option v-for="p in tlsFingerprintProfiles" :key="p.id" :value="p.id">{{ p.name }}</option>
        </select>
      </div>
    </div>

    <!-- Session ID Masking -->
    <div class="rounded-lg border border-gray-200 bg-gray-50/50 p-3.5 dark:border-dark-600 dark:bg-dark-900/30">
      <div class="flex items-center justify-between gap-4">
        <div class="min-w-0">
          <label class="input-label mb-0">{{ t('admin.accounts.quotaControl.sessionIdMasking.label') }}</label>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.accounts.quotaControl.sessionIdMasking.hint') }}
          </p>
        </div>
        <Toggle v-model="sessionIdMaskingEnabled" :aria-label="t('admin.accounts.quotaControl.sessionIdMasking.label')" />
      </div>
    </div>

    <!-- Cache TTL Override -->
    <div class="rounded-lg border border-gray-200 bg-gray-50/50 p-3.5 dark:border-dark-600 dark:bg-dark-900/30">
      <div class="flex items-center justify-between gap-4">
        <div class="min-w-0">
          <label class="input-label mb-0">{{ t('admin.accounts.quotaControl.cacheTTLOverride.label') }}</label>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.accounts.quotaControl.cacheTTLOverride.hint') }}
          </p>
        </div>
        <Toggle v-model="cacheTTLOverrideEnabled" :aria-label="t('admin.accounts.quotaControl.cacheTTLOverride.label')" />
      </div>
      <div v-if="cacheTTLOverrideEnabled" class="mt-3">
        <label class="input-label text-xs">{{ t('admin.accounts.quotaControl.cacheTTLOverride.target') }}</label>
        <select v-model="cacheTTLOverrideTarget" class="input mt-1">
          <option value="5m">5m</option>
          <option value="1h">1h</option>
        </select>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          {{ t('admin.accounts.quotaControl.cacheTTLOverride.targetHint') }}
        </p>
      </div>
    </div>

    <!-- Custom Base URL Relay -->
    <div class="rounded-lg border border-gray-200 bg-gray-50/50 p-3.5 dark:border-dark-600 dark:bg-dark-900/30">
      <div class="flex items-center justify-between gap-4">
        <div class="min-w-0">
          <label class="input-label mb-0">{{ t('admin.accounts.quotaControl.customBaseUrl.label') }}</label>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.accounts.quotaControl.customBaseUrl.hint') }}
          </p>
        </div>
        <Toggle v-model="customBaseUrlEnabled" :aria-label="t('admin.accounts.quotaControl.customBaseUrl.label')" />
      </div>
      <div v-if="customBaseUrlEnabled" class="mt-3">
        <input
          v-model="customBaseUrl"
          type="text"
          class="input"
          :placeholder="t('admin.accounts.quotaControl.customBaseUrl.urlHint')"
        />
      </div>
    </div>
  </AccountSectionCard>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import Toggle from '@/common/widgets/forms/Toggle.vue'
import AccountSectionCard from '../AccountSectionCard.vue'
import { isValidUpstreamRequestIDHeader } from '../../credentialsBuilder'
import type { CreateAccountAdvancedContext } from '../../accountEditorContext'

const props = defineProps<{ context: CreateAccountAdvancedContext }>()
const {
  accountCategory, addTempUnschedRule, anthropicAPIKeyAuthScheme,
  anthropicPassthroughEnabled, baseRpm, cacheTTLOverrideEnabled,
  cacheTTLOverrideTarget, customBaseUrl, customBaseUrlEnabled, form,
  getTempUnschedRuleKey, interceptWarmupRequests, maxSessions,
  moveTempUnschedRule, removeTempUnschedRule, rpmLimitEnabled,
  rpmStickyBuffer, rpmStrategy, sessionIdMaskingEnabled, sessionIdleTimeout,
  sessionLimitEnabled, t, tempUnschedEnabled, tempUnschedPresets,
  tempUnschedRules, tlsFingerprintEnabled, tlsFingerprintProfileId,
  tlsFingerprintProfiles, umqModeOptions, upstreamRequestIdHeader, userMsgQueueMode,
  webSearchEmulationMode, webSearchGlobalEnabled, windowCostEnabled,
  windowCostLimit, windowCostStickyReserve,
} = props.context

const upstreamRequestIdHeaderInvalid = computed(
  () => !isValidUpstreamRequestIDHeader(upstreamRequestIdHeader.value)
)

const showPlatformPoliciesCard = computed(() =>
  form.platform === 'anthropic' ||
  form.platform === 'antigravity' ||
  (form.platform === 'openai' && accountCategory.value === 'apikey' && webSearchGlobalEnabled.value)
)
</script>
