<template>
  <AccountSectionCard
    icon="sparkles"
    :title="t('admin.accounts.grokMediaEligibility.title')"
    :subtitle="t('admin.accounts.grokMediaEligibility.hint')"
    data-testid="grok-media-eligibility-card"
  >
    <Select
      :model-value="mode"
      :options="modeOptions"
      :disabled="loading || saving"
      :aria-label="t('admin.accounts.grokMediaEligibility.title')"
      data-testid="grok-media-eligibility-mode"
      @update:model-value="onModeChange"
    />
    <p v-if="loading" class="text-xs text-gray-500 dark:text-gray-400">
      {{ t('admin.accounts.grokMediaEligibility.loading') }}
    </p>
    <p v-else-if="errorKey" role="alert" class="text-xs text-red-600 dark:text-red-400">
      {{ t(errorKey) }}
    </p>
    <div
      v-else-if="state"
      class="flex flex-wrap items-center gap-2 rounded-lg bg-gray-50 p-3 text-xs text-gray-700 dark:bg-dark-700 dark:text-gray-200"
    >
      <span class="font-medium text-gray-900 dark:text-gray-100">
        {{ t('admin.accounts.grokMediaEligibility.current') }}
      </span>
      <span class="inline-flex flex-wrap items-center gap-1.5" data-testid="grok-media-eligibility-status">
        <span
          class="inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-medium"
          :class="
            state.eligible
              ? 'bg-emerald-100 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300'
              : 'bg-amber-100 text-amber-700 dark:bg-amber-900/30 dark:text-amber-300'
          "
          data-testid="grok-media-eligibility-badge"
        >
          {{ state.eligible ? t('admin.accounts.grokMediaEligibility.eligible') : t('admin.accounts.grokMediaEligibility.ineligible') }}
        </span>
        <span class="text-gray-600 dark:text-gray-300">· {{ reasonLabel }}</span>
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
  </AccountSectionCard>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Select from '@/common/widgets/forms/Select.vue'
import AccountSectionCard from './AccountSectionCard.vue'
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

const modeOptions = computed(() => [
  { value: 'auto', label: t('admin.accounts.grokMediaEligibility.auto') },
  { value: 'enabled', label: t('admin.accounts.grokMediaEligibility.enabled') },
  { value: 'disabled', label: t('admin.accounts.grokMediaEligibility.disabled') },
])

const reasonLabel = computed(() => {
  const reason = state.value?.reason ?? ''
  const key = `admin.accounts.grokMediaEligibility.reasons.${reason}`
  return te(key) ? t(key) : reason
})

async function load(accountId: number) {
  const version = ++requestVersion
  loading.value = true
  saving.value = false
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

async function onModeChange(value: string | number | boolean | null) {
  if (value !== 'auto' && value !== 'enabled' && value !== 'disabled') return
  const next: GrokMediaEligibilityMode = value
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
    if (version === requestVersion) saving.value = false
  }
}

watch(() => props.accountId, (id) => { void load(id) }, { immediate: true })
</script>
