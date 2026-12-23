<script setup lang="ts">
import { withBase } from 'vitepress'

const shortcuts = [
  {
    title: '创建密钥', hint: '设置分组与限额', link: '/guide/keys',
    icon: 'M14 12a5.5 5.5 0 1 0-2-2L3 19v3h4v-3h3v-3zM17 7h.01'
  },
  {
    title: '图生视频', hint: '获取素材直链', link: '/guide/studio#links',
    icon: 'M5 4h14a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2zM10 8.5l5.5 3.5-5.5 3.5z'
  },
  {
    title: 'Docker 部署', hint: '安装与升级网关', link: '/admin/deploy',
    icon: 'M4 4h16a1 1 0 0 1 1 1v4a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V5a1 1 0 0 1 1-1zM4 14h16a1 1 0 0 1 1 1v4a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1v-4a1 1 0 0 1 1-1zM7 7h1M7 17h1'
  },
  {
    title: '厂商接入', hint: '配置上游账号', link: '/admin/providers/',
    icon: 'm12 3 10 5-10 5L2 8zM2 12l10 5 10-5M2 16l10 5 10-5'
  }
]
</script>

<template>
  <main class="handbook">
    <div class="intro">
      <div>
        <h1>Sub2API <span>文档中心</span></h1>
        <p>调用 AI 模型，或搭建自己的 API 网关。</p>
        <div class="start">
          <a :href="withBase('/guide/quickstart')">
            快速开始
            <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 12h16m-7-7 7 7-7 7" /></svg>
          </a>
          <a :href="withBase('/guide/directory')">按功能查找</a>
        </div>
      </div>
      <img :src="withBase('/gateway.svg')" alt="" width="500" height="300" />
    </div>

    <nav class="shortcuts" aria-label="常用教程">
      <a v-for="item in shortcuts" :key="item.link" :href="withBase(item.link)">
        <svg viewBox="0 0 24 24" aria-hidden="true"><path :d="item.icon" /></svg>
        <span>{{ item.title }}<small>{{ item.hint }}</small></span>
      </a>
    </nav>
  </main>
</template>

<style scoped>
.handbook {
  width: min(1120px, 100% - 96px);
  margin: 0 auto 48px;
  color: var(--vp-c-text-1);
}
.intro {
  display: grid;
  grid-template-columns: 1.1fr 1fr;
  align-items: center;
  padding-block: clamp(32px, 8vh, 96px);
}
h1 {
  font-weight: 750;
  font-size: clamp(34px, 4.4vw, 56px);
  line-height: 1.2;
  letter-spacing: -.025em;
}
h1 span { color: var(--vp-c-brand-1) }
.intro p { margin: 18px 0 28px; font-size: 18px; line-height: 1.6; color: var(--vp-c-text-2) }
.intro img { width: 100%; height: auto }
svg {
  flex: none;
  fill: none;
  stroke: currentColor;
  stroke-linecap: round;
  stroke-linejoin: round;
  stroke-width: 1.8;
}
.start { display: flex; gap: 12px }
a { display: flex; align-items: center; border-radius: 10px; font-weight: 600 }
a:focus-visible { outline: 2px solid var(--vp-c-brand-1); outline-offset: 4px }
.start a {
  justify-content: center;
  gap: 12px;
  padding: 11px 22px;
  font-size: 15px;
  box-shadow: inset 0 0 0 1px var(--vp-c-divider);
}
.start svg { width: 18px; height: 18px }
.start a:hover { box-shadow: inset 0 0 0 1px var(--vp-c-brand-1) }
.start a:first-child { background: var(--vp-c-brand-3); color: white; box-shadow: none }
.start a:first-child:hover { background: var(--vp-c-brand-2) }
.shortcuts {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
  padding-top: 32px;
  border-top: 1px solid var(--vp-c-divider);
}
.shortcuts a { gap: 16px; padding: 16px; font-size: 17px }
.shortcuts svg {
  width: 46px;
  height: 46px;
  padding: 11px;
  background: var(--vp-c-brand-soft);
  color: var(--vp-c-brand-1);
  border-radius: 12px;
}
.shortcuts small {
  display: block;
  margin-top: 4px;
  font-size: 14px;
  font-weight: 400;
  color: var(--vp-c-text-2);
  line-height: 1.5;
}
.shortcuts a:hover, .shortcuts a:focus-visible { color: var(--vp-c-brand-1); background: var(--vp-c-bg-soft) }
@media (max-width: 960px) {
  .handbook { width: calc(100% - 64px) }
  .intro p { font-size: 16px }
  .shortcuts { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 6px }
}
@media (max-width: 680px) {
  .handbook { width: calc(100% - 40px); margin-bottom: 28px }
  .intro { display: flex; flex-direction: column; padding: 18px 0 32px; text-align: center }
  .intro img { order: -1; width: min(72vw, 265px); margin-bottom: 12px }
  h1 { font-size: clamp(31px, 9vw, 40px) }
  .intro p { margin: 12px 0 22px; font-size: 15px }
  .start { justify-content: center }
  .start a { padding: 10px 18px; font-size: 14px }
  .shortcuts { padding-top: 18px }
  .shortcuts a { flex-direction: column; gap: 8px; padding: 12px 4px; text-align: center; font-size: 16px }
  .shortcuts svg { width: 38px; height: 38px; padding: 8px; border-radius: 10px }
  .shortcuts small { margin-top: 2px; font-size: 13px }
}
@media (max-width: 680px) and (max-height: 720px) {
  .intro { padding-block: 8px 24px }
  .intro img { width: min(68vw, 30vh); margin-bottom: 6px }
  .shortcuts { padding-top: 10px }
  .shortcuts a { gap: 4px; padding-block: 6px }
}
</style>
