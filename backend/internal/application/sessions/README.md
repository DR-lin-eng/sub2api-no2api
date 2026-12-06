# Request session memory

持有 DigestSessionStore 和有界会话内存缓存。命名空间、摘要链索引、TTL、淘汰、复制和 Close 行为沿用原实现，缓存与索引状态保持私有。

ProviderSet 创建原摘要会话存储。网关通过 Find/Save 消费会话记录，服务器清理仍调用同一实例的 Close。

验证：在 backend 执行 `go test -race -tags=unit ./internal/application/sessions/...`。
