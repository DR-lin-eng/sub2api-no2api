# Backup

负责数据库备份、恢复、分片对象归档、定时任务和保留清理。S3 配置、状态记录和错误保持原有格式；持久设置与加密经 `internal/ports` 接入，跨实例锁使用 `shared/leaderlock`。

`wire.go` 的 `ProviderSet` 负责装配和启动，退出仍由启动层调用 `Stop`。外部旧入口由 `application/service/backup_alias.go` 兼容。

验证：`go test -race -tags=unit ./internal/application/backup/...`。测试覆盖备份流、归档保留、失败回滚和恢复互斥。
