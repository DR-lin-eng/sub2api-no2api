<template>
  <div class="grid grid-cols-1 gap-5 lg:grid-cols-2">
    <div>
      <label class="input-label">{{ t('admin.riskControl.hitRetentionDays') }}</label>
      <input
        v-model.number="draftForm.hit_retention_days"
        type="number"
        min="1"
        max="3650"
        class="input"
        :class="fieldErrors.hit_retention_days ? 'border-red-500 focus:border-red-500 focus:ring-red-500/20' : ''"
      />
      <p v-if="fieldErrors.hit_retention_days" class="mt-1 text-xs text-red-600 dark:text-red-400" data-testid="error-hit-retention">
        {{ fieldErrors.hit_retention_days }}
      </p>
    </div>
    <div>
      <label class="input-label">{{ t('admin.riskControl.nonHitRetentionDays') }}</label>
      <input
        v-model.number="draftForm.non_hit_retention_days"
        type="number"
        min="1"
        max="3"
        class="input"
        :class="fieldErrors.non_hit_retention_days ? 'border-red-500 focus:border-red-500 focus:ring-red-500/20' : ''"
      />
      <p v-if="fieldErrors.non_hit_retention_days" class="mt-1 text-xs text-red-600 dark:text-red-400" data-testid="error-non-hit-retention">
        {{ fieldErrors.non_hit_retention_days }}
      </p>
    </div>
    <div class="rounded-lg border border-gray-100 p-4 text-sm text-gray-500 dark:border-dark-700 dark:text-gray-400 lg:col-span-2">
      <div class="flex flex-wrap items-center gap-3">
        <Icon name="database" size="md" class="text-gray-400" />
        <span>{{ t('admin.riskControl.cleanupStats', { hit: status?.last_cleanup_deleted_hit ?? 0, nonHit: status?.last_cleanup_deleted_non_hit ?? 0 }) }}</span>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import type { ContentModerationRuntimeStatus } from '@/features/admin-risk-control/data/datasources/adminRiskControlDatasource'
import type { RiskControlDraftForm } from '@/features/admin-risk-control/presentation/composables/useRiskControlConfig'
import type { RiskControlFieldErrors } from '@/features/admin-risk-control/presentation/composables/riskControlValidation'

const { t } = useI18n()

const draftForm = defineModel<RiskControlDraftForm>('draftForm', { required: true })

defineProps<{
  status: ContentModerationRuntimeStatus | null
  fieldErrors: RiskControlFieldErrors
}>()
</script>
