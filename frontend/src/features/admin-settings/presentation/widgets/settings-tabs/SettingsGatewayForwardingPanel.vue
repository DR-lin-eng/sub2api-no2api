<template>
<div class="space-y-6">
  <SettingsGatewayForwardingCard />
  <SettingsWebSearchEmulationCard />
  <SettingsUsageRecordsCard />
</div>
</template>

<script setup lang="ts">
import SettingsGatewayForwardingCard from './gateway-forwarding/SettingsGatewayForwardingCard.vue'
import SettingsWebSearchEmulationCard from './gateway-forwarding/SettingsWebSearchEmulationCard.vue'
import SettingsUsageRecordsCard from './gateway-forwarding/SettingsUsageRecordsCard.vue'
</script>
