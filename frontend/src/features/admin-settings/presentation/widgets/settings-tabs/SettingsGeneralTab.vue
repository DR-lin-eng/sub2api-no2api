<template>
<div class="space-y-6">
  <SettingsSiteCard />
  <SettingsFrontendAssetsCard v-if="auth.isAdmin" />
  <SettingsCustomMenuCard />
</div>
</template>

<script setup lang="ts">
import { useAuthStore } from '@/features/auth'
import SettingsFrontendAssetsCard from './general/SettingsFrontendAssetsCard.vue'
import SettingsSiteCard from './general/SettingsSiteCard.vue'
import SettingsCustomMenuCard from './general/SettingsCustomMenuCard.vue'
const auth = useAuthStore()
</script>
