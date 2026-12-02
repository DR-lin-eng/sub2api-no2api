# 上游主线增量审查（2026-12-02）

项目基线为 `f8c887e08`。上游 `f53641e53..4f41f253f` 新增 85 个提交，由 31 个 PR 和 2 个直接提交的净补丁覆盖。每项审查以冻结 merge SHA 和净 diff SHA-256 为准。历史台账的摘要随本批登记，过去已处理的能力按现有实现复用。见[逐项机器台账](../diagnostics/upstream-sync-20261202/UPSTREAM_PRS.json)。

- WebSocket 转 HTTP 的桥接按连接和进程限制重放历史，复用同一份解码正文；依赖已经超限历史的请求用 1013 提示重连并发送完整输入。正常完整请求仍可转发。池化 Codex OAuth WS 在出站前把字符串输入转换为消息数组。共享账号的 Responses 失败事件仅对下游移除上游审查详情。
- 调度快照按较小批次用 Redis `MSET` 原子写入完整和精简账号记录。Grok JWT 档位加入精简投影，OAuth access token 留在原完整记录。独立搜索只在 API Key 上游明确报告端点不支持时换号。本地确认模型支持池均受限时，429 返回有界 `Retry-After`。
- Antigravity 的后续运行提示留在相邻用户轮，保持系统前缀和工具响应顺序。Compose 传递已有端点和冷却配置。Vertex 服务账号使用目标 API 支持的工具 Schema，只在 Schema 边处理关键字。Tavily 搜索按接口使用 Bearer 认证，管理测试返回供应商和失败类别。 [Vertex Schema](https://docs.cloud.google.com/gemini-enterprise-agent-platform/reference/rest/v1/Schema) · [Tavily Search](https://docs.tavily.com/documentation/api-reference/endpoint/search)
- 导入 Antigravity 账号时保留所选映射和预热等选项。用量页区分加载、统计不可用和实际数据，错误列表拒绝过期响应；管理员 Excel 增加图片费用列。按现有模块拆分主线超长前端文件，使 lint 门禁恢复。

上游 #9198 在不确定远端是否已处理时尝试重发，可能重复推理及计费。#9191 的按账号审核豁免需要在每次换号时重做策略绑定。#9199 的分组级 ETag 容易混用同组各账号的目录。#9135、#9200 和 #9211 依赖不同的阈值、模型目录或发布契约。这六项沿用项目现有行为，逐项保留能力状态和重开证据。#9149、#9195、#9197 按本项目的错误判定、性能和配置边界适配。

本批沿用原 PostgreSQL schema、Redis 键和版本格式。滚动升级期间，旧节点继续提供旧的重放、错误头和诊断行为。桥接历史只在单连接内保存，进程换代时续接客户端可用完整输入重建。手动额度重置增加一次最多一秒的详情查询，只在可确定最早到期凭据时附带其 ID。详见[性能和升级验证](../diagnostics/upstream-sync-20261202/README.md)。
