<template>
  <section
    class="space-y-3 rounded-lg border border-gray-200 p-4 dark:border-dark-600"
    data-testid="grok-media-eligibility-card"
  >
    <div>
      <h3 class="font-medium">{{ t('admin.accounts.grokMediaEligibility.title') }}</h3>
      <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
        {{ t('admin.accounts.grokMediaEligibility.hint') }}
      </p>
    </div>
    <select
      :value="mode"
      class="input"
      data-testid="grok-media-eligibility-mode"
      :disabled="loading || saving"
      @change="onModeChange"
    >
      <option value="auto">{{ t('admin.accounts.grokMediaEligibility.auto') }}</option>
      <option value="enabled">{{ t('admin.accounts.grokMediaEligibility.enabled') }}</option>
      <option value="disabled">{{ t('admin.accounts.grokMediaEligibility.disabled') }}</option>
    </select>
    <p v-if="loading" class="text-xs text-gray-500 dark:text-gray-400">
      {{ t('admin.accounts.grokMediaEligibility.loading') }}
    </p>
    <p v-else-if="errorKey" role="alert" class="text-xs text-red-600 dark:text-red-400">
      {{ t(errorKey) }}
    </p>
    <div v-else-if="state" class="rounded-lg bg-gray-50 p-3 text-xs dark:bg-dark-700">
      <span class="font-medium">{{ t('admin.accounts.grokMediaEligibility.current') }}</span>
      <span class="ml-1" data-testid="grok-media-eligibility-status">
        {{ state.eligible ? t('admin.accounts.grokMediaEligibility.eligible') : t('admin.accounts.grokMediaEligibility.ineligible') }}
        · {{ reasonLabel }}
      </span>
    </div>
    <p
      v-if="mode === 'enabled'"
      class="rounded-lg bg-amber-50 p-3 text-xs text-amber-700 dark:bg-amber-900/20 dark:text-amber-400"
    >
      {{ t('admin.accounts.grokMediaEligibility.forceEnableWarning') }}
    </p>
    <p v-else-if="mode === 'auto'" class="text-xs text-gray-500 dark:text-gray-400">
      {{ t('admin.accounts.grokMediaEligibility.autoHint') }}
    </p>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  getGrokMediaEligibility,
  updateGrokMediaEligibility,
  type GrokMediaEligibilityMode,
  type GrokMediaEligibilityState,
} from '@/features/admin-accounts/data/datasources/grokDatasource'

const props = defineProps<{ accountId: number }>()
const emit = defineEmits<{ updated: [mode: GrokMediaEligibilityMode] }>()

const { t, te } = useI18n()
const mode = ref<GrokMediaEligibilityMode>('auto')
const state = ref<GrokMediaEligibilityState | null>(null)
const loading = ref(false)
const saving = ref(false)
const errorKey = ref('')
let requestVersion = 0

const reasonLabel = computed(() => {
  const reason = state.value?.reason ?? ''
  const key = `admin.accounts.grokMediaEligibility.reasons.${reason}`
  return te(key) ? t(key) : reason
})

async function load(accountId: number) {
  const version = ++requestVersion
  loading.value = true
  errorKey.value = ''
  state.value = null
  try {
    const next = await getGrokMediaEligibility(accountId)
    if (version !== requestVersion) return
    state.value = next
    mode.value = next.mode
  } catch {
    if (version !== requestVersion) return
    errorKey.value = 'admin.accounts.grokMediaEligibility.loadFailed'
  } finally {
    if (version === requestVersion) loading.value = false
  }
}

async function onModeChange(event: Event) {
  const next = (event.target as HTMLSelectElement).value as GrokMediaEligibilityMode
  const previous = mode.value
  if (next === previous || saving.value) return
  const version = ++requestVersion
  mode.value = next
  saving.value = true
  errorKey.value = ''
  try {
    const updated = await updateGrokMediaEligibility(props.accountId, next)
    if (version !== requestVersion) return
    state.value = updated
    mode.value = updated.mode
    emit('updated', updated.mode)
  } catch {
    if (version !== requestVersion) return
    mode.value = previous
    errorKey.value = 'admin.accounts.grokMediaEligibility.saveFailed'
  } finally {
    saving.value = false
  }
}

watch(() => props.accountId, (id) => { void load(id) }, { immediate: true })
</script>
