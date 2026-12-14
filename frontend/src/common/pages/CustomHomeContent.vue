<template>
  <div class="min-h-screen">
    <iframe
      v-if="homeContentUrl"
      data-testid="custom-home-frame"
      :src="homeContentUrl"
      :title="t('home.customContentFrameTitle')"
      class="h-screen w-full border-0"
      allowfullscreen
      referrerpolicy="no-referrer"
      :sandbox="homeContentIframeSandbox"
    ></iframe>
    <div v-else data-testid="sanitized-home-content" v-html="sanitizedHomeContent"></div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  resolveHomeContentIframeSandbox,
  resolveHomeContentUrl,
  sanitizeHomeContentHtml,
} from '@/core/utils/homeContent'

const props = defineProps<{ content: string }>()
const { t } = useI18n()
const homeContentUrl = computed(() => resolveHomeContentUrl(props.content))
const homeContentIframeSandbox = computed(() => resolveHomeContentIframeSandbox(homeContentUrl.value))
const sanitizedHomeContent = computed(() => sanitizeHomeContentHtml(props.content))
</script>
