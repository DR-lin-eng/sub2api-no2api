<template>
<div class="space-y-6">
  <SettingsRegistrationCard />
  <SettingsApiKeyAclCard />
  <div v-if="panelRateLimitSettingsMounted" data-settings-section="security-panel-rate-limit">
    <PanelRateLimitSettingsCard />
  </div>
  <SettingsHumanVerificationCard />
</div>
</template>

<script setup lang="ts">
import PanelRateLimitSettingsCard from '@/features/admin-settings/presentation/widgets/PanelRateLimitSettingsCard.vue'
import SettingsRegistrationCard from './security-access/SettingsRegistrationCard.vue'
import SettingsApiKeyAclCard from './security-access/SettingsApiKeyAclCard.vue'
import SettingsHumanVerificationCard from './security-access/SettingsHumanVerificationCard.vue'
import { useSettingsPageContext } from '@/features/admin-settings/presentation/composables/settingsPageContext'

const { panelRateLimitSettingsMounted } = useSettingsPageContext()
</script>
