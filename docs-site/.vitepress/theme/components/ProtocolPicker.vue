<script setup lang="ts">
import { computed, ref } from 'vue'
import { withBase } from 'vitepress'

const choices = [
  { name: 'Chat', path: '/v1/chat/completions', header: 'Authorization: Bearer', input: 'messages[]',
    output: 'choices[0].message.content', end: 'data: [DONE]', link: '/api/chat-completions' },
  { name: 'Responses', path: '/v1/responses', header: 'Authorization: Bearer', input: 'input',
    output: 'output[] 中的 output_text', end: 'response.completed', link: '/api/responses' },
  { name: 'Messages', path: '/v1/messages', header: 'x-api-key', input: 'messages[] 和 max_tokens',
    output: 'content[] 中的文本块', end: 'message_stop', link: '/api/messages' },
  { name: 'Gemini', path: '/v1beta/models/{model}:generateContent', header: 'x-goog-api-key', input: 'contents[].parts[]',
    output: 'candidates[].content.parts[]', end: '检查 finishReason 与错误后结束', link: '/api/gemini' }
]
const selected = ref(0)
const stream = ref(false)
const choice = computed(() => choices[selected.value])
const gemini = computed(() => choice.value.name === 'Gemini')
const path = computed(() => stream.value && gemini.value
  ? '/v1beta/models/{model}:streamGenerateContent?alt=sse'
  : choice.value.path)
</script>

<template>
  <section class="picker" aria-label="文本协议对照">
    <div class="controls" role="group" aria-label="选择文本协议">
      <button v-for="(item, i) in choices" :key="item.name" type="button"
              :aria-pressed="selected === i" @click="selected = i">{{ item.name }}</button>
      <label><input v-model="stream" type="checkbox" /> 流式 SSE</label>
    </div>
    <div aria-live="polite">
      <div class="path"><strong>POST</strong> <code>{{ path }}</code></div>
      <dl>
        <dt>常用认证头</dt><dd>{{ choice.header }}</dd>
        <dt>请求参数</dt><dd>{{ choice.input }}{{ stream && !gemini ? '，stream = true' : '' }}</dd>
        <dt>{{ stream ? '成功结束' : '读取结果' }}</dt><dd>{{ stream ? choice.end : choice.output }}</dd>
      </dl>
      <a :href="withBase(choice.link)">查看 {{ choice.name }} 请求示例 →</a>
    </div>
  </section>
</template>

<style scoped>
.picker { padding: 16px; background: var(--vp-c-bg-soft); border-radius: 12px; margin: 20px 0; font-size: 14px }
.controls { display: flex; align-items: center; flex-wrap: wrap; gap: 6px }
button { background: var(--vp-c-bg); border-radius: 6px; padding: 6px 10px; font-weight: 550 }
button[aria-pressed=true] { color: white; background: var(--vp-c-brand-3) }
label { cursor: pointer; display: flex; align-items: center; gap: 6px; padding: 6px; margin-left: auto }
input { accent-color: var(--vp-c-brand-3); width: 16px; height: 16px; appearance: auto }
.path { margin: 18px 0 12px; display: flex; align-items: baseline; gap: 12px }
.path strong { color: var(--vp-c-brand-1) }
.path code { overflow-wrap: anywhere; font-size: 14px; background: none; padding: 0; color: var(--vp-c-text-1) }
dl { display: grid; grid-template-columns: auto minmax(0,1fr); gap: 5px 18px; margin: 12px 0; line-height: 1.6 }
dt { color: var(--vp-c-text-2) }
dd { overflow-wrap: anywhere; margin: 0 }
@media (max-width: 550px) {
  .controls { display: grid; grid-template-columns: 1fr 1fr }
  label { margin-left: 0; grid-column: span 2 }
}
</style>
