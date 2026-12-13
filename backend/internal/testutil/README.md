# Test Utilities

| 文件 | 作用 |
| --- | --- |
| `fixtures.go` | 通用测试对象构造 |
| `httptest.go` | HTTP 测试辅助 |
| `stubs.go` | ports 契约的空实现 |
| `setting_repository.go` | 备份与设置测试共用的内存设置仓库 |
| `leaderlock.go` | 具有 owner 比较语义的锁替身 |

生产代码不得导入本目录。优先保留小型显式 fixture，避免形成行为不透明的测试框架。

共享 fixture 只依赖 domain、ports 和低层工具，不得导入 application 子包或兼容门面。

`rate_limit_redis.go` 在 `integration` 标签下为限流与验证码测试提供独立 Redis。CI 传入 `SUB2API_TEST_RATE_LIMIT_REDIS_ADDR`，未设置时使用 Testcontainers。该服务需要全新的空库，与仓储测试实例隔离。
