<template>
  <div class="space-y-5">
    <div class="flex flex-col gap-3 rounded-lg border border-gray-100 bg-gray-50 p-4 dark:border-dark-700 dark:bg-dark-900/30 lg:flex-row lg:items-center lg:justify-between">
      <div>
        <h3 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('admin.riskControl.auditTestInput') }}</h3>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.riskControl.auditTestInputHint') }}</p>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <button
          type="button"
          class="btn btn-secondary inline-flex items-center gap-2"
          :disabled="apiKeyTesting || inputApiKeyCount === 0 || draftForm.clear_api_key"
          @click="emit('test-api-keys', true)"
        >
          <Icon name="beaker" size="sm" :class="apiKeyTesting ? 'animate-pulse' : ''" />
          {{ apiKeyTesting ? t('admin.riskControl.testingApiKeys') : t('admin.riskControl.testInputApiKeys') }}
        </button>
        <button
          type="button"
          class="btn btn-primary inline-flex items-center gap-2"
          :disabled="apiKeyTesting || effectiveStoredApiKeyCount === 0 || pendingDeletedApiKeyCount > 0 || draftForm.clear_api_key || draftForm.api_keys_mode === 'replace'"
          @click="emit('test-api-keys', false)"
        >
          <Icon name="shield" size="sm" />
          {{ storedApiKeyTestButtonText }}
        </button>
        <button
          v-if="prompt || images.length > 0 || result"
          type="button"
          class="btn btn-secondary inline-flex items-center gap-1"
          @click="emit('clear')"
        >
          <Icon name="x" size="xs" />
          {{ t('admin.riskControl.clearAuditTest') }}
        </button>
      </div>
    </div>

    <div class="grid grid-cols-1 gap-5 xl:grid-cols-[minmax(0,1fr)_minmax(340px,440px)]">
      <div
        class="rounded-lg border border-gray-100 bg-gray-50 p-4 dark:border-dark-700 dark:bg-dark-900/30"
        @paste="emit('paste-image', $event)"
      >
        <label class="input-label">{{ t('admin.riskControl.auditTestInput') }}</label>
        <textarea
          :value="prompt"
          class="input min-h-32 resize-y text-sm"
          :placeholder="t('admin.riskControl.auditTestPromptPlaceholder')"
          @input="emit('update:prompt', ($event.target as HTMLTextAreaElement).value)"
        ></textarea>

        <div
          v-if="draftForm.engine === 'typesafe'"
          class="mt-3 flex items-start gap-2 rounded-lg border border-sky-200 bg-sky-50 px-3 py-2 text-xs text-sky-700 dark:border-sky-800 dark:bg-sky-900/20 dark:text-sky-300"
          data-testid="sandbox-typesafe-text-only-notice"
        >
          <Icon name="infoCircle" size="sm" class="mt-0.5 flex-shrink-0 text-sky-500" />
          <span>{{ t('admin.riskControl.engineTypeSafeImagesNotice') }}</span>
        </div>

        <div
          class="mt-3 rounded-lg border border-dashed border-gray-200 bg-white p-3 dark:border-dark-700 dark:bg-dark-800"
          @dragover.prevent
          @drop.prevent="emit('drop-image', $event)"
        >
          <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
            <div class="flex items-start gap-2">
              <Icon name="upload" size="md" class="mt-0.5 text-gray-400" />
              <div>
                <p class="text-sm font-medium text-gray-800 dark:text-gray-100">{{ t('admin.riskControl.auditTestImages') }}</p>
                <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.riskControl.auditTestImagesHint') }}</p>
              </div>
            </div>
            <label class="btn btn-secondary inline-flex cursor-pointer items-center gap-2">
              <Icon name="plus" size="sm" />
              {{ t('admin.riskControl.addAuditTestImage') }}
              <input
                type="file"
                accept="image/*"
                class="sr-only"
                data-testid="audit-test-image-input"
                @change="emit('upload-image', $event)"
              />
            </label>
          </div>
          <div v-if="images.length > 0" class="mt-3 grid grid-cols-2 gap-2 sm:grid-cols-4">
            <div
              v-for="(image, index) in images"
              :key="image.id"
              class="group relative aspect-square overflow-hidden rounded-lg border border-gray-100 bg-gray-100 dark:border-dark-700 dark:bg-dark-700"
            >
              <img :src="image.dataUrl" alt="" class="h-full w-full object-cover" />
              <button
                type="button"
                class="absolute right-1.5 top-1.5 flex h-7 w-7 items-center justify-center rounded-full bg-black/60 text-white opacity-100 transition-opacity focus:outline-none focus-visible:opacity-100 focus-visible:ring-2 focus-visible:ring-white sm:opacity-0 sm:group-hover:opacity-100"
                :aria-label="t('admin.riskControl.removeAuditTestImage')"
                data-testid="remove-audit-test-image"
                @click="emit('remove-image', index)"
              >
                <Icon name="x" size="xs" :stroke-width="2" />
              </button>
            </div>
          </div>
        </div>
      </div>

      <div class="rounded-lg border border-gray-100 bg-white p-4 dark:border-dark-700 dark:bg-dark-800">
        <template v-if="result">
          <div class="flex items-start justify-between gap-3">
            <div>
              <p class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('admin.riskControl.auditTestResult') }}</p>
              <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
                {{ t('admin.riskControl.auditTestHighest', { category: result.highest_category || '-', score: percent(result.highest_score) }) }}
              </p>
            </div>
            <span
              class="inline-flex rounded-full px-2 py-1 text-xs font-medium"
              :class="result.flagged ? 'bg-red-50 text-red-700 dark:bg-red-900/20 dark:text-red-300' : 'bg-emerald-50 text-emerald-700 dark:bg-emerald-900/20 dark:text-emerald-300'"
            >
              {{ result.flagged ? t('admin.riskControl.auditTestFlagged') : t('admin.riskControl.auditTestPassed') }}
            </span>
          </div>

          <div
            v-if="result.engine_meta"
            class="mt-2 flex flex-wrap items-center gap-1.5 text-xs"
            data-testid="audit-test-engine-meta"
          >
            <span class="inline-flex rounded-md bg-gray-100 px-2 py-0.5 text-gray-600 dark:bg-dark-700 dark:text-gray-300">
              {{ t('admin.riskControl.engineMetaLabel', { engine: engineLabel(result.engine_meta.engine), model: result.engine_meta.model || '-' }) }}
            </span>
            <span
              v-if="result.engine_meta.rules_version"
              class="inline-flex rounded-md bg-indigo-50 px-2 py-0.5 text-indigo-700 dark:bg-indigo-900/20 dark:text-indigo-300"
            >
              {{ t('admin.riskControl.engineRulesVersion', { version: result.engine_meta.rules_version }) }}
            </span>
            <span
              v-if="(result.engine_meta.skipped_images ?? 0) > 0"
              class="inline-flex rounded-md bg-amber-50 px-2 py-0.5 text-amber-700 dark:bg-amber-900/20 dark:text-amber-300"
              data-testid="audit-test-skipped-images"
            >
              {{ t('admin.riskControl.engineSkippedImages', { count: result.engine_meta.skipped_images }) }}
            </span>
          </div>

          <div class="mt-3">
            <div class="mb-2 flex items-center justify-between text-xs text-gray-500 dark:text-gray-400">
              <span>{{ t('admin.riskControl.auditTestComposite') }}</span>
              <span class="font-semibold text-gray-900 dark:text-white">{{ percent(result.composite_score) }}</span>
            </div>
            <div class="h-2 overflow-hidden rounded-full bg-gray-100 dark:bg-dark-700">
              <div
                class="h-full rounded-full"
                :class="result.flagged ? 'bg-red-500' : 'bg-emerald-500'"
                :style="{ width: percentWidth(result.composite_score) }"
              ></div>
            </div>
          </div>

          <div class="mt-3 max-h-64 space-y-2 overflow-y-auto pr-1">
            <div v-for="score in scoreRows" :key="score.category">
              <div class="mb-1 flex items-center justify-between gap-3 text-xs">
                <span class="truncate text-gray-600 dark:text-gray-300">{{ score.category }}</span>
                <span class="font-mono text-gray-500 dark:text-gray-400">{{ percent(score.score) }} / {{ percent(score.threshold) }}</span>
              </div>
              <div class="h-1.5 overflow-hidden rounded-full bg-gray-100 dark:bg-dark-700">
                <div
                  class="h-full rounded-full"
                  :class="score.hit ? 'bg-red-500' : 'bg-primary-500'"
                  :style="{ width: percentWidth(score.score) }"
                ></div>
              </div>
            </div>
          </div>
        </template>
        <div v-else class="flex min-h-48 flex-col items-center justify-center text-center">
          <Icon name="beaker" size="lg" class="text-gray-300 dark:text-dark-500" />
          <p class="mt-2 text-sm font-medium text-gray-700 dark:text-gray-200">{{ t('admin.riskControl.auditSandboxEmptyTitle') }}</p>
          <p class="mt-1 max-w-xs text-xs text-gray-500 dark:text-gray-400">{{ t('admin.riskControl.auditSandboxEmptyHint') }}</p>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import type {
  ContentModerationTestAuditResult,
  ModerationEngine,
} from '@/features/admin-risk-control/data/datasources/adminRiskControlDatasource'
import type { ModerationTestImageItem } from '@/features/admin-risk-control/presentation/composables/useModerationTestImages'
import type { ModerationScoreRow } from '@/features/admin-risk-control/presentation/composables/useRiskControlApiKeys'
import type { RiskControlDraftForm } from '@/features/admin-risk-control/presentation/composables/useRiskControlConfig'

const { t } = useI18n()

defineProps<{
  draftForm: RiskControlDraftForm
  prompt: string
  images: ModerationTestImageItem[]
  result: ContentModerationTestAuditResult | null
  scoreRows: ModerationScoreRow[]
  apiKeyTesting: boolean
  inputApiKeyCount: number
  effectiveStoredApiKeyCount: number
  pendingDeletedApiKeyCount: number
  storedApiKeyTestButtonText: string
}>()

const emit = defineEmits<{
  (e: 'update:prompt', value: string): void
  (e: 'upload-image', event: Event): void
  (e: 'drop-image', event: DragEvent): void
  (e: 'paste-image', event: ClipboardEvent): void
  (e: 'remove-image', index: number): void
  (e: 'clear'): void
  (e: 'test-api-keys', useInputKeys: boolean): void
}>()

function engineLabel(engine: ModerationEngine | string): string {
  if (engine === 'typesafe') return t('admin.riskControl.engineTypeSafe')
  if (engine === 'openai') return t('admin.riskControl.engineOpenAI')
  return engine || '-'
}

function percent(value: number): string {
  if (!Number.isFinite(value)) return '-'
  return `${(value * 100).toFixed(1)}%`
}

function percentWidth(value: number): string {
  if (!Number.isFinite(value)) return '0%'
  return `${Math.min(100, Math.max(0, value * 100)).toFixed(1)}%`
}
</script>
