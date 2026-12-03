<template>
  <Teleport to="body">
    <Transition name="inspector-drawer">
      <div
        v-if="show && account"
        data-test="account-inspector-drawer"
        class="fixed inset-0 z-40 flex justify-end bg-slate-900/35 backdrop-blur-[1px]"
        role="dialog"
        aria-modal="true"
        :aria-labelledby="drawerTitleId"
        @click.self="$emit('close')"
      >
        <aside
          ref="panelRef"
          tabindex="-1"
          class="flex h-full w-full max-w-[520px] flex-col border-l border-gray-200 bg-gray-50 shadow-2xl outline-none dark:border-dark-700 dark:bg-dark-900"
          @click.stop
        >
          <!-- Header -->
          <header class="flex-shrink-0 border-b border-gray-200 bg-white px-5 py-4 dark:border-dark-700 dark:bg-dark-800">
            <div class="flex items-start justify-between gap-3">
              <div class="min-w-0 flex-1">
                <div class="flex items-center gap-2">
                  <h3 :id="drawerTitleId" class="truncate text-base font-semibold text-gray-900 dark:text-white">
                    {{ account.name }}
                  </h3>
                  <span class="flex-shrink-0 rounded bg-gray-100 px-1.5 py-0.5 font-mono text-[11px] text-gray-500 dark:bg-dark-700 dark:text-dark-300">
                    #{{ account.id }}
                  </span>
                </div>
                <p
                  v-if="presentation.accountDisplayEmail(account)"
                  class="mt-0.5 truncate text-xs text-gray-500 dark:text-dark-400"
                >
                  {{ presentation.accountDisplayEmail(account) }}
                </p>
                <div class="mt-2 flex flex-wrap items-center gap-2">
                  <PlatformTypeBadge
                    :platform="account.platform"
                    :type="account.type"
                    :auth-mode="presentation.getOpenAIAuthMode(account)"
                    :plan-type="presentation.getAccountPlanType(account)"
                    :privacy-mode="inspectorPrivacyMode"
                    :subscription-expires-at="inspectorSubscriptionExpiresAt"
                  />
                  <span
                    v-if="presentation.getAntigravityTierLabel(account)"
                    :class="['inline-block rounded px-1.5 py-0.5 text-[10px] font-medium', presentation.getAntigravityTierClass(account)]"
                  >
                    {{ presentation.getAntigravityTierLabel(account) }}
                  </span>
                  <AccountStatusIndicator
                    :account="account"
                    @show-temp-unsched="rowActions.handleShowTempUnsched"
                  />
                </div>
              </div>

              <div class="flex flex-shrink-0 items-center gap-2">
                <button
                  type="button"
                  data-test="inspector-toggle-schedulable"
                  :disabled="rowActions.togglingSchedulable.value === account.id"
                  class="relative inline-flex h-5 w-9 flex-shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors duration-200 ease-in-out focus:outline-none focus:ring-2 focus:ring-primary-500 disabled:cursor-not-allowed disabled:opacity-50"
                  :class="[account.schedulable ? 'bg-primary-500 hover:bg-primary-600' : 'bg-gray-200 hover:bg-gray-300 dark:bg-dark-600']"
                  :title="account.schedulable ? t('admin.accounts.schedulableEnabled') : t('admin.accounts.schedulableDisabled')"
                  @click="rowActions.handleToggleSchedulable(account)"
                >
                  <span
                    class="pointer-events-none inline-block h-4 w-4 transform rounded-full bg-white shadow transition duration-200"
                    :class="[account.schedulable ? 'translate-x-4' : 'translate-x-0']"
                  />
                </button>
                <button
                  type="button"
                  data-test="inspector-close"
                  :aria-label="t('common.close')"
                  class="rounded-lg p-1.5 text-gray-400 transition-colors hover:bg-gray-100 hover:text-gray-700 dark:hover:bg-dark-700 dark:hover:text-gray-200"
                  @click="$emit('close')"
                >
                  <Icon name="x" size="md" />
                </button>
              </div>
            </div>

            <!-- Quick Actions -->
            <div class="mt-3.5 flex flex-wrap items-center gap-1.5 border-t border-gray-100 pt-3 dark:border-dark-700">
              <button
                type="button"
                data-test="inspector-action-edit"
                class="btn btn-primary btn-sm"
                @click="$emit('edit', account)"
              >
                <Icon name="edit" size="xs" />
                <span>{{ t('common.edit') }}</span>
              </button>
              <button
                type="button"
                data-test="inspector-action-test"
                class="btn btn-secondary btn-sm"
                @click="$emit('test', account)"
              >
                <Icon name="play" size="xs" />
                <span>{{ t('admin.accounts.testConnection') }}</span>
              </button>
              <button
                v-if="account.type === 'oauth' || account.type === 'setup-token'"
                type="button"
                data-test="inspector-action-refresh"
                class="btn btn-secondary btn-sm"
                @click="$emit('refresh-token', account)"
              >
                <Icon name="refresh" size="xs" />
                <span>{{ t('admin.accounts.refreshToken') }}</span>
              </button>
              <button
                type="button"
                data-test="inspector-action-stats"
                class="btn btn-secondary btn-sm"
                @click="$emit('stats', account)"
              >
                <Icon name="chart" size="xs" />
                <span>{{ t('admin.accounts.viewStats') }}</span>
              </button>
              <button
                v-if="canRecoverState"
                type="button"
                data-test="inspector-action-recover"
                class="btn btn-secondary btn-sm text-amber-700 dark:text-amber-300"
                @click="$emit('recover-state', account)"
              >
                <span>{{ t('admin.accounts.recoverState') }}</span>
              </button>
              <button
                type="button"
                data-test="inspector-action-delete"
                class="btn btn-secondary btn-sm text-rose-600 hover:bg-rose-50 dark:text-rose-400 dark:hover:bg-rose-900/20"
                @click="$emit('delete', account)"
              >
                <Icon name="trash" size="xs" />
                <span>{{ t('common.delete') }}</span>
              </button>
            </div>
          </header>

          <!-- Scrollable Diagnostics Body -->
          <div class="flex-1 overflow-y-auto p-4">
            <AccountInspectorSections
              :account="account"
              :presentation="presentation"
              :upstream="upstream"
              :row-actions="rowActions"
            />
          </div>
        </aside>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import PlatformTypeBadge from '@/common/widgets/icons/PlatformTypeBadge.vue'
import AccountStatusIndicator from './AccountStatusIndicator.vue'
import AccountInspectorSections from './AccountInspectorSections.vue'
import type { Account } from '@/types'
import type { AccountTableViewContext } from '@/features/admin-accounts/presentation/accountTableViewContext'

const props = defineProps<{
  show: boolean
  account: Account | null
  presentation: AccountTableViewContext['presentation']
  upstream: AccountTableViewContext['upstream']
  rowActions: AccountTableViewContext['rowActions']
  isBlockedByModal?: boolean
}>()

const emit = defineEmits<{
  close: []
  edit: [account: Account]
  test: [account: Account]
  'refresh-token': [account: Account]
  stats: [account: Account]
  'recover-state': [account: Account]
  delete: [account: Account]
}>()

const { t } = useI18n()
const drawerTitleId = useId()
const panelRef = ref<HTMLElement | null>(null)
let previousActiveElement: HTMLElement | null = null

const inspectorPrivacyMode = computed<string | undefined>(() => {
  const value = props.account?.extra?.privacy_mode ?? props.account?.parent_privacy_mode
  return typeof value === 'string' && value ? value : undefined
})

const inspectorSubscriptionExpiresAt = computed<string | undefined>(() => {
  const value = props.account?.credentials?.subscription_expires_at ?? props.account?.parent_subscription_expires_at
  return typeof value === 'string' && value ? value : undefined
})

const canRecoverState = computed(() => {
  const acc = props.account
  if (!acc) return false
  return Boolean(
    acc.status === 'error' ||
    acc.rate_limit_reset_at ||
    acc.overload_until ||
    acc.temp_unschedulable_until
  )
})

const handleKeydown = (event: KeyboardEvent) => {
  if (event.key !== 'Escape') return
  if (!props.show || !props.account) return
  if (props.isBlockedByModal) return
  emit('close')
}

watch(
  () => props.show && Boolean(props.account),
  async (open, wasOpen) => {
    if (open && !wasOpen) {
      previousActiveElement = document.activeElement as HTMLElement | null
      await nextTick()
      panelRef.value?.focus({ preventScroll: true })
    } else if (!open && wasOpen) {
      if (previousActiveElement && typeof previousActiveElement.focus === 'function') {
        previousActiveElement.focus()
      }
      previousActiveElement = null
    }
  },
  { immediate: true }
)

onMounted(() => {
  document.addEventListener('keydown', handleKeydown)
})

onUnmounted(() => {
  document.removeEventListener('keydown', handleKeydown)
})
</script>

<style scoped>
.inspector-drawer-enter-active,
.inspector-drawer-leave-active {
  transition: opacity 180ms ease;
}
.inspector-drawer-enter-active aside,
.inspector-drawer-leave-active aside {
  transition: transform 200ms cubic-bezier(0.16, 1, 0.3, 1);
}
.inspector-drawer-enter-from,
.inspector-drawer-leave-to {
  opacity: 0;
}
.inspector-drawer-enter-from aside,
.inspector-drawer-leave-to aside {
  transform: translateX(100%);
}
</style>
