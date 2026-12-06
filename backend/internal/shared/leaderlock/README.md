# Leader Lock

提供 Redis 所有权锁和 PostgreSQL advisory lock 的共同协调策略。持锁者释放时比较 owner，缓存错误时沿用数据库回退，没有协调后端时保持既有单实例行为。

本包只依赖标准库，`internal/ports/lock.go` 复用这里的接口。测试位于外部测试包，复用 `internal/testutil` 的独立锁替身。
