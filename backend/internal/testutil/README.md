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
