# 历史暂缓项补齐 A1（2026-12-01）

本轮重新核对此前登记为 `capability_complete=false` 的小型上游 PR，按当前分层补齐缺失能力，或确认当前 owner 已覆盖。机器台账见 [UPSTREAM_PRS.json](../diagnostics/upstream-deferred-reopen-20261201/UPSTREAM_PRS.json)，对同 PR 的 `capability_complete` 生效。

## 能力与归属

| 上游 PR | 能力 | 当前 owner | 状态 |
| --- | --- | --- | --- |
| #6473 | OpenAI 流在成功终态事件边界收尾，不等待传输 EOF | `openai_gateway_response_handling.go`、`openai_gateway_passthrough.go` | 已实现 |
| #6542 | 本地准入拒绝返回 `gateway_queue_full` / `gateway_concurrency_limit` code | `transport/http/handler/concurrency_error_response.go`、`gateway_handler_errors.go`、`stream_error_event.go` | 已实现 |
| #7304 | 有模型映射时，上游返回的任意模型名都改回客户端公网模型 | `openai_gateway_response_handling.go`、`openai_gateway_request_body.go`、`openai_gateway_chat_completions_raw.go` | 已实现 |
| #7361 | `simple_mode.auto_create_default_groups` 控制简易模式启动补分组 | `platform/config`、`infrastructure/repository/ent.go` | 已实现 |
| #7294 | 窄屏顶栏保留模型广场图标入口 | `AppHeader.vue` | 已实现 |
| #7395 | 使用密钥对话框的 Codex 配置补齐 `/v1`，Claude 配置用根地址 | `UseKeyDialog.vue` | 已实现 |
| #6320 | 选号时清理本机账号级阻断 | `ratelimit_service.go`、`temp_unsched.go` 的显式清理入口 | 复用当前实现；不移植按快照 fail-open 清理 |
| #7308 | 非 GPT 模型去掉 GPT 身份声明，避免 Antigravity 429 | `shared/antigravity/system_identity.go` | 复用当前实现 |
| #7540 | 硅基流动 Qwen3 Embedding/Reranker 兜底价 | `billing_qwen3_input.go` | 复用当前实现 |
| #7613 | Free Fast 缺 Standard 价时保留用量行 | `openai_gateway_usage.go` | 复用当前实现 |

## 不直接移植的部分

- #6320：调度快照可能落后于本机刚写入的阻断。上游在快照无冷却时清除本机阻断，会让刚 429 的账号在快照刷新前被重新选中。本项目保留由限流、管理员操作和 token 刷新显式清理的 owner。
- #7540：上游用子串匹配，并给国际站未上架的 Reranker-4B 折算价格。本项目沿用精确 ID 白名单，未知档位不猜价。

## 平滑升级

- 错误 code 只在本地准入拒绝时新增字段，HTTP 状态、`type` 和 `message` 不变；其它错误保持原格式。旧节点不输出 code，客户端按 `type` 处理的逻辑不受影响。
- `simple_mode.auto_create_default_groups` 默认 `true`，与旧行为一致。设为 `false` 只跳过启动补分组，不删除已有分组，管理员并发补齐照常执行。
- 模型名改写只影响配置了模型映射的请求；无映射或映射前后同名时不改写。

## 性能

- 成功终态后立即关闭上游 body，避免中继保持连接时请求槽位和 goroutine 一直占用。
- 模型改写先检查事件中是否有 `"model"` 键，没有就不做 JSON 校验和解析；有的事件只读写 `model` 和 `response.model` 两个字段。
- 准入 code 是常量，不增加分配或查询。

## 验证

Docker `golang:1.26.11-alpine` 运行 `go test -tags=unit` 覆盖 `application/service`、`transport/http/handler`、`infrastructure/repository`、`platform/config`。Docker `node:22-alpine` 和 pnpm 11.17.0 运行前端 `typecheck` 与 keys/layout 相关 `vitest`。
