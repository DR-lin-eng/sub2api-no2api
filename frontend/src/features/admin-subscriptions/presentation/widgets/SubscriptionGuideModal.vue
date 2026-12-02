<template>
  <BaseDialog
    :show="show"
    :title="t('admin.subscriptions.guide.title')"
    width="wide"
    @close="emit('close')"
  >
    <p class="mb-5 text-sm text-gray-500 dark:text-gray-400">
      {{ t('admin.subscriptions.guide.subtitle') }}
    </p>

    <!-- Step 1 -->
    <div class="mb-5">
      <h3 class="mb-2 flex items-center gap-2 text-sm font-semibold text-gray-900 dark:text-white">
        <span
          class="flex h-6 w-6 items-center justify-center rounded-full bg-primary-100 text-xs font-bold text-primary-700 dark:bg-primary-900/40 dark:text-primary-300"
        >
          1
        </span>
        {{ t('admin.subscriptions.guide.step1.title') }}
      </h3>
      <ol class="ml-8 list-decimal space-y-1 text-sm text-gray-600 dark:text-gray-300">
        <li>{{ t('admin.subscriptions.guide.step1.line1') }}</li>
        <li>{{ t('admin.subscriptions.guide.step1.line2') }}</li>
        <li>{{ t('admin.subscriptions.guide.step1.line3') }}</li>
      </ol>
      <div class="ml-8 mt-2">
        <router-link
          to="/admin/groups"
          class="inline-flex items-center gap-1 text-sm font-medium text-primary-600 hover:text-primary-700 dark:text-primary-400 dark:hover:text-primary-300"
          @click="emit('close')"
        >
          {{ t('admin.subscriptions.guide.step1.link') }}
          <Icon name="arrowRight" size="xs" />
        </router-link>
      </div>
    </div>

    <!-- Step 2 -->
    <div class="mb-5">
      <h3 class="mb-2 flex items-center gap-2 text-sm font-semibold text-gray-900 dark:text-white">
        <span
          class="flex h-6 w-6 items-center justify-center rounded-full bg-primary-100 text-xs font-bold text-primary-700 dark:bg-primary-900/40 dark:text-primary-300"
        >
          2
        </span>
        {{ t('admin.subscriptions.guide.step2.title') }}
      </h3>
      <ol class="ml-8 list-decimal space-y-1 text-sm text-gray-600 dark:text-gray-300">
        <li>{{ t('admin.subscriptions.guide.step2.line1') }}</li>
        <li>{{ t('admin.subscriptions.guide.step2.line2') }}</li>
        <li>{{ t('admin.subscriptions.guide.step2.line3') }}</li>
      </ol>
    </div>

    <!-- Step 3 -->
    <div class="mb-5">
      <h3 class="mb-2 flex items-center gap-2 text-sm font-semibold text-gray-900 dark:text-white">
        <span
          class="flex h-6 w-6 items-center justify-center rounded-full bg-primary-100 text-xs font-bold text-primary-700 dark:bg-primary-900/40 dark:text-primary-300"
        >
          3
        </span>
        {{ t('admin.subscriptions.guide.step3.title') }}
      </h3>
      <div class="ml-8 overflow-hidden rounded-lg border border-gray-200 dark:border-dark-600">
        <table class="w-full text-sm">
          <tbody>
            <tr
              v-for="(row, i) in guideActionRows"
              :key="i"
              class="border-b border-gray-100 last:border-0 dark:border-dark-700"
            >
              <td
                class="whitespace-nowrap bg-gray-50 px-3 py-2 font-medium text-gray-700 dark:bg-dark-700 dark:text-gray-300"
              >
                {{ row.action }}
              </td>
              <td class="px-3 py-2 text-gray-600 dark:text-gray-400">{{ row.desc }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- Tip -->
    <div class="rounded-lg bg-blue-50 p-3 text-xs text-blue-700 dark:bg-blue-900/20 dark:text-blue-300">
      {{ t('admin.subscriptions.guide.tip') }}
    </div>

    <template #footer>
      <div class="flex justify-end">
        <button type="button" class="btn btn-primary btn-sm" @click="emit('close')">
          {{ t('common.close') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/common/widgets/feedback/BaseDialog.vue'
import Icon from '@/common/widgets/icons/Icon.vue'

interface Props {
  show: boolean
}

interface Emits {
  (e: 'close'): void
}

defineProps<Props>()
const emit = defineEmits<Emits>()

const { t } = useI18n()

const guideActionRows = computed(() => [
  {
    action: t('admin.subscriptions.guide.actions.adjust'),
    desc: t('admin.subscriptions.guide.actions.adjustDesc')
  },
  {
    action: t('admin.subscriptions.guide.actions.resetQuota'),
    desc: t('admin.subscriptions.guide.actions.resetQuotaDesc')
  },
  {
    action: t('admin.subscriptions.guide.actions.revoke'),
    desc: t('admin.subscriptions.guide.actions.revokeDesc')
  }
])
</script>
