# 上游主线增量审查（2026-12-03）

上游 `667902572..874e1b337` 新增 52 个提交，由 16 个 PR 的首父净补丁覆盖。#9162 已在上一批适配，本批不重复处理。每项决定以冻结 merge SHA 和净 diff SHA-256 为准，见[逐项机器台账](reviews/upstream-sync-20261203/UPSTREAM_PRS.json)。

- 管理端：用户列表的最近使用时间按用户走 `usage_logs (user_id, created_at)` 索引取最新一条（#9221）。代理搜索同时匹配名称和主机/IP（#9232）。Antigravity 额度缓存随 access token 变化失效，并区分 token 过期和需要重新授权（#9233）。
- 调度与错误：池模式账号遇到模型不存在或上游不可达时只换号，不写默认本地冷却（#9237）。兼容端点只保留 400、404、413、422 的上游信息，其他不可换号状态返回 502 通用错误，并先记录 Ops 事件和透传规则（#9219）。选号失败日志增加 request_id 和按原因计数（#9231）。已输出内容后的流失败以 `stream_failed_after_output` 记录（#9222）。
- 审核与 WS：审核快照把完整的内联栅格图片 base64 替换为占位符（#9218）。WS 每轮在有界用户队列中最多等待 60 秒，不再在用户满载时立即拒绝（#9239）。

- OpenAI/Codex：WS 握手记录上游通告的单条消息上限，只在低于本地 15 MiB bridge 阈值时下调（#9213）。本地重放不覆盖完整链时保留 previous_response_id，WSv2 粘性未命中直接报 previous_response_not_found（#9208）。上游 `/models` 全部失败或返回空清单时，用分组可调度账号的模型构建 Codex 清单（#9230）。长历史下保留 Codex 心跳指令和 ExternalMessage 命名空间（#9033）。会话种子的 JSON 规范化改为单趟流式写出（#9241）。
- Claude/Gemini：Chat Completions 转 Anthropic 时，API Key 账号的 Claude 模型默认设置顶层 cache_control，客户端传 null/false 可关闭（#9158）。Vertex 服务账号的 `/v1/messages` 响应按 Claude Code 格式渲染，带前缀的 thinking 签名可安全回放（#9166）。

本批不新增迁移、Redis 键或配置项，会话种子与旧节点字节一致。混合运行时旧节点仍使用原错误映射、立即拒绝的 WS 用户槽位、不注入 cache_control，旧节点不识别带前缀的 Vertex thinking 签名，会在回放时丢弃；这些差异只影响缓存命中或单次请求行为，不影响计费正确性，可以回退。详见[验证记录](reviews/upstream-sync-20261203/README.md)。
