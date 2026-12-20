<script setup lang="ts">
import { withBase } from 'vitepress'
import Providers from './Providers.vue'

const topics = [
  {
    title: '搭建与管理', icon: 'M4 5h16v5H4zM4 14h16v5H4zM7 7.5h1m-1 9h1',
    links: [['Docker 部署', '/admin/deploy'], ['配置第一条渠道', '/admin/channels'], ['用户与订阅', '/admin/access']]
  },
  {
    title: '模型与计费', icon: 'm12 3 10 5-10 5L2 8zM2 12l10 5 10-5M2 16l10 5 10-5',
    links: [['分组与访问范围', '/admin/groups'], ['组合分组路由', '/admin/composite'], ['价格与倍率', '/admin/billing']]
  },
  {
    title: '开发与调用', icon: 'm7 7-5 5 5 5m10-10 5 5-5 5M14 4l-4 16',
    links: [['API 端点总览', '/api/'], ['客户端与 SDK', '/clients/sdks'], ['图片与视频', '/api/images']]
  },
  {
    title: '运维与排障', icon: 'M2 12h5l3-8 4 16 3-8h5',
    links: [['监控与通知', '/admin/monitor'], ['网关故障排查', '/admin/troubleshooting'], ['备份与恢复', '/admin/maintenance']]
  }
]
</script>

<template>
  <main class="handbook">
    <div class="intro">
      <div>
        <h1>Sub2API <span>文档中心</span></h1>
        <p>从部署站点到配置渠道，搭建自己的模型网关。已有密钥的开发者可以直接接入客户端，发送第一条 API 请求。</p>
        <div class="start">
          <a :href="withBase('/admin/start')">管理员入门 <span aria-hidden="true">→</span></a>
          <a :href="withBase('/guide/quickstart')">快速调用 API <span aria-hidden="true">→</span></a>
        </div>
      </div>
      <img :src="withBase('/gateway.svg')" alt="" width="500" height="300" />
    </div>

    <nav class="topics" aria-label="按任务阅读">
      <section v-for="topic in topics" :key="topic.title">
        <h2>
          <svg viewBox="0 0 24 24" aria-hidden="true" width="21" height="21" fill="none" stroke="currentColor"
               stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path :d="topic.icon" /></svg>
          {{ topic.title }}
        </h2>
        <a v-for="[label, link] in topic.links" :key="link" :href="withBase(link)">{{ label }}</a>
      </section>
    </nav>

    <div class="browse">
      <h2>按厂商配置</h2>
      <a :href="withBase('/admin/providers/')">接入指南 <span aria-hidden="true">→</span></a>
    </div>
    <Providers />
  </main>
</template>

<style scoped>
.handbook {
  width: min(1120px, 100% - 96px);
  margin: 0 auto 64px;
  color: var(--vp-c-text-1);
}
.intro {
  display: grid;
  grid-template-columns: 1.1fr 1fr;
  align-items: center;
  padding: 26px 0;
}
.intro h1 {
  font-weight: 750;
  font-size: clamp(34px, 4.3vw, 56px);
  line-height: 1.22;
  letter-spacing: -.04em;
}
.intro h1 span { color: var(--vp-c-brand-1); letter-spacing: -.025em }
.intro p {
  max-width: 27em;
  color: var(--vp-c-text-2);
  margin: 18px 0 26px;
  line-height: 1.8;
  font-size: 17px;
}
.intro img { width: 100%; height: auto }
.start { display: flex; gap: 12px; flex-wrap: wrap }
.start a {
  font-size: 15px;
  font-weight: 600;
  border-radius: 9px;
  padding: 10px 18px;
  box-shadow: inset 0 0 0 1px var(--vp-c-divider);
  background: var(--vp-c-bg);
}
.start a:first-child { background: var(--vp-c-brand-3); color: white; box-shadow: none }
.start span { margin-left: 10px }
.start a:hover { box-shadow: inset 0 0 0 1px var(--vp-c-brand-1) }
.start a:first-child:hover { background: var(--vp-c-brand-2) }
.topics {
  display: grid;
  grid-template-columns: repeat(4,1fr);
  border-block: 1px solid var(--vp-c-divider);
  padding: 28px 0;
}
.topics section { padding-left: clamp(18px,3vw,48px); border-left: 1px solid var(--vp-c-divider) }
.topics section:first-child { border: 0; padding-left: 0 }
.topics h2 { display: flex; gap: 10px; align-items: center; font-size: 18px; font-weight: 650; margin-bottom: 9px }
.topics svg, .browse a { color: var(--vp-c-brand-1) }
.topics a { display: block; width: fit-content; font-size: 15px; line-height: 2.1; color: var(--vp-c-text-2) }
.topics a:hover, .browse a:hover { color: var(--vp-c-brand-1); text-decoration: underline; text-underline-offset: 4px }
.browse { margin: 36px 0 18px; display: flex; align-items: center; justify-content: space-between }
.browse h2 { font-weight: 650; font-size: 23px }
.browse a { font-size: 15px; font-weight: 550 }
@media (max-width: 850px) {
  .handbook { width: calc(100% - 48px) }
  .intro { padding: 40px 0; grid-template-columns: 1.3fr 1fr }
  .intro p { font-size: 15px }
  .topics { grid-template-columns: repeat(2,1fr); gap: 24px 16px }
  .topics section { padding-left: 0; border: 0 }
}
@media (max-width: 660px) {
  .intro { display: flex; flex-direction: column; padding: 38px 0 8px }
  .intro img { width: min(86%, 290px); margin-top: 12px }
  .start a { font-size: 14px; padding: 9px 12px }
  .start span { margin-left: 3px }
  .topics h2 { font-size: 16px; gap: 6px }
  .topics a { font-size: 14px }
}
</style>
