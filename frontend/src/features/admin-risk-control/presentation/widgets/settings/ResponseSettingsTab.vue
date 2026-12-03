<template>
  <div class="space-y-5">
    <div class="grid grid-cols-1 gap-5 lg:grid-cols-2">
      <div>
        <label class="input-label">{{ t('admin.riskControl.blockStatus') }}</label>
        <input
          v-model.number="draftForm.block_status"
          type="number"
          min="400"
          max="599"
          class="input"
          :class="fieldErrors.block_status ? 'border-red-500 focus:border-red-500 focus:ring-red-500/20' : ''"
        />
        <p v-if="fieldErrors.block_status" class="mt-1 text-xs text-red-600 dark:text-red-400" data-testid="error-block-status">
          {{ fieldErrors.block_status }}
        </p>
      </div>
      <div>
        <label class="input-label">{{ t('admin.riskControl.blockMessage') }}</label>
        <input v-model.trim="draftForm.block_message" type="text" class="input" />
      </div>
      <div class="flex items-center justify-between rounded-lg border border-gray-100 p-4 dark:border-dark-700">
        <div>
          <p class="text-sm font-medium text-gray-900 dark:text-white">{{ t('admin.riskControl.emailOnHit') }}</p>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.riskControl.emailOnHitHint') }}</p>
        </div>
        <Toggle v-model="draftForm.email_on_hit" />
      </div>
      <div class="flex items-center justify-between rounded-lg border border-gray-100 p-4 dark:border-dark-700">
        <div>
          <p class="text-sm font-medium text-gray-900 dark:text-white">{{ t('admin.riskControl.autoBan') }}</p>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.riskControl.autoBanHint') }}</p>
        </div>
        <Toggle v-model="draftForm.auto_ban_enabled" data-testid="toggle-auto-ban" />
      </div>
    </div>

    <div
      class="space-y-4 rounded-lg border border-gray-100 p-4 transition-opacity dark:border-dark-700"
      :class="!draftForm.auto_ban_enabled ? 'opacity-50' : ''"
      data-testid="auto-ban-dependent-section"
    >
      <p v-if="!draftForm.auto_ban_enabled" class="text-xs text-gray-500 dark:text-gray-400" data-testid="auto-ban-disabled-hint">
        {{ t('admin.riskControl.autoBanDisabledHint') }}
      </p>
      <div class="grid grid-cols-1 gap-5 lg:grid-cols-2">
        <div class="flex items-center justify-between rounded-lg border border-gray-100 p-4 dark:border-dark-700 lg:col-span-2">
          <div>
            <p class="text-sm font-medium text-gray-900 dark:text-white">{{ t('admin.riskControl.cyberPolicyExcludeBan') }}</p>
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.riskControl.cyberPolicyExcludeBanHint') }}</p>
          </div>
          <Toggle v-model="draftForm.cyber_policy_exclude_from_ban_count" :disabled="!draftForm.auto_ban_enabled" />
        </div>
        <div>
          <label class="input-label">{{ t('admin.riskControl.banThreshold') }}</label>
          <input
            v-model.number="draftForm.ban_threshold"
            type="number"
            min="1"
            max="1000"
            class="input"
            :class="fieldErrors.ban_threshold ? 'border-red-500 focus:border-red-500 focus:ring-red-500/20' : ''"
            :disabled="!draftForm.auto_ban_enabled"
            data-testid="input-ban-threshold"
          />
          <p v-if="fieldErrors.ban_threshold" class="mt-1 text-xs text-red-600 dark:text-red-400" data-testid="error-ban-threshold">
            {{ fieldErrors.ban_threshold }}
          </p>
        </div>
        <div>
          <label class="input-label">{{ t('admin.riskControl.violationWindowHours') }}</label>
          <input
            v-model.number="draftForm.violation_window_hours"
            type="number"
            min="1"
            max="8760"
            class="input"
            :class="fieldErrors.violation_window_hours ? 'border-red-500 focus:border-red-500 focus:ring-red-500/20' : ''"
            :disabled="!draftForm.auto_ban_enabled"
            data-testid="input-violation-window-hours"
          />
          <p v-if="fieldErrors.violation_window_hours" class="mt-1 text-xs text-red-600 dark:text-red-400" data-testid="error-violation-window-hours">
            {{ fieldErrors.violation_window_hours }}
          </p>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Toggle from '@/common/widgets/forms/Toggle.vue'
import type { RiskControlDraftForm } from '@/features/admin-risk-control/presentation/composables/useRiskControlConfig'
import type { RiskControlFieldErrors } from '@/features/admin-risk-control/presentation/composables/riskControlValidation'

const { t } = useI18n()

const draftForm = defineModel<RiskControlDraftForm>('draftForm', { required: true })

defineProps<{
  fieldErrors: RiskControlFieldErrors
}>()
</script>
