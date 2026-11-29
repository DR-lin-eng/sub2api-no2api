<template>
<div class="space-y-6">
  <SettingsImageSchedulingFields />
  <SettingsClaudeCodeCard />
  <SettingsCodexHardeningCard />
  <SettingsAccountProbesCards />
  <SettingsGatewaySchedulingCard />
</div>
</template>

<script setup lang="ts">
import SettingsImageSchedulingFields from './SettingsImageSchedulingFields.vue'
import SettingsClaudeCodeCard from './gateway-scheduling/SettingsClaudeCodeCard.vue'
import SettingsCodexHardeningCard from './gateway-scheduling/SettingsCodexHardeningCard.vue'
import SettingsAccountProbesCards from './gateway-scheduling/SettingsAccountProbesCards.vue'
import SettingsGatewaySchedulingCard from './gateway-scheduling/SettingsGatewaySchedulingCard.vue'
</script>
