<script setup lang="ts">
import { withBase } from 'vitepress'

const vendors = [
  ['OpenAI', 'openai', 'openai', '#11926b'],
  ['Anthropic', 'anthropic', 'anthropic', '#cf6235'],
  ['Gemini', 'gemini', 'google#gemini', '#407cef'],
  ['Antigravity', 'antigravity', 'google#antigravity', '#9651d2'],
  ['Grok', 'grok', 'grok#grok', 'currentColor'],
  ['DeepSeek', 'deepseek', 'domestic#deepseek', '#4176e9'],
  ['Kimi', 'kimi', 'domestic#kimi', '#d94288'],
  ['智谱 GLM', 'zhipu', 'domestic#zhipu', '#5355ee'],
  ['MiniMax', 'minimax', 'domestic#minimax', '#ed4c6b'],
  ['Ollama Cloud', 'ollama', 'grok#ollama', 'currentColor'],
  ['OpenCode', 'opencode_go', 'aggregators#opencode', '#c57412'],
  ['Command Code', 'command_code', 'aggregators#command', 'currentColor'],
  ['Cline', 'cline', 'aggregators#cline', '#1679ae'],
  ['TypeSafe / Jev', 'typesafe', 'typesafe', '#3176dd'],
  ['多模态', 'multimodal', 'media', '#af48b3']
]
</script>

<template>
  <nav class="vendors" aria-label="按厂商查找接入教程">
    <a v-for="[label, id, route, color] in vendors" :key="id" :href="withBase('/admin/providers/' + route)">
      <svg aria-hidden="true" width="21" height="21" :style="{ color }">
        <use :href="withBase('/providers.svg#' + id)" />
      </svg>
      {{ label }}
    </a>
  </nav>
</template>

<style scoped>
.vendors {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(190px, 100%), 1fr));
  gap: 10px;
}
.vendors a {
  display: flex;
  gap: 11px;
  align-items: center;
  border: 1px solid var(--vp-c-divider);
  border-radius: 9px;
  padding: 13px 16px;
  color: var(--vp-c-text-1);
  text-decoration: none;
  font-weight: 550;
  font-size: 15px;
}
.vendors a:hover, .vendors a:focus-visible { background: var(--vp-c-brand-soft); border-color: var(--vp-c-brand-1) }
.vendors svg { flex: none }
@media (max-width: 520px) {
  .vendors { grid-template-columns: repeat(2,minmax(0,1fr)) }
  .vendors a { padding: 10px; gap: 7px; font-size: 13px; line-height: 1.4 }
}
</style>
