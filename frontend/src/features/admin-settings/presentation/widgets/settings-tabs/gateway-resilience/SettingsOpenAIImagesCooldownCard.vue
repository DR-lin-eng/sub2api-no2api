<template>
  <div
    class="card"
    data-settings-section="gateway-openai-images-cooldown"
    data-testid="openai-images-cooldown-card"
  >
    <div class="border-b border-gray-100 px-6 py-4 dark:border-dark-700">
      <h2 class="text-lg font-semibold text-gray-900 dark:text-white">
        {{ t('admin.settings.openaiImagesCooldown.title') }}
      </h2>
      <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
        {{ t('admin.settings.openaiImagesCooldown.description') }}
      </p>
    </div>
    <div class="space-y-5 p-6">
      <div
        v-if="loading"
        class="flex items-center gap-2 text-gray-500 dark:text-gray-400"
      >
        <div
          class="h-4 w-4 animate-spin rounded-full border-b-2 border-primary-600"
        ></div>
        {{ t('common.loading') }}
      </div>

      <div
        v-else-if="loadFailed"
        class="flex items-center justify-between gap-4"
        data-testid="openai-images-cooldown-load-failed"
      >
        <p class="text-sm text-red-600 dark:text-red-400">
          {{ loadError || t('admin.settings.openaiImagesCooldown.loadFailed') }}
        </p>
        <button
          type="button"
          class="btn btn-secondary btn-sm"
          @click="loadSettings"
        >
          {{ t('common.retry') }}
        </button>
      </div>

      <template v-else>
        <div>
          <label
            for="openai-images-cooldown-minutes"
            class="mb-2 block text-sm font-medium text-gray-700 dark:text-gray-300"
          >
            {{ t('admin.settings.openaiImagesCooldown.cooldownMinutes') }}
          </label>
          <input
            id="openai-images-cooldown-minutes"
            v-model.number="cooldownMinutes"
            data-testid="openai-images-cooldown-minutes"
            type="number"
            min="1"
            max="120"
            step="1"
            class="input w-32"
          />
          <p class="mt-1.5 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.settings.openaiImagesCooldown.cooldownMinutesHint') }}
          </p>
          <p
            v-if="validationError"
            class="mt-1.5 text-xs text-red-600 dark:text-red-400"
            data-testid="openai-images-cooldown-validation-error"
          >
            {{ validationError }}
          </p>
        </div>

        <div
          class="flex justify-end border-t border-gray-100 pt-4 dark:border-dark-700"
        >
          <button
            type="button"
            data-testid="openai-images-cooldown-save"
            class="btn btn-primary btn-sm"
            :disabled="saving || Boolean(validationError)"
            @click="saveSettings"
          >
            <svg
              v-if="saving"
              class="mr-1 h-4 w-4 animate-spin"
              fill="none"
              viewBox="0 0 24 24"
            >
              <circle
                class="opacity-25"
                cx="12"
                cy="12"
                r="10"
                stroke="currentColor"
                stroke-width="4"
              ></circle>
              <path
                class="opacity-75"
                fill="currentColor"
                d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"
              ></path>
            </svg>
            {{ saving ? t('common.saving') : t('common.save') }}
          </button>
        </div>
      </template>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { getOpenAIImagesOAuthUnavailableCooldownSettings } from '@/features/admin-settings/data/datasources/adminSettingsQueries'
import { updateOpenAIImagesOAuthUnavailableCooldownSettings } from '@/features/admin-settings/data/datasources/adminSettingsActions'
import { useAppStore } from '@/core/stores/appStore'
import { extractApiErrorMessage } from '@/core/utils/apiError'

const DEFAULT_COOLDOWN_MINUTES = 30
const MIN_COOLDOWN_MINUTES = 1
const MAX_COOLDOWN_MINUTES = 120

const { t } = useI18n()
const appStore = useAppStore()

const loading = ref(true)
const saving = ref(false)
const loadFailed = ref(false)
const loadError = ref('')
const cooldownMinutes = ref<number>(DEFAULT_COOLDOWN_MINUTES)

const isValidCooldown = computed(() => {
  const value = cooldownMinutes.value
  return (
    typeof value === 'number' &&
    Number.isInteger(value) &&
    value >= MIN_COOLDOWN_MINUTES &&
    value <= MAX_COOLDOWN_MINUTES
  )
})

const validationError = computed(() =>
  isValidCooldown.value
    ? ''
    : t('admin.settings.openaiImagesCooldown.rangeError'),
)

async function loadSettings(): Promise<void> {
  loading.value = true
  loadFailed.value = false
  loadError.value = ''
  try {
    const settings = await getOpenAIImagesOAuthUnavailableCooldownSettings()
    const minutes = settings?.cooldown_minutes
    cooldownMinutes.value =
      typeof minutes === 'number' &&
      Number.isInteger(minutes) &&
      minutes >= MIN_COOLDOWN_MINUTES &&
      minutes <= MAX_COOLDOWN_MINUTES
        ? minutes
        : DEFAULT_COOLDOWN_MINUTES
  } catch (error: unknown) {
    loadFailed.value = true
    const message = extractApiErrorMessage(
      error,
      t('admin.settings.openaiImagesCooldown.loadFailed'),
    )
    loadError.value = message
    appStore.showError(message)
  } finally {
    loading.value = false
  }
}

async function saveSettings(): Promise<void> {
  if (saving.value) return
  if (!isValidCooldown.value) {
    appStore.showError(t('admin.settings.openaiImagesCooldown.rangeError'))
    return
  }
  saving.value = true
  try {
    const updated = await updateOpenAIImagesOAuthUnavailableCooldownSettings({
      cooldown_minutes: cooldownMinutes.value,
    })
    if (
      typeof updated?.cooldown_minutes === 'number' &&
      Number.isInteger(updated.cooldown_minutes)
    ) {
      cooldownMinutes.value = updated.cooldown_minutes
    }
    appStore.showSuccess(t('admin.settings.openaiImagesCooldown.saved'))
  } catch (error: unknown) {
    appStore.showError(
      extractApiErrorMessage(
        error,
        t('admin.settings.openaiImagesCooldown.saveFailed'),
      ),
    )
  } finally {
    saving.value = false
  }
}

onMounted(loadSettings)
</script>
