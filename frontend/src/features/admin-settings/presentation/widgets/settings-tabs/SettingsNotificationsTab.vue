<template>
  <div data-settings-panel="notifications" class="space-y-5">
    <p v-if="loading" role="status" class="card p-6 text-center text-sm text-gray-500">{{ t('common.loading') }}</p>
    <div v-else-if="!config" class="card flex items-center justify-between gap-3 p-5 text-sm" role="alert">
      {{ t('admin.settings.notifications.loadFailed') }}
      <button type="button" class="btn btn-secondary btn-sm" @click="load">{{ t('common.retry') }}</button>
    </div>

    <fieldset v-else-if="draft" class="min-w-0 space-y-5" :disabled="busy">
      <section class="card divide-y divide-gray-100 dark:divide-dark-700" data-settings-section="notification-rules">
        <header class="flex items-center justify-between gap-4 p-5 sm:px-6">
          <div class="flex items-start gap-3">
            <span class="hidden rounded-xl bg-primary-50 p-2.5 text-primary-600 dark:bg-primary-900/30 dark:text-primary-300 sm:block">
              <Icon name="bell" size="md" />
            </span>
            <div>
              <h2 class="text-base font-semibold text-gray-900 dark:text-white">{{ t('admin.settings.notifications.enabled') }}</h2>
              <p class="hint">{{ t('admin.settings.notifications.intro') }}</p>
            </div>
          </div>
          <Toggle v-model="draft.enabled" :aria-label="t('admin.settings.notifications.enabled')" data-testid="notify-enabled" />
        </header>

        <div class="space-y-4 p-5 sm:px-6">
          <div class="grid gap-4 sm:grid-cols-2">
            <label>
              <span class="input-label">{{ t('admin.settings.notifications.scope') }}</span>
              <select v-model="scope" class="input mt-1.5" data-testid="notify-scope">
                <option value="all">{{ t('admin.settings.notifications.all') }}</option>
                <option value="selected" :disabled="!config.channels.length && !draft.channel_ids.length">{{ t('admin.settings.notifications.selected') }}</option>
              </select>
            </label>
            <label>
              <span class="input-label">{{ t('admin.settings.notifications.language') }}</span>
              <select v-model="draft.language" class="input mt-1.5">
                <option value="zh">{{ t('admin.settings.notifications.chinese') }}</option>
                <option value="en">{{ t('admin.settings.notifications.english') }}</option>
              </select>
            </label>
          </div>
          <p class="hint">{{ scope === 'all' ? t('admin.settings.notifications.allHint') : t('admin.settings.notifications.selectedHint') }}</p>
          <div v-if="scope === 'selected'" class="grid max-h-48 gap-2 overflow-y-auto rounded-xl border border-gray-200 p-3 text-sm dark:border-dark-700 sm:grid-cols-2 lg:grid-cols-3">
            <button v-for="id in missing" :key="id" type="button" class="text-left text-red-600" @click="draft.channel_ids = draft.channel_ids.filter(value => value !== id)">
              {{ t('admin.settings.notifications.missing', { id }) }}
            </button>
            <label v-for="channel in config.channels" :key="channel.id" class="flex min-w-0 items-center gap-2">
              <input v-model="draft.channel_ids" type="checkbox" :value="channel.id" />
              <span class="truncate" :title="channel.name">{{ channel.name }}</span>
              <span v-if="!channel.active" class="text-xs text-gray-500">{{ t('admin.settings.notifications.inactive') }}</span>
            </label>
          </div>
        </div>

        <div class="rule">
          <div>
            <h3 class="input-label">{{ t('admin.settings.notifications.hourly') }}</h3>
            <p class="hint">{{ t('admin.settings.notifications.hourHint', { zone: config.timezone }) }}</p>
            <label v-if="draft.hourly_enabled" class="option">
              {{ t('admin.settings.notifications.minute') }}
              <input v-model.number="draft.report_minute" data-testid="notify-minute" type="number" class="input w-20" min="0" max="59" />
              {{ t('admin.settings.notifications.minuteUnit') }}
            </label>
          </div>
          <Toggle v-model="draft.hourly_enabled" :aria-label="t('admin.settings.notifications.hourly')" data-testid="notify-hourly" />
        </div>

        <div class="rule">
          <div>
            <h3 class="input-label">{{ t('admin.settings.notifications.status') }}</h3>
            <p class="hint">{{ t('admin.settings.notifications.statusHint') }}</p>
            <div v-if="draft.status_enabled" class="mt-3 flex flex-wrap gap-x-6 gap-y-2 text-sm">
              <label class="flex items-center gap-2"><input v-model="draft.degraded_enabled" type="checkbox" />{{ t('admin.settings.notifications.degraded') }}</label>
              <label class="flex items-center gap-2"><input v-model="draft.recovery_enabled" type="checkbox" />{{ t('admin.settings.notifications.recovery') }}</label>
            </div>
          </div>
          <Toggle v-model="draft.status_enabled" :aria-label="t('admin.settings.notifications.status')" />
        </div>

        <div class="rule">
          <div>
            <h3 class="input-label">{{ t('admin.settings.notifications.balance') }}</h3>
            <p class="hint">{{ t('admin.settings.notifications.balanceHint') }}</p>
            <label v-if="draft.balance_enabled" class="option">
              {{ t('admin.settings.notifications.cooldown') }}
              <input v-model.number="draft.cooldown_minutes" type="number" class="input w-24" min="1" max="1440" />
              {{ t('admin.settings.notifications.cooldownUnit') }}
            </label>
          </div>
          <Toggle v-model="draft.balance_enabled" :aria-label="t('admin.settings.notifications.balance')" />
        </div>
      </section>

      <section class="card divide-y divide-gray-100 dark:divide-dark-700" data-settings-section="notification-targets">
        <header class="p-5 sm:px-6">
          <h2 class="text-base font-semibold text-gray-900 dark:text-white">{{ t('admin.settings.notifications.destinations') }}</h2>
          <p class="hint">{{ t('admin.settings.notifications.targetHint') }}</p>
        </header>
        <div v-for="provider in notificationProviders" :key="provider" class="grid items-start gap-3 p-5 sm:px-6 lg:grid-cols-[14rem_minmax(0,1fr)]">
          <div class="flex items-center gap-3 lg:pt-2">
            <Toggle v-model="draft.targets[provider].enabled" :aria-label="name(provider)" :data-testid="`notify-toggle-${provider}`" :disabled="draft.targets[provider].clear" />
            <label class="text-sm font-medium" :for="`notify-${provider}`">{{ name(provider) }}</label>
          </div>
          <div>
            <div class="flex items-center gap-2">
              <input
                :id="`notify-${provider}`"
                v-model.trim="draft.targets[provider].secret"
                :type="provider === 'email' ? 'email' : 'password'"
                autocomplete="new-password"
                autocapitalize="none"
                spellcheck="false"
                maxlength="256"
                class="input min-w-0 flex-1"
                :disabled="draft.targets[provider].clear"
                :placeholder="config.targets[provider].configured ? t('admin.settings.notifications.savedTarget') : labels[provider].field"
              />
              <button
                class="btn btn-secondary shrink-0"
                type="button"
                :data-testid="`notify-test-${provider}`"
                :disabled="!hasTarget(provider)"
                @click="test(provider)"
              >
                {{ testing === provider ? t('admin.settings.notifications.testing') : t('admin.settings.notifications.test') }}
              </button>
            </div>
            <div class="mt-2 flex flex-wrap items-center justify-between gap-2 text-xs text-gray-500 dark:text-gray-400">
              <span>{{ labels[provider].hint }}</span>
              <label v-if="config.targets[provider].configured" class="flex items-center gap-2">
                <input v-model="draft.targets[provider].clear" type="checkbox" @change="onClear(provider)" />
                {{ t('admin.settings.notifications.remove') }}
              </label>
            </div>
            <p v-if="config.targets[provider].last" class="mt-1 text-xs" :class="config.targets[provider].last?.success ? 'text-emerald-600 dark:text-emerald-400' : 'text-red-600 dark:text-red-400'">
              {{ lastDelivery(provider) }}
            </p>
          </div>
        </div>
      </section>
      <div class="sticky bottom-0 z-20 flex flex-wrap items-center justify-end gap-3 rounded-xl border border-gray-200 bg-white/95 p-4 shadow-sm backdrop-blur dark:border-dark-700 dark:bg-dark-800/95">
        <p v-if="error" role="alert" class="mr-auto text-sm text-red-600 dark:text-red-400">{{ error }}</p>
        <button type="button" class="btn btn-primary" data-testid="notify-save" @click="save">
          {{ saving ? t('admin.settings.saving') : t('admin.settings.notifications.save') }}
        </button>
      </div>
    </fieldset>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Toggle from '@/common/widgets/forms/Toggle.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import { isStepUpBlocked, isStepUpCancelled } from '@/common/composables/useStepUp'
import { useAppStore } from '@/core/stores/appStore'
import { getNotifications, testNotification, updateNotifications } from '@/features/admin-settings/data/datasources/notificationsDatasource'
import { notificationProviders, type NotificationConfig, type NotificationInput, type NotificationProvider } from '@/features/admin-settings/data/dtos/notificationDtos'
import { useSettingsPageContext } from '@/features/admin-settings/presentation/composables/settingsPageContext'

const { t, locale } = useI18n()
const { settingsStepUp } = useSettingsPageContext()
const app = useAppStore()
const config = ref<NotificationConfig>()
const draft = ref<NotificationInput>()
const loading = ref(false)
const saving = ref(false)
const testing = ref<NotificationProvider>()
const busy = computed(() => saving.value || !!testing.value)
const error = ref('')
const scope = ref<'all' | 'selected'>('all')
const missing = computed(() => draft.value?.channel_ids.filter(id => !config.value?.channels.some(c => c.id === id)) ?? [])
const labels = computed(() => ({
  email: {
    name: t('admin.settings.notifications.names.email'),
    field: t('admin.settings.notifications.fields.email'),
    hint: t('admin.settings.notifications.hints.email'),
  },
  bark: {
    name: t('admin.settings.notifications.names.bark'),
    field: t('admin.settings.notifications.fields.bark'),
    hint: t('admin.settings.notifications.hints.bark'),
  },
  serverchan: {
    name: t('admin.settings.notifications.names.serverchan'),
    field: t('admin.settings.notifications.fields.serverchan'),
    hint: t('admin.settings.notifications.hints.serverchan'),
  },
  pushplus: {
    name: t('admin.settings.notifications.names.pushplus'),
    field: t('admin.settings.notifications.fields.pushplus'),
    hint: t('admin.settings.notifications.hints.pushplus'),
  },
}))
const name = (p: NotificationProvider) => labels.value[p].name

function apply(value: NotificationConfig) {
  const { targets, channels, timezone, ...policy } = value
  config.value = { ...policy, targets, channels, timezone }
  scope.value = policy.channel_ids.length ? 'selected' : 'all'
  const target = (p: NotificationProvider) => ({ enabled: targets[p].enabled, secret: '', clear: false })
  draft.value = {
    ...policy, channel_ids: [...policy.channel_ids],
    targets: { email: target('email'), bark: target('bark'), serverchan: target('serverchan'), pushplus: target('pushplus') }
  }
}

async function load() {
  loading.value = true
  try {
    apply(await getNotifications())
  } catch {
    config.value = undefined
  } finally {
    loading.value = false
  }
}

function lastDelivery(p: NotificationProvider) {
  const last = config.value?.targets[p].last
  if (!last) return ''
  const time = new Date(last.attempt * 1000).toLocaleString(locale.value)
  return last.success ? t('admin.settings.notifications.lastSuccess', { time }) : t('admin.settings.notifications.lastFailure', { time })
}

function hasTarget(p: NotificationProvider) {
  const target = draft.value?.targets[p]
  return target && !target.clear && (target.secret || config.value?.targets[p].configured)
}

function onClear(p: NotificationProvider) {
  const target = draft.value?.targets[p]
  if (target?.clear) {
    target.enabled = false
    target.secret = ''
  }
}

function validate(input: NotificationInput) {
  if (!Number.isInteger(input.report_minute) || input.report_minute < 0 || input.report_minute > 59 ||
      !Number.isInteger(input.cooldown_minutes) || input.cooldown_minutes < 1 || input.cooldown_minutes > 1440) return t('admin.settings.notifications.invalidTime')
  if (scope.value === 'selected' && (!input.channel_ids.length || missing.value.length)) return t('admin.settings.notifications.invalidScope')
  if (input.enabled && !input.hourly_enabled && !input.status_enabled && !input.balance_enabled) return t('admin.settings.notifications.invalidRule')
  const enabled = notificationProviders.filter(p => input.targets[p].enabled)
  if (input.enabled && !enabled.length) return t('admin.settings.notifications.noTarget')
  const invalid = enabled.find(p => !hasTarget(p))
  return invalid ? t('admin.settings.notifications.missingTarget', { name: name(invalid) }) : ''
}

function failed(err: unknown, fallback: string) {
  if (isStepUpCancelled(err)) return
  error.value = isStepUpBlocked(err) ? t('stepUp.notEnabled') : fallback
}

async function save() {
  if (!draft.value || busy.value) return
  error.value = validate(draft.value)
  if (error.value) return
  const input = { ...draft.value, channel_ids: scope.value === 'all' ? [] : draft.value.channel_ids }
  saving.value = true
  try {
    apply(await settingsStepUp.run(() => updateNotifications(input)))
    app.showSuccess(t('admin.settings.notifications.saved'))
  } catch (err) {
    failed(err, t('admin.settings.notifications.saveFailed'))
  } finally {
    saving.value = false
  }
}

async function test(p: NotificationProvider) {
  if (!draft.value || busy.value || !hasTarget(p)) return
  const { targets, language } = draft.value
  error.value = ''
  testing.value = p
  try {
    await settingsStepUp.run(() => testNotification(p, targets[p].secret, language))
    app.showSuccess(t('admin.settings.notifications.testSuccess', { name: name(p) }))
  } catch (err) {
    failed(err, t('admin.settings.notifications.testFailure'))
  } finally {
    testing.value = undefined
  }
}

onMounted(load)
</script>

<style scoped>
.hint { @apply mt-1 text-sm leading-relaxed text-gray-500 dark:text-gray-400; }
.rule { @apply flex items-start justify-between gap-4 p-5 pr-9 sm:px-6; }
.option { @apply mt-3 flex flex-wrap items-center gap-2 text-sm; }
</style>
