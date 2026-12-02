<template>
  <BaseDialog
    :show="show"
    :title="t('admin.users.createUser')"
    width="normal"
    @close="$emit('close')"
  >
    <form id="create-user-form" @submit.prevent="submit" class="space-y-5">
      <div>
        <label class="input-label">{{ t('admin.users.email') }}</label>
        <input v-model="form.email" type="email" required class="input" :placeholder="t('admin.users.enterEmail')" />
      </div>
      <div>
        <label class="input-label">{{ t('admin.users.password') }}</label>
        <div class="flex gap-2">
          <div class="relative flex-1">
            <input v-model="form.password" type="text" required class="input pr-10" :placeholder="t('admin.users.enterPassword')" />
          </div>
          <button type="button" @click="generateRandomPassword" class="btn btn-secondary px-3">
            <Icon name="refresh" size="md" />
          </button>
        </div>
      </div>
      <div>
        <label class="input-label">{{ t('admin.users.username') }}</label>
        <input v-model="form.username" type="text" class="input" :placeholder="t('admin.users.enterUsername')" />
      </div>
      <div>
        <label class="input-label">{{ t('admin.users.form.roleLabel') }}</label>
        <select v-model="form.role" :disabled="!authStore.isAdmin" class="input">
          <option value="user">{{ t('admin.users.roles.user') }}</option>
          <option value="admin">{{ t('admin.users.roles.admin') }}</option>
          <option v-for="group in permissionGroups" :key="group.id" :value="group.id">{{ group.name }}</option>
        </select>
      </div>
      <div>
        <label class="input-label">{{ t('admin.users.form.schedulingTier') }}</label>
        <select v-model.number="form.scheduling_tier" :disabled="!authStore.hasPermission('users.billing')" class="input" data-test="scheduling-tier-select">
          <option :value="0">{{ t('admin.users.schedulingTiers.priority') }}</option>
          <option :value="1">{{ t('admin.users.schedulingTiers.normal') }}</option>
          <option :value="2">{{ t('admin.users.schedulingTiers.low') }}</option>
        </select>
        <p class="input-hint">{{ t('admin.users.form.schedulingTierHint') }}</p>
      </div>
      <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
        <div>
          <label class="input-label">{{ t('admin.users.columns.balance') }}</label>
          <input v-model="form.balance" :disabled="!authStore.hasPermission('users.billing')" type="number" step="any" class="input" />
        </div>
        <div>
          <label class="input-label">{{ t('admin.users.columns.concurrency') }}</label>
          <input v-model.number="form.concurrency" :disabled="!authStore.hasPermission('users.billing')" type="number" class="input" />
        </div>
      </div>
      <div>
        <label class="input-label">{{ t('admin.users.form.rpmLimit') }}</label>
        <input
          v-model.number="form.rpm_limit" :disabled="!authStore.hasPermission('users.billing')"
          type="number"
          min="0"
          step="1"
          class="input"
          :placeholder="t('admin.users.form.rpmLimitPlaceholder')"
        />
        <p class="input-hint">{{ t('admin.users.form.rpmLimitHint') }}</p>
      </div>
      <div class="rounded-lg border border-gray-200 p-3 dark:border-dark-700">
        <label class="flex cursor-pointer items-start gap-2.5 text-sm text-gray-700 dark:text-gray-200">
          <input
            v-model="form.restrict_public_groups"
            :disabled="!authStore.hasPermission('users.billing')"
            type="checkbox"
            data-test="restrict-public-groups-checkbox"
            class="mt-0.5 h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500 dark:border-dark-600 dark:bg-dark-700"
          />
          <span>
            <span class="font-medium">{{ t('admin.users.restrictPublicGroups') }}</span>
            <span class="mt-0.5 block text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.users.restrictPublicGroupsHint') }}
            </span>
          </span>
        </label>
      </div>
    </form>
    <template #footer>
      <div class="flex justify-end gap-3">
        <button @click="$emit('close')" type="button" class="btn btn-secondary">{{ t('common.cancel') }}</button>
        <button type="submit" form="create-user-form" :disabled="loading" class="btn btn-primary">
          {{ loading ? t('admin.users.creating') : t('common.create') }}
        </button>
      </div>
    </template>
  </BaseDialog>

  <!-- 创建管理员账号时后端要求 step-up 2FA，弹出 TOTP 验证后自动重试 -->
  <TotpStepUpDialog :controller="stepUp" />
</template>

<script setup lang="ts">
import { useAuthStore } from '@/features/auth'
import { reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { create as createAdminUser, listPermissionGroups } from '@/features/admin-users/data/datasources/adminUsersDatasource'
import { useAppStore } from '@/core/stores/appStore'
import BaseDialog from '@/common/widgets/feedback/BaseDialog.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import { useStepUp, isStepUpBlocked, isStepUpCancelled, stepUpBlockReason } from '@/common/composables/useStepUp'
import TotpStepUpDialog from '@/features/auth/totpStepUpDialog'
import type { RequestSchedulingTier } from '@/types'

const props = defineProps<{ show: boolean }>()
const emit = defineEmits(['close', 'success']); const { t } = useI18n()
const appStore = useAppStore()

const authStore = useAuthStore()
const permissionGroups = ref<{ id: string; name: string }[]>([])
const form = reactive({ email: '', password: '', username: '', notes: '', role: 'user', balance: '', concurrency: 1, rpm_limit: 0, scheduling_tier: 1 as RequestSchedulingTier, restrict_public_groups: false })

const stepUp = useStepUp()
const loading = ref(false)

const submit = async () => {
  if (loading.value) return
  loading.value = true
  try {
    const { balance: rawBalance, ...rest } = { ...form }
    const balance = String(rawBalance).trim()
    const payload: Partial<typeof rest> & { email: string; password: string; balance?: number } = { ...rest }
    if (balance !== '') {
      payload.balance = Number(balance)
    }
    if (!authStore.hasPermission('users.billing')) { delete payload.balance; delete payload.concurrency; delete payload.rpm_limit; delete payload.scheduling_tier; delete payload.restrict_public_groups }
    // 创建管理员属敏感操作：后端返回 STEP_UP_REQUIRED 时弹 TOTP 验证并重试
    await stepUp.run(() => createAdminUser(payload))
    appStore.showSuccess(t('admin.users.userCreated'))
    emit('success'); emit('close')
  } catch (e: any) {
    if (isStepUpCancelled(e)) {
      // 用户主动取消二次验证：静默返回，表单保持打开。
    } else if (isStepUpBlocked(e)) {
      appStore.showError(
        stepUpBlockReason(e) === 'STEP_UP_ADMIN_API_KEY_FORBIDDEN'
          ? t('stepUp.adminApiKeyForbidden')
          : t('stepUp.notEnabled')
      )
    } else {
      appStore.showError(e?.message || t('admin.users.failedToCreate'))
    }
  } finally { loading.value = false }
}

watch(() => props.show, (v) => { if(v) { Object.assign(form, { email: '', password: '', username: '', notes: '', role: 'user', balance: '', concurrency: 1, rpm_limit: 0, scheduling_tier: 1, restrict_public_groups: false }); if (authStore.isAdmin) listPermissionGroups().then((data) => { permissionGroups.value = data.groups }).catch(() => { permissionGroups.value = [] }) } }, { immediate: true })

const generateRandomPassword = () => {
  const chars = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghjkmnpqrstuvwxyz23456789!@#$%^&*'
  let p = ''; for (let i = 0; i < 16; i++) p += chars.charAt(Math.floor(Math.random() * chars.length))
  form.password = p
}
</script>
