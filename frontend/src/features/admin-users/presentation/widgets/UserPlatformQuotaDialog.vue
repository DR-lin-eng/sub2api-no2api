<template>
  <BaseDialog
    :show="show"
    :title="t('admin.users.platformQuota.title')"
    width="wide"
    @close="$emit('close')"
  >
    <div v-if="user" class="space-y-4">
      <div
        v-if="hasActiveSubscription"
        class="rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-700 dark:border-amber-500/30 dark:bg-amber-500/10 dark:text-amber-200"
      >
        {{ t('admin.users.platformQuota.subscriptionWarning') }}
      </div>
      <p class="text-sm text-gray-600 dark:text-gray-400">
        {{ t('admin.users.platformQuota.subtitle', { email: user.email }) }}
      </p>
      <div v-if="loading" class="py-10 text-center text-gray-500 dark:text-gray-400">{{ t('common.loading') }}</div>
      <div
        v-else-if="loadError"
        data-test="load-error"
        class="flex flex-col items-center gap-3 rounded-xl border border-red-200 bg-red-50 px-4 py-6 text-center text-sm text-red-700 dark:border-red-900/50 dark:bg-red-950/30 dark:text-red-300"
      >
        <p>{{ loadError }}</p>
        <button type="button" class="btn btn-secondary btn-sm" data-test="retry-load" @click="load">
          {{ t('common.retry') }}
        </button>
      </div>
      <div v-else class="overflow-x-auto">
        <table class="min-w-full text-sm">
          <thead>
            <tr class="border-b border-gray-200 text-gray-700 dark:border-dark-700 dark:text-gray-300">
              <th class="px-3 py-2 text-left font-medium">{{ t('admin.users.platformQuota.columns.platform') }}</th>
              <th class="px-3 py-2 text-left font-medium">{{ t('admin.users.platformQuota.columns.daily') }}</th>
              <th class="px-3 py-2 text-left font-medium">{{ t('admin.users.platformQuota.columns.weekly') }}</th>
              <th class="px-3 py-2 text-left font-medium">{{ t('admin.users.platformQuota.columns.monthly') }}</th>
              <th class="px-3 py-2 text-left font-medium">{{ t('admin.users.platformQuota.columns.usage') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="row in quotas"
              :key="row.platform"
              :data-platform="row.platform"
              class="border-b border-gray-100 dark:border-dark-800"
            >
              <td class="whitespace-nowrap px-3 py-2 text-gray-900 dark:text-white">
                <div class="inline-flex items-center gap-2">
                  <PlatformIcon :platform="row.platform" size="sm" />
                  <span class="font-medium">{{ platformLabel(row.platform) }}</span>
                </div>
              </td>
              <td class="px-3 py-2">
                <div class="flex items-center gap-1">
                  <input
                    v-model.number="row.daily_limit_usd"
                    type="number"
                    min="0"
                    step="0.01"
                    class="input w-24"
                    :placeholder="t('admin.users.platformQuota.placeholder')"
                  />
                  <button
                    type="button"
                    class="text-xs text-gray-400 hover:text-amber-500 disabled:cursor-not-allowed disabled:opacity-40"
                    :disabled="!persistedPlatforms.has(row.platform) || !!resetting[`${row.platform}.daily`]"
                    :title="t('admin.users.platformQuota.reset.button')"
                    @click="requestReset(row.platform, 'daily')"
                  >↻</button>
                </div>
              </td>
              <td class="px-3 py-2">
                <div class="flex items-center gap-1">
                  <input
                    v-model.number="row.weekly_limit_usd"
                    type="number"
                    min="0"
                    step="0.01"
                    class="input w-24"
                    :placeholder="t('admin.users.platformQuota.placeholder')"
                  />
                  <button
                    type="button"
                    class="text-xs text-gray-400 hover:text-amber-500 disabled:cursor-not-allowed disabled:opacity-40"
                    :disabled="!persistedPlatforms.has(row.platform) || !!resetting[`${row.platform}.weekly`]"
                    :title="t('admin.users.platformQuota.reset.button')"
                    @click="requestReset(row.platform, 'weekly')"
                  >↻</button>
                </div>
              </td>
              <td class="px-3 py-2">
                <div class="flex items-center gap-1">
                  <input
                    v-model.number="row.monthly_limit_usd"
                    type="number"
                    min="0"
                    step="0.01"
                    class="input w-24"
                    :placeholder="t('admin.users.platformQuota.placeholder')"
                  />
                  <button
                    type="button"
                    class="text-xs text-gray-400 hover:text-amber-500 disabled:cursor-not-allowed disabled:opacity-40"
                    :disabled="!persistedPlatforms.has(row.platform) || !!resetting[`${row.platform}.monthly`]"
                    :title="t('admin.users.platformQuota.reset.button')"
                    @click="requestReset(row.platform, 'monthly')"
                  >↻</button>
                </div>
              </td>
              <td class="whitespace-nowrap px-3 py-2 text-xs text-gray-500 dark:text-gray-400">
                {{ formatUsage(row.daily_usage_usd) }} / {{ formatUsage(row.weekly_usage_usd) }} / {{ formatUsage(row.monthly_usage_usd) }}
              </td>
            </tr>
          </tbody>
        </table>
        <p class="mt-3 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.users.platformQuota.hint') }}</p>
        <div class="mt-3">
          <button type="button" class="btn btn-secondary text-sm" :disabled="!loaded" @click="requestClearAll">
            {{ t('admin.users.platformQuota.clearAll') }}
          </button>
        </div>
      </div>
    </div>
    <template #footer>
      <div class="flex justify-end gap-3">
        <button type="button" class="btn btn-secondary" @click="$emit('close')">
          {{ t('admin.users.platformQuota.cancel') }}
        </button>
        <button type="button" class="btn btn-primary" :disabled="submitting || loading || !loaded" @click="onSave">
          {{ submitting ? t('admin.users.platformQuota.saving') : t('admin.users.platformQuota.save') }}
        </button>
      </div>
    </template>
  </BaseDialog>

  <ConfirmDialog
    :show="confirmDialog.show"
    :title="confirmDialog.title"
    :message="confirmDialog.message"
    :danger="confirmDialog.danger"
    @confirm="handleConfirmDialog"
    @cancel="closeConfirmDialog"
  />
</template>

<script setup lang="ts">
import { ref, reactive, watch, computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/core/stores/appStore'
import { extractApiErrorMessage } from '@/core/utils/apiError'
import { platformLabel } from '@/core/utils/platformColors'
import {
  getPlatformQuotas,
  resetPlatformQuotaWindow,
  updatePlatformQuotas,
} from '@/features/admin-users/data/datasources/adminUsersDatasource'
import type { AdminUser } from '@/types'
import type {
  PlatformQuotaItem,
  PlatformQuotaPlatform,
  PlatformQuotaWindow,
} from '@/features/admin-users/data/dtos/adminUserDtos'
import BaseDialog from '@/common/widgets/feedback/BaseDialog.vue'
import ConfirmDialog from '@/common/widgets/feedback/ConfirmDialog.vue'
import PlatformIcon from '@/common/widgets/icons/PlatformIcon.vue'

const props = defineProps<{ show: boolean; user: AdminUser | null }>()
const emit = defineEmits(['close', 'success'])

const { t } = useI18n()
const appStore = useAppStore()

const PLATFORMS: PlatformQuotaPlatform[] = ['anthropic', 'openai', 'gemini', 'antigravity', 'grok', 'kimi', 'zhipu', 'deepseek', 'minimax', 'opencode_go', 'typesafe', 'multimodal', 'command_code', 'cline']

interface QuotaRow {
  platform: PlatformQuotaPlatform
  daily_limit_usd: number | null
  weekly_limit_usd: number | null
  monthly_limit_usd: number | null
  daily_usage_usd: number
  weekly_usage_usd: number
  monthly_usage_usd: number
}

const hasActiveSubscription = computed(() =>
  props.user?.subscriptions?.some((s) => s.status === 'active') ?? false
)

const loading = ref(false)
const loaded = ref(false)
const loadError = ref('')
const submitting = ref(false)
const resetting = reactive<Record<string, boolean>>({})
const quotas = ref<QuotaRow[]>([])
const persistedPlatforms = ref<Set<PlatformQuotaPlatform>>(new Set())
let requestVersion = 0

const confirmDialog = reactive<{
  show: boolean
  title: string
  message: string
  danger: boolean
  onConfirm: (() => void | Promise<void>) | null
}>({
  show: false,
  title: '',
  message: '',
  danger: false,
  onConfirm: null,
})

function closeConfirmDialog() {
  confirmDialog.show = false
  confirmDialog.onConfirm = null
}

async function handleConfirmDialog() {
  const action = confirmDialog.onConfirm
  closeConfirmDialog()
  if (action) await action()
}

function emptyRow(p: PlatformQuotaPlatform): QuotaRow {
  return {
    platform: p,
    daily_limit_usd: null,
    weekly_limit_usd: null,
    monthly_limit_usd: null,
    daily_usage_usd: 0,
    weekly_usage_usd: 0,
    monthly_usage_usd: 0,
  }
}

function normalize(items: PlatformQuotaItem[]): QuotaRow[] {
  const byPlatform = new Map<PlatformQuotaPlatform, PlatformQuotaItem>()
  for (const it of items) byPlatform.set(it.platform, it)
  return PLATFORMS.map((p) => {
    const it = byPlatform.get(p)
    if (!it) return emptyRow(p)
    return {
      platform: p,
      daily_limit_usd: it.daily_limit_usd ?? null,
      weekly_limit_usd: it.weekly_limit_usd ?? null,
      monthly_limit_usd: it.monthly_limit_usd ?? null,
      daily_usage_usd: it.daily_usage_usd ?? 0,
      weekly_usage_usd: it.weekly_usage_usd ?? 0,
      monthly_usage_usd: it.monthly_usage_usd ?? 0,
    }
  })
}

function applyServerItems(items: PlatformQuotaItem[]) {
  persistedPlatforms.value = new Set(items.map((it) => it.platform))
  quotas.value = normalize(items)
}

function formatUsage(n: number): string {
  if (n == null || Number.isNaN(n)) return '-'
  return n.toFixed(2)
}

async function load() {
  const user = props.user
  if (!user) return
  const version = ++requestVersion
  loading.value = true
  loaded.value = false
  loadError.value = ''
  try {
    const data = await getPlatformQuotas(user.id)
    if (version !== requestVersion) return
    applyServerItems(data.platform_quotas || [])
    loaded.value = true
  } catch (e: unknown) {
    if (version !== requestVersion) return
    const message = extractApiErrorMessage(e, t('admin.users.platformQuota.loadFailed'))
    loadError.value = message
    appStore.showError(message)
  } finally {
    if (version === requestVersion) {
      loading.value = false
    }
  }
}

watch(
  () => [props.show, props.user?.id] as const,
  ([show], _, onCleanup) => {
    requestVersion++
    onCleanup(() => { requestVersion++ })
    loaded.value = false
    loadError.value = ''
    loading.value = false
    persistedPlatforms.value = new Set()
    closeConfirmDialog()
    if (show && props.user) {
      load()
    }
  },
  { immediate: true },
)

function requestClearAll() {
  if (!loaded.value) return
  confirmDialog.title = t('admin.users.platformQuota.clearAll')
  confirmDialog.message = t('admin.users.platformQuota.clearAllConfirm')
  confirmDialog.danger = true
  confirmDialog.onConfirm = () => {
    for (const row of quotas.value) {
      row.daily_limit_usd = null
      row.weekly_limit_usd = null
      row.monthly_limit_usd = null
    }
  }
  confirmDialog.show = true
}

async function onSave() {
  if (!props.user || !loaded.value) return
  // 校验所有 input：v-model.number 在用户输入"0."等中间状态时会写回 NaN，
  // 之前的 normalizeLimit(NaN) 静默返回 null（"无限制"），把"有限额"配置悄悄改成"无限制"。
  // 这里在 save 前显式检测 NaN，提示用户修正后再提交。
  const invalid: string[] = []
  for (const row of quotas.value) {
    for (const win of ['daily', 'weekly', 'monthly'] as const) {
      const v = row[`${win}_limit_usd` as const]
      if (typeof v === 'number' && Number.isNaN(v)) {
        invalid.push(`${row.platform}.${win}`)
      }
    }
  }
  if (invalid.length > 0) {
    appStore.showError(t('admin.users.platformQuota.invalidNumber', { fields: invalid.join(', ') }))
    return
  }

  submitting.value = true
  try {
    const payload = quotas.value.map((r) => ({
      platform: r.platform,
      daily_limit_usd: normalizeLimit(r.daily_limit_usd),
      weekly_limit_usd: normalizeLimit(r.weekly_limit_usd),
      monthly_limit_usd: normalizeLimit(r.monthly_limit_usd),
    }))
    await updatePlatformQuotas(props.user.id, payload)
    appStore.showSuccess(t('admin.users.platformQuota.updateSuccess'))
    emit('success')
    emit('close')
  } catch (e: unknown) {
    appStore.showError(extractApiErrorMessage(e, t('admin.users.platformQuota.updateFailed')))
  } finally {
    submitting.value = false
  }
}

// 仅在合法输入下返回数字：null/undefined/NaN/±Inf/负数 → null（视为"无限额"）。
// 调用方负责在 NaN 路径上做单独的用户提示（见 onSave）。
function normalizeLimit(v: number | null | undefined): number | null {
  if (v === null || v === undefined) return null
  if (typeof v === 'number' && Number.isFinite(v) && v >= 0) return v
  return null
}

function requestReset(platform: PlatformQuotaPlatform, quotaWindow: PlatformQuotaWindow) {
  if (!props.user || !persistedPlatforms.value.has(platform)) return
  const label = platformLabel(platform)
  const windowLabel = t(`admin.users.platformQuota.window${quotaWindow.charAt(0).toUpperCase() + quotaWindow.slice(1)}`)
  confirmDialog.title = t('admin.users.platformQuota.reset.button')
  confirmDialog.message = t('admin.users.platformQuota.reset.confirm', { platform: label, window: windowLabel })
  confirmDialog.danger = true
  confirmDialog.onConfirm = () => executeReset(platform, quotaWindow, label, windowLabel)
  confirmDialog.show = true
}

async function executeReset(
  platform: PlatformQuotaPlatform,
  quotaWindow: PlatformQuotaWindow,
  label: string,
  windowLabel: string,
) {
  if (!props.user) return
  const key = `${platform}.${quotaWindow}`
  resetting[key] = true
  try {
    const data = await resetPlatformQuotaWindow(props.user.id, platform, quotaWindow)
    applyServerItems(data.platform_quotas || [])
    appStore.showSuccess(t('admin.users.platformQuota.reset.success', { platform: label, window: windowLabel }))
  } catch (e: unknown) {
    appStore.showError(extractApiErrorMessage(e, t('admin.users.platformQuota.reset.failed')))
  } finally {
    resetting[key] = false
  }
}
</script>
