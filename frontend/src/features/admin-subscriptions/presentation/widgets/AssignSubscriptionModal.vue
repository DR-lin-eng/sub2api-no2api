<template>
  <BaseDialog
    :show="show"
    :title="t('admin.subscriptions.assignSubscription')"
    width="normal"
    @close="handleClose"
  >
    <form
      id="assign-subscription-form"
      class="space-y-5"
      @submit.prevent="handleSubmit"
    >
      <div>
        <label class="input-label">{{ t('admin.subscriptions.form.user') }}</label>
        <UserSearchSelect
          v-model="selectedUser"
          search-key="assign-modal-user"
          :placeholder="t('admin.usage.searchUserPlaceholder')"
        />
      </div>

      <div>
        <label class="input-label">{{ t('admin.subscriptions.form.group') }}</label>
        <Select
          v-model="groupId"
          :options="subscriptionGroupOptions"
          :placeholder="t('admin.subscriptions.selectGroup')"
        >
          <template #selected="{ option }">
            <GroupBadge
              v-if="option"
              :name="(option as unknown as GroupOption).label"
              :platform="(option as unknown as GroupOption).platform"
              :subscription-type="(option as unknown as GroupOption).subscriptionType"
              :rate-multiplier="(option as unknown as GroupOption).rate"
            />
            <span v-else class="text-gray-400">{{ t('admin.subscriptions.selectGroup') }}</span>
          </template>
          <template #option="{ option, selected }">
            <GroupOptionItem
              :name="(option as unknown as GroupOption).label"
              :platform="(option as unknown as GroupOption).platform"
              :subscription-type="(option as unknown as GroupOption).subscriptionType"
              :rate-multiplier="(option as unknown as GroupOption).rate"
              :description="(option as unknown as GroupOption).description"
              :selected="selected"
            />
          </template>
        </Select>
        <p class="input-hint">{{ t('admin.subscriptions.groupHint') }}</p>
      </div>

      <div>
        <label class="input-label">{{ t('admin.subscriptions.form.validityDays') }}</label>
        <input v-model.number="validityDays" type="number" min="1" class="input" />
        <p class="input-hint">{{ t('admin.subscriptions.validityHint') }}</p>
      </div>
    </form>

    <template #footer>
      <div class="flex justify-end gap-3">
        <button type="button" class="btn btn-secondary" :disabled="submitting" @click="handleClose">
          {{ t('common.cancel') }}
        </button>
        <button
          type="submit"
          form="assign-subscription-form"
          :disabled="submitting"
          class="btn btn-primary"
        >
          <svg
            v-if="submitting"
            class="-ml-1 mr-2 h-4 w-4 animate-spin"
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
          {{ submitting ? t('admin.subscriptions.assigning') : t('admin.subscriptions.assign') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/core/stores/appStore'
import adminSubscriptionsAPI from '@/features/admin-subscriptions/data/datasources/adminSubscriptionsDatasource'
import type { Group, GroupPlatform, SubscriptionType } from '@/types'
import type { SimpleUser } from '@/features/admin-usage/data/datasources/adminUsageDatasource'
import BaseDialog from '@/common/widgets/feedback/BaseDialog.vue'
import Select from '@/common/widgets/forms/Select.vue'
import GroupBadge from '@/common/widgets/data/GroupBadge.vue'
import GroupOptionItem from '@/common/widgets/data/GroupOptionItem.vue'
import UserSearchSelect from './UserSearchSelect.vue'

interface GroupOption extends Record<string, unknown> {
  value: number
  label: string
  description: string | null
  platform: GroupPlatform
  subscriptionType: SubscriptionType
  rate: number
}

interface Props {
  show: boolean
  groups: Group[]
}

interface Emits {
  (e: 'close'): void
  (e: 'assigned'): void
}

const props = defineProps<Props>()
const emit = defineEmits<Emits>()

const { t } = useI18n()
const appStore = useAppStore()

const selectedUser = ref<SimpleUser | null>(null)
const groupId = ref<number | null>(null)
const validityDays = ref<number>(30)
const submitting = ref(false)

const subscriptionGroupOptions = computed<GroupOption[]>(() =>
  props.groups
    .filter((g) => g.subscription_type === 'subscription' && g.status === 'active')
    .map((g) => ({
      value: g.id,
      label: g.name,
      description: g.description,
      platform: g.platform,
      subscriptionType: g.subscription_type,
      rate: g.rate_multiplier
    }))
)

watch(
  () => props.show,
  (visible) => {
    if (!visible) {
      resetForm()
    }
  }
)

function resetForm() {
  selectedUser.value = null
  groupId.value = null
  validityDays.value = 30
}

function handleClose() {
  if (submitting.value) return
  resetForm()
  emit('close')
}

async function handleSubmit() {
  if (submitting.value) return
  if (!selectedUser.value?.id) {
    appStore.showError(t('admin.subscriptions.pleaseSelectUser'))
    return
  }
  if (!groupId.value) {
    appStore.showError(t('admin.subscriptions.pleaseSelectGroup'))
    return
  }
  if (!validityDays.value || validityDays.value < 1) {
    appStore.showError(t('admin.subscriptions.validityDaysRequired'))
    return
  }

  submitting.value = true
  try {
    await adminSubscriptionsAPI.assign({
      user_id: selectedUser.value.id,
      group_id: groupId.value,
      validity_days: validityDays.value
    })
    appStore.showSuccess(t('admin.subscriptions.subscriptionAssigned'))
    resetForm()
    emit('assigned')
    emit('close')
  } catch (error: any) {
    appStore.showError(error.response?.data?.detail || t('admin.subscriptions.failedToAssign'))
    console.error('Error assigning subscription:', error)
  } finally {
    submitting.value = false
  }
}
</script>
