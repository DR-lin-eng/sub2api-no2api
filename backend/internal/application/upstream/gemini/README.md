# Gemini

拥有 Gemini OAuth、Token、配额策略、Native/Messages/Chat 转发与显式上下文缓存。缓存选号仅接收已选账号和原槽位释放回调；网关私有准入状态保持在网关 owner。共享转换、签名清理和 SSE 工具位于 application/protocol。

wire.go 导出独立 ProviderSet；调度快照、限流和其它上游能力通过消费方接口注入。

`gemini_responses_compat_service.go` 拥有原生 Responses 的 JSON/SSE 转换，`gemini_grounding.go` 处理搜索引用；历史回放在 `gemini_responses_state.go`。共享缓存端口由 repository 的 Redis 实现；状态同时绑定用户与 Key，TTL 24 小时、单条 4 MiB。本地 fallback 限 256 条与 32 MiB，跨实例回放需要共享 Redis。

`gemini_interactions.go` 复用原生转发与凭据获取，`gemini_interaction_response.go` 和 `gemini_interaction_images.go` 处理 JSON、SSE、续接 ID、分层和 SVG 计数。账号选择和审计仍由网关和 HTTP 入口负责。
