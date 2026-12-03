<template>
  <div class="space-y-5">
    <div
      class="flex items-start gap-3 rounded-lg border p-4"
      :class="keywordNotice.toneClass"
    >
      <Icon
        :name="keywordNotice.icon"
        size="md"
        :class="keywordNotice.iconClass"
      />
      <div class="text-sm leading-6">
        <p class="font-medium" :class="keywordNotice.titleClass">{{ keywordNotice.title }}</p>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ keywordNotice.description }}</p>
      </div>
    </div>

    <div class="space-y-2">
      <label class="input-label">{{ t('admin.riskControl.keywordBlockingMode') }}</label>
      <OptionCardGroup
        :model-value="draftForm.keyword_blocking_mode"
        :options="keywordBlockingModeOptions"
        :aria-label="t('admin.riskControl.keywordBlockingMode')"
        columns-class="sm:grid-cols-3"
        @update:model-value="draftForm.keyword_blocking_mode = $event as KeywordBlockingMode"
      />
    </div>

    <div>
      <div class="mb-2 flex items-center justify-between">
        <label class="input-label mb-0">{{ t('admin.riskControl.blockedKeywords') }}</label>
        <span
          class="inline-flex rounded-md px-2 py-1 text-xs"
          :class="debouncedKeywordCount > BLOCKED_KEYWORD_MAX
            ? 'bg-red-50 font-medium text-red-700 dark:bg-red-900/20 dark:text-red-300'
            : 'bg-gray-100 text-gray-500 dark:bg-dark-700 dark:text-gray-300'"
          data-testid="blocked-keyword-count"
        >
          {{ t('admin.riskControl.blockedKeywordCount', { count: debouncedKeywordCount }) }}
        </span>
      </div>
      <textarea
        v-model="draftForm.blocked_keywords_text"
        class="input min-h-52 resize-y font-mono text-sm"
        :class="fieldErrors.blocked_keywords_text ? 'border-red-500 focus:border-red-500 focus:ring-red-500/20' : ''"
        :placeholder="t('admin.riskControl.blockedKeywordsPlaceholder')"
        :disabled="draftForm.keyword_blocking_mode === 'api_only'"
        data-testid="blocked-keywords-textarea"
        @blur="syncKeywordCountNow"
      ></textarea>
      <p v-if="fieldErrors.blocked_keywords_text" class="mt-1 text-xs text-red-600 dark:text-red-400" data-testid="error-blocked-keywords">
        {{ fieldErrors.blocked_keywords_text }}
      </p>
      <p class="mt-2 text-xs text-gray-500 dark:text-gray-400">
        {{ t('admin.riskControl.blockedKeywordsLimit', { max: BLOCKED_KEYWORD_MAX }) }}
      </p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import OptionCardGroup, { type OptionCardItem } from '@/features/admin-risk-control/presentation/widgets/OptionCardGroup.vue'
import type { KeywordBlockingMode } from '@/features/admin-risk-control/data/datasources/adminRiskControlDatasource'
import type { RiskControlDraftForm } from '@/features/admin-risk-control/presentation/composables/useRiskControlConfig'
import { parseBlockedKeywords } from '@/features/admin-risk-control/presentation/composables/riskControlFormResolvers'
import {
  BLOCKED_KEYWORD_MAX,
  type RiskControlFieldErrors,
} from '@/features/admin-risk-control/presentation/composables/riskControlValidation'

const { t } = useI18n()

const draftForm = defineModel<RiskControlDraftForm>('draftForm', { required: true })

defineProps<{
  keywordBlockingModeOptions: OptionCardItem[]
  keywordNotice: {
    icon: 'infoCircle' | 'exclamationTriangle'
    toneClass: string
    iconClass: string
    titleClass: string
    title: string
    description: string
  }
  fieldErrors: RiskControlFieldErrors
}>()

const debouncedKeywordCount = ref(parseBlockedKeywords(draftForm.value.blocked_keywords_text).length)
let countTimer: number | null = null

function clearCountTimer() {
  if (countTimer !== null) {
    window.clearTimeout(countTimer)
    countTimer = null
  }
}

function syncKeywordCountNow() {
  clearCountTimer()
  debouncedKeywordCount.value = parseBlockedKeywords(draftForm.value.blocked_keywords_text).length
}

watch(
  () => draftForm.value.blocked_keywords_text,
  () => {
    clearCountTimer()
    countTimer = window.setTimeout(() => {
      countTimer = null
      debouncedKeywordCount.value = parseBlockedKeywords(draftForm.value.blocked_keywords_text).length
    }, 250)
  },
)

onUnmounted(() => {
  clearCountTimer()
})
</script>
