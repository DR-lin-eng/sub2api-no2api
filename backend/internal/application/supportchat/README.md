# Support Chat Use Cases

客服消息保留期维护及余额转账与聊天回执的事务协调。`support_chat_retention*` 使用原分布式锁和有界清理批次；`support_chat_transfer*` 保留余额与回执的同一 PostgreSQL 事务及幂等恢复。聊天实体归属 `internal/modules/chat`，管理余额操作通过消费方小接口接入。

`wire.go` 提供本域 ProviderSet，组合装配绑定既有运行实例。外部旧调用经 `application/service` 兼容别名继续使用相同公共 API。

从 `backend/` 运行 `go test -race -tags=unit ./internal/application/supportchat/...` 验证本域；涉及数据库或 Redis 的回归使用仓库集成测试流程。
