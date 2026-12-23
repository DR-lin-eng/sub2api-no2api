<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'

// Use the rendered Markdown as the only index. It stays readable without JS,
// and VitePress has already applied the configured base to each tutorial link.
type Topic = { title: string; href: string; text: string; paths: string[] }
const root = ref<HTMLElement>()
const topics = ref<Topic[]>([])
const query = ref('')
onMounted(() => {
  const article = root.value?.closest('.vp-doc')
  if (!article) return
  topics.value = Array.from(article.querySelectorAll('tbody tr')).flatMap(row => {
    const a = row.querySelector('a')
    if (!a) return []
    return [{
      href: a.getAttribute('href') || '',
      title: a.textContent || '',
      text: Array.from(row.querySelectorAll('td'), td => td.textContent).join(' ').toLowerCase(),
      paths: Array.from(row.querySelectorAll('code'), code => code.textContent?.toLowerCase() || '')
    }]
  })
})

const needle = computed(() => {
  const path = query.value.trim().toLowerCase().split(/[?#]/)[0]
  return path === '/' ? path : path.replace(/\/+$/, '')
})
const results = computed(() => {
  const q = needle.value
  if (!q) return []
  if (!q.startsWith('/')) return topics.value.filter(item => q.split(/\s+/).every(word => item.text.includes(word)))
  const segments = q.split('/')
  const exact = topics.value.filter(item => item.paths.includes(q))
  if (exact.length) return exact
  return topics.value.filter(item => item.paths.some(path => {
    const pattern = path.split('/')
    return path.startsWith(q) || (segments.length === pattern.length &&
      pattern.every((part, index) => part.startsWith(':') || part === segments[index]))
  }))
})
</script>

<template>
  <div ref="root" class="finder" role="search" aria-label="查找控制台教程">
    <label for="topic-search">查找菜单或路径</label>
    <input id="topic-search" v-model="query" type="search" autocomplete="off" spellcheck="false"
           maxlength="120" placeholder="试试「图床」或 /admin/ops" @keydown.esc="query = ''" />
    <div v-if="needle" aria-live="polite">
      <span v-if="!results.length">没有匹配的菜单。可用顶部搜索查找正文和 API。</span>
      <span v-else>找到 {{ results.length }} 项</span>
    </div>
    <ul v-if="results.length">
      <li v-for="item in results" :key="item.title"><a :href="item.href">{{ item.title }}</a></li>
    </ul>
  </div>
</template>

<style scoped>
.finder { padding: 14px 18px; margin-top: 22px; border-radius: 12px; background: var(--vp-c-bg-soft) }
.finder label { font-weight: 600; font-size: 14px }
.finder input {
  display: block; width: 100%; padding: 7px 12px; margin: 6px 0; font-size: 16px;
  border: 1px solid var(--vp-c-divider); border-radius: 6px; background: var(--vp-c-bg);
}
.finder input:focus { outline: 2px solid var(--vp-c-brand-1) }
.finder span { font-size: 14px; color: var(--vp-c-text-2) }
.finder ul { margin: 6px 0; max-height: 45vh; overflow: auto }
</style>
