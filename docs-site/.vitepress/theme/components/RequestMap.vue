<script setup lang="ts">
import { shallowRef } from 'vue'

const paths = [
  {
    label: '模型调用', input: 'POST /v1/responses', credential: '网关 API Key',
    checks: '分组、模型、余额与并发', useCase: '网关和调度器', operation: '选择账号，按上游协议转发',
    store: 'PostgreSQL 持久结算', state: 'Redis 协调槽位与粘性',
    result: '客户端得到 JSON、SSE 或协议错误，后台按实际用量结算。'
  },
  {
    label: '管理查询', input: 'GET /api/v1/admin/users/123', credential: '管理员会话或管理 Key',
    checks: '角色、读取权限与资源范围', useCase: '管理用例', operation: '按授权范围查询用户',
    store: 'PostgreSQL 用户记录', state: '缓存不能扩大权限',
    result: '传输层只投影允许返回的字段，结果位于管理接口的 data 中。'
  },
  {
    label: '视频任务', input: 'POST /v1/videos', credential: '多模态分组 Key',
    checks: '视频权限、模型与价格', useCase: '媒体协议适配', operation: '冻结额度，绑定上游任务',
    store: '任务归属与冻结记录', state: '用原 Key 续查，核实终态',
    result: '先返回网关任务号。确认成功后结算并开放内容，确认失败时释放相应冻结。'
  }
]
const current = shallowRef(paths[0])
</script>

<template>
  <section class="request-map" aria-label="交互式请求链路">
    <div class="modes" role="group" aria-label="选择请求类型">
      <button v-for="path in paths" :key="path.label" :aria-pressed="current === path"
              type="button" @click="current = path">{{ path.label }}</button>
    </div>
    <div aria-live="polite">
      <code>{{ current.input }}</code>
      <ol>
        <li><small>01 · HTTP 入口</small><b>{{ current.credential }}</b><span>{{ current.checks }}</span></li>
        <li><small>02 · 业务处理</small><b>{{ current.useCase }}</b><span>{{ current.operation }}</span></li>
        <li><small>03 · 数据与状态</small><b>{{ current.store }}</b><span>{{ current.state }}</span></li>
      </ol>
      <p>{{ current.result }}</p>
    </div>
  </section>
</template>

<style scoped>
.request-map { margin: 24px 0; padding: 16px; border: 1px solid var(--vp-c-divider); border-radius: 12px }
.modes { display: flex; flex-wrap: wrap; gap: 6px; margin-bottom: 16px }
.modes button { font-size: 14px; font-weight: 600; padding: 5px 12px; border-radius: 6px; background: var(--vp-c-bg-soft) }
.modes [aria-pressed=true] { background: var(--vp-c-brand-3); color: white }
.request-map code { background: none; overflow-wrap: anywhere; padding: 0 }
.request-map ol { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 22px; padding: 0; list-style: none }
.request-map li {
  position: relative; padding: 12px; margin: 0; display: grid; align-content: start;
  background: var(--vp-c-bg-soft); border-radius: 8px; font-size: 14px; line-height: 1.6; gap: 6px;
}
li + li::before { position: absolute; content: '→'; top: 50%; left: -19px; translate: 0 -50%; font-size: 17px; color: var(--vp-c-brand-1) }
small { color: var(--vp-c-brand-1); font-weight: 600; font-size: 12px }
span { color: var(--vp-c-text-2) }
.request-map p { font-size: 14px; margin: 12px 0 0; line-height: 1.7 }
@media(max-width: 680px) {
  .request-map ol { grid-template-columns: 1fr }
  li + li::before { content: '↓'; left: 50%; top: -12px }
}
</style>
