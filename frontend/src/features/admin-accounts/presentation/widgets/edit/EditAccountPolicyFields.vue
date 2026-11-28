<template>
  <!-- Quota Control (Anthropic OAuth/SetupToken only) -->
  <AccountSectionCard
    v-if="account?.platform === 'anthropic' && (account?.type === 'oauth' || account?.type === 'setup-token')"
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

    <!-- TLS Fingerprint -->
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
import Toggle from '@/common/widgets/forms/Toggle.vue'
import AccountSectionCard from '../AccountSectionCard.vue'
import type { EditAccountPolicyContext } from '../../accountEditorContext'

const props = defineProps<{ context: EditAccountPolicyContext }>()
const {
  account, baseRpm, cacheTTLOverrideEnabled, cacheTTLOverrideTarget, customBaseUrl,
  customBaseUrlEnabled, maxSessions, rpmLimitEnabled, rpmStickyBuffer, rpmStrategy,
  sessionIdMaskingEnabled, sessionIdleTimeout, sessionLimitEnabled, t,
  tlsFingerprintEnabled, tlsFingerprintProfileId, tlsFingerprintProfiles, umqModeOptions,
  userMsgQueueMode, windowCostEnabled, windowCostLimit, windowCostStickyReserve,
} = props.context
</script>
