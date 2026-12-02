<template>
  <div class="space-y-6">
    <!-- Codex OAuth A/B Simulation Settings -->
    <SettingsCodexSimulationCard />

    <!-- Global Temporary Unschedulable Settings -->
    <SettingsGlobalTempUnschedulableCard />

    <!-- Overload Cooldown (529) Settings -->
    <SettingsOverloadCooldownCard />

    <!-- Rate Limit Cooldown (429) Settings -->
    <SettingsRateLimit429CooldownCard />

    <!-- OAuth 401 Cleanup Settings -->
    <SettingsOAuth401CleanupCard />

    <!-- Stream Timeout Settings -->
    <SettingsStreamTimeoutCard />

    <!-- Request Rectifier Settings -->
    <SettingsRequestRectifierCard />

    <!-- Beta Policy Settings -->
    <SettingsBetaPolicyCard />

    <!-- OpenAI Fast/Flex Policy Settings -->
    <SettingsOpenAIFastPolicyCard />

    <!-- OpenAI OAuth Image Generation Cooldown Settings -->
    <SettingsOpenAIImagesCooldownCard />
  </div>
</template>

<script setup lang="ts">
import SettingsCodexSimulationCard from './gateway-resilience/SettingsCodexSimulationCard.vue'
import SettingsGlobalTempUnschedulableCard from './gateway-resilience/SettingsGlobalTempUnschedulableCard.vue'
import SettingsOverloadCooldownCard from './gateway-resilience/SettingsOverloadCooldownCard.vue'
import SettingsRateLimit429CooldownCard from './gateway-resilience/SettingsRateLimit429CooldownCard.vue'
import SettingsOAuth401CleanupCard from './gateway-resilience/SettingsOAuth401CleanupCard.vue'
import SettingsStreamTimeoutCard from './gateway-resilience/SettingsStreamTimeoutCard.vue'
import SettingsRequestRectifierCard from './gateway-resilience/SettingsRequestRectifierCard.vue'
import SettingsBetaPolicyCard from './gateway-resilience/SettingsBetaPolicyCard.vue'
import SettingsOpenAIFastPolicyCard from './gateway-resilience/SettingsOpenAIFastPolicyCard.vue'
import SettingsOpenAIImagesCooldownCard from './gateway-resilience/SettingsOpenAIImagesCooldownCard.vue'
</script>
