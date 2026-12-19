# 2026-12-19 指定上游 PR 审查

本批只审查用户指定的上游 PR #9464 和 #9386。上游主线冻结在
b0d97176144fddc6e860a011bb43e10397650165，没有顺带吸收其他上游提交。
两个 PR 在审查时仍是 open。它们没有直接 cherry-pick 到当前树，因为上游
补丁使用旧的 internal/service、internal/handler 路径。本项目按当前
transport -> application -> domain owner 重新实现行为，并将原补丁、文件、
净 diff SHA-256 和重开条件写入 UPSTREAM_PRS.json。

## #9464 GPT-6.3 Persistent 用量标签

上游修复把 Codex wire 上的 reasoning.effort=disabled 识别为 persistent，
只改变用量记录。当前实现将这一标签放在 application/gateway 的用量提取
和请求努力快照路径。公开请求仍按原规则转成
reasoning.experimental.persistent.deadline=24h，首次输出超时和努力倍率
仍按空努力处理。配置更新、模型映射别名、HTTP、Responses 和 WS 路径都
使用同一标签。

## #9386 Astra 视频调用回放

上游修复保留 video_metadata_call、video_read_call 及对应 output 的
opaque call_id，并让 HTTP bridge 在无状态多轮请求中保留完整有序 output。
当前实现将视频类型加入 application/protocol 的续链分类，避免普通工具
ID 归一化污染视频 ID。WebSocket bridge 继续使用现有有界历史预算，并只
在本地 replay 副本补 execution=client。Chat Completions-only 账号不会
接收视频请求，调度可回退到满足 Responses 能力的 OpenAI 账号。客户端帧
仍执行现有的大小、格式和风控审核。

## 验证

- Docker Go 1.26.12、GOMAXPROCS=2、GOFLAGS=-p=1 下，billing、gateway、
  protocol、openaiws、视频和 handler 回归通过。
- 同等限制下的 race 测试通过 shared/openaivideo、application/protocol、
  application/openaiws，以及 gateway、handler、route 的视频/Persistent
  关键测试。
- Docker go vet、backend/make check-layout、根目录文档和仓库卫生检查通过。
- 前端模型白名单 Vitest 21 项、ESLint 和 vue-tsc --noEmit 通过。
- 基线与候选使用相同 arm64 Docker 输入运行三次微基准。视频过滤从约
  0.68 us / 752 B / 6 allocs 降到 0.14 us / 80 B / 2 allocs。
  普通工具过滤约增加固定的 0.2 us，视频收集保持同一有界内存预算。
  这些是本地函数证据，不代表真实上游吞吐。

## 平滑升级

本批不新增数据库 migration、Ent/Wire 生成物、Redis key 或持久序列化格式。
旧二进制仍可读取原有 usage 和视频回放数据。回退时不需要 Down SQL。升级中
若仍有旧节点处理视频 WS，视频请求应先路由到新节点，以免旧节点丢失视频
调用的 call_id。

官方价格与模型资料按 2026-12-19 页面复核

- [Gemini models](https://ai.google.dev/gemini-api/docs/models)
- [Gemini pricing](https://ai.google.dev/gemini-api/docs/pricing)
- [Gemini release notes](https://ai.google.dev/gemini-api/docs/changelog)
