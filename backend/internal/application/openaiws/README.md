# OpenAI WebSocket

持有上游 WebSocket 的连接池、租约、读写循环、握手兼容键、消息限额、响应关联和有界非流式聚合。`v2/` 是原 `service/openai_ws_v2` 的协议状态机与双向 relay。

连接池、连接和租约的可变字段保持私有。网关通过 `Acquire`、`Release`、`MarkBroken`、连接读写和快照方法协作；默认状态存储仍复用同一 GatewayCache，进程内回退与过期策略不变。`FinalResponse` 返回聚合器持有的原终态字节，不增加复制。

`openai_ws_client.go` 对接 [RASP](../../platform/rasp/README.md) 的握手 URL、重定向和直连 IP 检查。升级后的消息保持原读写路径。

账号准入、身份投影、跨协议回退、逐轮重试和可靠计费属于网关请求编排。HTTP/WS 共享的无状态消息转换由相邻 `protocol/` 持有。这里不导入兼容门面或网关具体实现。连接池继续由网关按原时机惰性创建和关闭，不增加 Wire 单例或后台任务。

测试：在 backend 目录运行 `go test -race -tags=unit ./internal/application/openaiws/...`；真实网关的多轮、断流、重试与结算组合回归由网关测试覆盖。

`invalid_encrypted_lineage.go` 保存网关恢复使用的进程内拒绝摘要，按分组、API Key、目标账号与可选会话隔离，逐摘要过期并限制作用域和总量。它不保存正文、不解密，也不改变既有 WS 状态存储或 Redis key。是否记录、剥离与重试仍由 gateway 决定。
