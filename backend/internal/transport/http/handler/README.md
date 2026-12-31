# HTTP Handlers

handler 负责协议边界：校验请求、提取调用上下文、调用 application service，并将结果写为 HTTP/SSE/WS 响应。

## 文件索引

| 前缀/目录 | 职责 |
| --- | --- |
| `admin/` | 管理端 handler |
| `dto/` | API 输入输出 DTO 和映射器 |
| `quotaview/` | 配额展示投影 |
| `auth*` | 登录、OAuth、会话和当前用户接口 |
| `oauth2_provider*` | OAuth2 provider 协议响应、授权审批和资源接口 |
| `gateway*` | Anthropic/Claude 网关入口 |
| `composite_platform.go`、`composite_pool*` | 组合池入口能力、每次尝试的平台策略与委派计费交接；不覆盖原请求的候选池 |
| `gateway_systemone.go` | TypeSafe 和 Ollama Cloud 原生 System One：审计、槽位、失败转移和请求结束后的结算 |
| `openai*`, `codex_bootstrap*` | OpenAI/Codex/Responses/Images/WS 入口及合成首轮输入适配 |
| `grok_voice.go`、`openai_x_search*.go` | Grok 语音、网页及 X 搜索的权限、并发、失败响应与用量交接 |
| `multimodal_media*`、`multimodal_third_party_video.go` | 多模态媒体请求、方舟和 Videos 客户端的供应商优先级、转换前审核及计价输入 |
| `payment*`, `batch_image*`, `image_task*` | 支付和图片任务接口 |
| `chat*`, `admin/chat*` | 用户在线客服与管理员客服收件箱接口 |
| `ops*`, `usage*`, `channel_monitor*` | 运维、用量和监控接口 |
| `page_handler.go` | 自定义页可见性、页面及图片受限读取，见 [RASP](../../../../../docs/RASP.md) |
| `wire.go`, `handler.go` | handler 聚合与依赖注入 |

`gateway_handler.go` 只保存 handler 状态与构造器，端点和协议辅助拆在 `gateway_handler_messages.go`, `gateway_handler_models.go`, `gateway_handler_usage.go`, `gateway_handler_errors.go`, `gateway_handler_count_tokens.go`, `gateway_handler_billing_errors.go` 和 `gateway_handler_support.go`。

`gateway_handler_messages.go` 管理请求校验、用户槽位和计费准入。`gateway_handler_messages_admission.go` 管理选号后的槽位交接、调度复查和粘性会话。`gateway_handler_messages_forward.go` 管理协议分流、账号重试和备用分组。`gateway_handler_messages_usage.go` 在请求内提取计费参数，再提交给现有用量队列。

`openai_gateway_handler.go` 只保存 handler 状态、构造器和共享映射辅助；Responses、Messages、WebSocket、调度、错误处理及网络安全策略分别位于同名前缀的 `responses`, `messages`, `websocket`, `responses_scheduling`, `support` 和 `cyber_policy` 文件。

本包不得导入 repository、Ent、GORM 或 Redis。长 handler 应把协议写入器、失败映射和子流程拆到同名前缀文件。

`openai_video_files.go` 是进程内视频暂存、删除、身份绑定和帧审核入口。`openai_gateway_responses.go` 区分原生客户端读取和显式启用的服务端读取。
