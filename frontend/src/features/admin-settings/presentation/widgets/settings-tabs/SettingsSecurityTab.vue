<template>
  <div class="space-y-6">
    <SettingsSecurityApiKeysPanel v-if="authStore.isAdmin" />
    <SettingsSecurityAccessPanel />
    <div data-settings-panel="identity-providers">
      <SettingsSecurityIdentityProvidersPanel />
    </div>
    <div v-if="authStore.isAdmin" data-settings-section="security-oauth2-provider">
      <SettingsOAuth2ProviderPanel />
    </div>
  </div>
</template>

<script setup lang="ts">
import SettingsSecurityApiKeysPanel from './SettingsSecurityApiKeysPanel.vue'
import SettingsSecurityAccessPanel from './SettingsSecurityAccessPanel.vue'
import SettingsSecurityIdentityProvidersPanel from './SettingsSecurityIdentityProvidersPanel.vue'
import SettingsOAuth2ProviderPanel from './SettingsOAuth2ProviderPanel.vue'
import { useAuthStore } from '@/features/auth'

const authStore = useAuthStore()
</script>
