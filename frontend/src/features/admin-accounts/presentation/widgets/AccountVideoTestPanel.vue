<template>
  <section class="min-w-0 space-y-4 text-sm" data-testid="account-video-test">
    <TotpStepUpDialog :controller="stepUp" />
    <p class="rounded-xl border border-amber-200 bg-amber-50 p-3 text-xs leading-5 text-amber-900 dark:border-amber-900 dark:bg-amber-950/40 dark:text-amber-100">
      {{ t('admin.accounts.videoGeneration.costHint') }}
    </p>
    <p v-if="error" role="alert" class="break-words text-sm text-red-600">{{ error }}</p>
    <div v-if="!pendingID" class="space-y-4">
      <div class="grid min-w-0 gap-3" :class="{ 'sm:grid-cols-2': !groupLocked }">
        <label v-if="!groupLocked" class="min-w-0">
          <span class="input-label">{{ t('admin.accounts.videoGeneration.group') }}</span>
          <select v-model.number="selectedGroup" class="input w-full" :disabled="groupLocked || loading || submitting" data-testid="video-test-group" @change="changeGroup">
            <option v-if="!options.groups.length" :value="0">{{ t('admin.accounts.videoGeneration.ungrouped') }}</option>
            <option v-for="g in options.groups" :key="g.id" :value="g.id">{{ g.name }}</option>
          </select>
        </label>
        <label class="min-w-0">
          <span class="input-label">{{ t('admin.accounts.videoGeneration.model') }}</span>
          <Select v-model="model" :options="modelOptions" :disabled="!ready || loading || submitting"
            :searchable="true" :creatable="true" :creatable-prefix="t('admin.accounts.videoGeneration.useModel')"
            :aria-label="t('admin.accounts.videoGeneration.model')" :placeholder="t('admin.accounts.videoGeneration.choose')"
            data-testid="video-test-model" />
        </label>
      </div>
      <p v-if="loading" class="text-xs text-gray-500">{{ t('common.loading') }}</p>
      <button v-else type="button" class="text-xs text-primary-700 dark:text-primary-400" @click="loadOptions">{{ t('admin.accounts.videoGeneration.refreshOptions') }}</button>
      <p v-if="ready && !options.models.length" class="text-xs text-gray-500">{{ t('admin.accounts.videoGeneration.emptyModels') }}</p>
      <p v-if="limits.note" class="whitespace-pre-wrap break-words rounded-lg bg-gray-50 p-3 text-sm dark:bg-dark-700">{{ limits.note }}</p>
      <label class="block">
        <span class="input-label">{{ t('admin.accounts.videoGeneration.prompt') }} ({{ Array.from(prompt.trim()).length }}/{{ limits.maxPromptChars }})</span>
        <textarea v-model="prompt" rows="3" class="input w-full" :placeholder="t('admin.accounts.videoGeneration.promptHint')" data-testid="video-test-prompt"></textarea>
      </label>
      <div class="grid grid-cols-3 gap-2 sm:gap-3">
        <label class="min-w-0 text-xs font-medium">{{ t('admin.accounts.videoGeneration.duration') }}
          <input v-model.number="duration" type="number" :min="limits.duration.min" :max="limits.duration.max" class="input mt-1 w-full min-w-0 px-2 text-sm" data-testid="video-test-duration" />
          <span class="text-xs text-gray-500">{{ limits.duration.min }}–{{ limits.duration.max }} s</span>
        </label>
        <label class="min-w-0 text-xs font-medium">{{ t('admin.accounts.videoGeneration.resolution') }}
          <select v-model="resolution" class="input mt-1 w-full min-w-0 px-2 text-sm" data-testid="video-test-resolution"><option v-for="tier in tiers" :key="tier" :value="tier">{{ tier }}</option></select>
        </label>
        <label class="min-w-0 text-xs font-medium">{{ t('admin.accounts.videoGeneration.ratio') }}
          <select v-model="ratio" class="input mt-1 w-full min-w-0 px-2 text-sm"><option v-for="value in ratios" :key="value">{{ value }}</option></select>
        </label>
      </div>
      <details v-if="kinds.some(kind => limits.maxFiles[kind] || limits.minFiles[kind] || references[kind])" :open="requiredRefs" class="space-y-3 rounded-xl border border-gray-200 p-3 dark:border-dark-600" data-testid="video-test-refs">
        <summary class="cursor-pointer text-sm font-medium">{{ requiredRefs ? t('admin.accounts.videoGeneration.requiredRefs') : t('admin.accounts.videoGeneration.references') }}</summary>
        <p class="my-2 text-xs leading-5 text-gray-500">{{ t('admin.accounts.videoGeneration.urlHint') }}</p>
        <label v-for="kind in kinds" v-show="limits.maxFiles[kind] || limits.minFiles[kind] || references[kind]" :key="kind" class="mt-3 block">
          <span class="text-xs">{{ labels[kind] }} {{ lines(kind).length }}/{{ limits.maxFiles[kind] }}
            <span v-if="limits.minFiles[kind]">({{ t('admin.accounts.videoGeneration.minimum') }} {{ limits.minFiles[kind] }})</span>
          </span>
          <textarea v-model="references[kind]" rows="2" class="input mt-1 w-full text-xs" :disabled="(!limits.allowUpload || limits.maxFiles[kind] === 0) && !references[kind]" :data-testid="'video-test-' + kind" placeholder="https://…"></textarea>
        </label>
      </details>
      <p v-if="issue && model && prompt" class="text-xs text-amber-700 dark:text-amber-300" role="alert">{{ issueText }}</p>
      <label class="flex items-start gap-2 text-sm">
        <input v-model="confirmed" class="mt-1" type="checkbox" data-testid="video-test-charge" />
        <span>{{ t('admin.accounts.videoGeneration.confirm') }}</span>
      </label>
      <button type="button" class="btn btn-primary w-full" :disabled="!canSubmit" data-testid="video-test-submit" @click="submit">
        {{ submitting ? t('admin.accounts.videoGeneration.submitting') : t('admin.accounts.videoGeneration.submit') }}
      </button>
      <details class="text-xs text-gray-600 dark:text-gray-300">
        <summary class="cursor-pointer">{{ t('admin.accounts.videoGeneration.restore') }}</summary>
        <div class="mt-2 flex flex-wrap gap-2">
          <input v-model="lookupID" class="input min-w-0 flex-1" maxlength="36" :placeholder="t('admin.accounts.videoGeneration.testID')" data-testid="video-test-lookup" />
          <button type="button" class="btn btn-secondary" :disabled="!validLookup || checking" @click="lookup">{{ t('admin.accounts.videoGeneration.query') }}</button>
        </div>
      </details>
    </div>
    <div v-else class="space-y-3 rounded-xl border border-gray-200 p-3 dark:border-dark-600" data-testid="video-test-result">
      <p class="text-xs text-gray-500">{{ t('admin.accounts.videoGeneration.testID') }}</p>
      <code class="block break-all select-all text-xs">{{ pendingID }}</code>
      <template v-if="task">
        <p class="break-all text-sm font-semibold">{{ task.model }}</p>
        <p class="text-xs text-gray-500">{{ task.duration }} s · {{ task.resolution }} · {{ task.aspect_ratio }}</p>
        <p v-if="task.provider_task_id" class="break-all text-xs">{{ t('admin.accounts.videoGeneration.providerID') }} {{ task.provider_task_id }}</p>
        <p class="font-medium" :class="task.status === 'failed' ? 'text-red-600' : 'text-primary-700 dark:text-primary-400'" data-testid="video-test-status">{{ states[task.status] }}<span v-if="task.progress > 0"> · {{ task.progress }}%</span></p>
        <progress v-if="task.status === 'queued' || task.status === 'in_progress'" class="h-1 w-full" max="100" :value="task.progress"></progress>
        <p v-if="task.status === 'unknown'" class="text-sm text-amber-700 dark:text-amber-300">{{ t('admin.accounts.videoGeneration.unknownHint') }}</p>
        <p v-if="task.status === 'failed'" class="text-sm text-red-600">{{ task.message }}</p>
      </template>
      <p v-else-if="submitting || checking" class="text-sm text-primary-700 dark:text-primary-400">{{ submitting ? t('admin.accounts.videoGeneration.submitting') : t('common.loading') }}</p>
      <p v-else class="text-sm text-amber-700 dark:text-amber-300">{{ t('admin.accounts.videoGeneration.lostReceipt') }}</p>
      <p v-if="(stopped || restored) && task?.status !== 'completed' && task?.status !== 'failed'" class="text-xs text-gray-500">{{ t('admin.accounts.videoGeneration.queryHint') }}</p>
      <div v-if="!submitting" class="flex flex-wrap gap-2">
        <button type="button" class="btn btn-secondary text-sm" :disabled="checking || submitting" data-testid="video-test-check" @click="resume">{{ checking ? t('common.loading') : t('admin.accounts.videoGeneration.query') }}</button>
        <button v-if="task && ['queued', 'in_progress'].includes(task.status) && !stopped" type="button" class="btn btn-secondary text-sm" @click="stopPolling">{{ t('admin.accounts.videoGeneration.pause') }}</button>
        <button v-if="task?.status === 'completed'" type="button" class="btn btn-primary text-sm" :disabled="previewing" data-testid="video-test-preview" @click="loadPreview">{{ previewing ? t('common.loading') : t('admin.accounts.videoGeneration.preview') }}</button>
      </div>
      <p v-if="previewError" role="alert" class="text-sm text-red-600">{{ preview ? previewError : t('admin.accounts.videoGeneration.previewError') + ' ' + previewError }}</p>
      <video v-if="preview" :src="preview" @error="previewError = t('admin.accounts.videoGeneration.playbackError')" class="max-h-80 w-full rounded-lg bg-black" controls playsinline preload="metadata" data-testid="video-test-player"></video>
      <a v-if="preview" class="inline-block text-sm text-primary-700 underline dark:text-primary-300" :href="preview" :download="'video-test-' + pendingID + '.' + extension">{{ t('admin.accounts.videoGeneration.download') }}</a>
      <div v-if="!submitting && !checking" class="space-y-2 border-t border-gray-200 pt-3 dark:border-dark-600">
        <label class="flex items-start gap-2 text-xs"><input v-model="newAcknowledged" type="checkbox" class="mt-0.5" data-testid="video-test-new-confirm" />{{ t('admin.accounts.videoGeneration.newWarning') }}</label>
        <button type="button" class="btn btn-secondary text-xs" :disabled="!newAcknowledged || submitting" data-testid="video-test-new" @click="newTest(newAcknowledged); newAcknowledged = false">{{ t('admin.accounts.videoGeneration.newTest') }}</button>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore, TotpStepUpDialog } from '@/features/auth'
import Select from '@/common/widgets/forms/Select.vue'
import { useAccountVideoTest } from '../composables/useAccountVideoTest'
const props = defineProps<{ accountId: number; groupId?: number; groupLocked?: boolean; channelId?: number }>()
const auth = useAuthStore()
const { t } = useI18n()
const {
  selectedGroup, options, model, prompt, duration, resolution, ratio, references, confirmed, task, pendingID,
  stepUp, ready, lookupID, validLookup, lookup, extension,
  submitting, loading, checking, previewing, error, previewError, preview, restored, stopped, limits, tiers, ratios,
  issue, canSubmit, lines, loadOptions, submit, loadPreview, stopPolling, resume, newTest, restore,
} = useAccountVideoTest(props.accountId, auth.user?.id ?? 0, props.groupId, undefined, props.channelId)
const modelOptions = computed(() => options.value.models.map(item => ({ label: item.id, value: item.id })))
const kinds = ['image', 'video', 'audio'] as const
const requiredRefs = computed(() => kinds.some(kind => limits.value.minFiles[kind] > 0))
const newAcknowledged = ref(false)
const labels = computed(() => ({
  image: t('admin.accounts.videoGeneration.image'), video: t('admin.accounts.videoGeneration.video'), audio: t('admin.accounts.videoGeneration.audio'),
}))
const states = computed(() => ({
  unknown: t('admin.accounts.videoGeneration.unknown'), queued: t('admin.accounts.videoGeneration.queued'),
  in_progress: t('admin.accounts.videoGeneration.generating'), completed: t('admin.accounts.videoGeneration.completed'), failed: t('admin.accounts.videoGeneration.failed'),
}))
const issueText = computed(() => ({
  required: t('admin.accounts.videoGeneration.required'),
  prompt: t('admin.accounts.videoGeneration.promptTooLong'),
  settings: t('admin.accounts.videoGeneration.settingsInvalid'),
  references: t('admin.accounts.videoGeneration.refsInvalid'),
  '': '',
})[issue.value])
async function changeGroup() { model.value = ''; confirmed.value = false; await loadOptions() }
onMounted(() => { restore(); if (!pendingID.value) void loadOptions() })
</script>
