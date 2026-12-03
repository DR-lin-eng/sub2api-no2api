# 上游主线增量审查（2026-12-03）

上游 `667902572..874e1b337` 新增 52 个提交，由 16 个 PR 的首父净补丁覆盖。#9162 已在上一批适配，本批不重复处理。每项决定以冻结 merge SHA 和净 diff SHA-256 为准，见[逐项机器台账](reviews/upstream-sync-20261203/UPSTREAM_PRS.json)。

- 管理端：用户列表的最近使用时间按用户走 `usage_logs (user_id, created_at)` 索引取最新一条（#9221）。代理搜索同时匹配名称和主机/IP（#9232）。Antigravity 额度缓存随 access token 变化失效，并区分 token 过期和需要重新授权（#9233）。
- 调度与错误：池模式账号遇到模型不存在或上游不可达时只换号，不写默认本地冷却（#9237）。兼容端点只保留 400、404、413、422 的上游信息，其他不可换号状态返回 502 通用错误，并先记录 Ops 事件和透传规则（#9219）。选号失败日志增加 request_id 和按原因计数（#9231）。已输出内容后的流失败以 `stream_failed_after_output` 记录（#9222）。
- 审核快照把完整的内联栅格图片 base64 替换为占位符（#9218）。WS 满载时使用本地准入，等待期间的断线与槽位释放验证齐备后再接入 #9239。

- OpenAI/Codex：在 10000 条进程内账号缓存中记录上游 WS 通告的单条消息上限，仅用于下调本地 bridge 阈值（#9213）。本地重放不覆盖完整链时保留 previous_response_id，WSv2 粘性未命中直接报 previous_response_not_found（#9208）。上游 `/models` 全部失败或返回空清单时，用分组可调度账号的模型构建 Codex 清单（#9230）。长历史下保留 Codex 心跳指令和 ExternalMessage 命名空间（#9033）。会话种子的 JSON 规范化改为流式写出（#9241）。
- Claude/Gemini：Chat Completions 转 Anthropic 时，API Key 账号的 Claude 模型接受显式 `cache_control: true` 或 ephemeral 对象。省略时沿用原缓存策略（#9158）。Vertex 服务账号的 `/v1/messages` 响应按 Claude Code 格式渲染，带前缀的 thinking 签名可回放（#9166）。

本批沿用既有迁移、Redis 键和配置，会话种子与旧节点字节一致。混合运行时旧节点使用原错误映射、原 Chat 缓存策略以及原 Vertex 输出格式。启用显式 Chat 缓存后，费用按实际处理节点收到的上游用量结算。依赖 Vertex 思考签名连续性的请求应落到已升级节点。回退可使用旧镜像。详见[验证记录](reviews/upstream-sync-20261203/README.md)。
