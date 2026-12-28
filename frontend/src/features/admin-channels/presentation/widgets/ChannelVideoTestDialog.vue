<template>
  <BaseDialog :show="show" :title="t('admin.accounts.videoGeneration.title') + ' · ' + channel.name" width="wide" @close="$emit('close')">
    <div class="space-y-4">
      <p class="text-xs leading-5 text-gray-500">{{ t('admin.accounts.videoGeneration.channelHint') }}</p>
      <div class="grid min-w-0 gap-3 sm:grid-cols-2">
        <label>
          <span class="input-label">{{ t('admin.accounts.videoGeneration.group') }}</span>
          <select v-model.number="groupId" class="input w-full" data-testid="channel-video-test-group" @change="loadAccounts">
            <option v-for="id in videoGroups" :key="id" :value="id">{{ groupNames[id] || '#' + id }}</option>
          </select>
        </label>
        <label class="min-w-0">
          <span class="input-label">{{ t('admin.accounts.videoGeneration.account') }}</span>
          <select v-model.number="accountId" :disabled="loading" class="input w-full" data-testid="channel-video-test-account">
            <option :value="0">{{ t('admin.accounts.videoGeneration.chooseAccount') }}</option>
            <option v-for="item in accounts" :key="item.id" :value="item.id">{{ item.name }}</option>
          </select>
        </label>
      </div>
      <p v-if="loading" class="text-xs text-gray-500">{{ t('common.loading') }}</p>
      <p v-if="error" class="text-sm text-red-600" role="alert">{{ error }}</p>
      <p v-else-if="!loading && !accounts.length" class="text-xs text-gray-500">{{ t('admin.accounts.videoGeneration.noAccounts') }}</p>
      <AccountVideoTestPanel v-if="show && accountId" :key="accountId + ':' + groupId" :account-id="accountId" :group-id="groupId" :group-locked="true" :channel-id="channel.id" />
    </div>
    <template #footer><button type="button" class="btn btn-secondary" @click="$emit('close')">{{ t('common.close') }}</button></template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/common/widgets/feedback/BaseDialog.vue'
import AccountVideoTestPanel from '@/features/admin-accounts/accountVideoTest'
import { list } from '@/features/admin-accounts/data/datasources/adminAccountQueries'
import { getAll } from '@/features/admin-groups/data/datasources/adminGroupQueries'
import { extractApiErrorMessage } from '@/core/utils/apiError'
import type { Channel } from '../../data/datasources/adminChannelsDatasource'
import type { Account } from '@/types'
const props = defineProps<{ channel: Channel; show: boolean }>()
defineEmits<{ close: [] }>()
const { t } = useI18n()
const videoGroups = ref<number[]>([])
const groupId = ref(0)
const accountId = ref(0)
const accounts = ref<Account[]>([])
const groupNames = ref<Record<number, string>>({})
const loading = ref(true)
const error = ref('')
let sequence = 0
let controller: AbortController | undefined
let alive = true
async function loadAccounts() {
  const current = ++sequence
  controller?.abort()
  controller = new AbortController()
  accountId.value = 0
  accounts.value = []
  if (!groupId.value) { loading.value = false; return }
  loading.value = true
  error.value = ''
  try {
    const found: Account[] = []
    for (let page = 1; ; page++) {
      const result = await list(page, 100, {
        group: String(groupId.value), platform: 'multimodal', type: 'apikey', lite: 'true',
        include_scheduler_score: 'false', include_hourly_usage: 'false',
      }, { signal: controller.signal })
      if (!alive || current !== sequence) return
      found.push(...result.items.filter(item => item.platform === 'multimodal' && item.type === 'apikey'))
      if (!result.items.length || !result.pages || page >= result.pages) break
    }
    accounts.value = found
  } catch (e) { if (alive && current === sequence) error.value = extractApiErrorMessage(e) }
  finally { if (alive && current === sequence) loading.value = false }
}
onMounted(async () => {
  try {
    const groups = await getAll()
    if (!alive) return
    const supported = groups.filter(g => props.channel.group_ids.includes(g.id) &&
      (g.platform === 'multimodal' || g.platform === 'composite'))
    groupNames.value = Object.fromEntries(supported.map(g => [g.id, g.name]))
    videoGroups.value = supported.map(g => g.id)
    groupId.value = videoGroups.value[0] ?? 0
    await loadAccounts()
  } catch (e) {
    if (alive) { loading.value = false; error.value = extractApiErrorMessage(e) }
  }
})
onBeforeUnmount(() => { alive = false; ++sequence; controller?.abort() })
</script>
