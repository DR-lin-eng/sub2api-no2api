<template>
  <GrokMediaEligibilityCard
    v-if="account.type === 'oauth'"
    :account-id="account.id"
    @updated="handleMediaEligibilityUpdated"
  />
  <GrokModelDiagnosticsPanel :account-id="account.id" />
</template>

<script setup lang="ts">
import type { Account } from '@/types'
import type { GrokMediaEligibilityMode } from '@/features/admin-accounts/data/datasources/grokDatasource'
import GrokMediaEligibilityCard from './GrokMediaEligibilityCard.vue'
import GrokModelDiagnosticsPanel from './GrokModelDiagnosticsPanel.vue'

const props = defineProps<{ account: Account }>()
const emit = defineEmits<{ updated: [account: Account] }>()

// Keep the parent's account.extra in sync so a later full save does not
// resubmit a stale override.
function handleMediaEligibilityUpdated(mode: GrokMediaEligibilityMode) {
  const extra = { ...(props.account.extra || {}) } as Record<string, unknown>
  if (mode === 'auto') delete extra.grok_media_eligible
  else extra.grok_media_eligible = mode === 'enabled'
  emit('updated', { ...props.account, extra })
}
</script>
