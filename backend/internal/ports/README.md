# Shared Ports

保存多个应用子域共用的仓储、HTTP 传输、集群协调、加密、并发和会话缓存契约。值与实体归属 `internal/domain`，具体实现归属 infrastructure。

端口不得导入 application、repository 或 HTTP handler。仅一个子域使用的小接口应由消费方子包自己定义。`lock.go` 复用低层锁接口，使 `shared/leaderlock` 保持无业务依赖。

`application/service/*_alias.go` 及原文件中的别名兼容旧调用；新增实现直接使用本目录的契约。
