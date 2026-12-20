# RASP

供应用内敏感操作调用的运行时策略。默认 `audit`，部署、边界和回退见 [RASP 运维说明](../../../../docs/RASP.md)。

| 文件 | 职责 |
| --- | --- |
| `guard.go` | 进程启动配置、规则名、原子计数、固定错误和限频脱敏日志 |
| `sql.go` | 只读 PostgreSQL 语句模板，识别多语句、特权操作和敏感函数 |
| `network.go` | 检查 URL 和直连目标 IP，保留已有拨号回调与代理选择 |
| `files.go` | 用 `os.Root` 在目录内打开普通文件并检查文件身份，校验更新包条目 |
| `process.go` | 检查备份、恢复和内置 Node 辅助程序的命令形状 |

启动时在构造连接池前安装一次。关闭时 `Current()` 返回 nil，各公开检查支持 nil 接收者。不要在请求处理中替换进程策略或把原始请求、SQL 参数、地址、路径、命令行加入事件。需要扩展规则时同步更新前端模式和规则映射及中英文词条。检查必须放在实际操作前，调用方负责维持原有权限、资源释放和协议错误格式。

在 `backend/` 执行 `go test -race ./internal/platform/rasp` 和 `go test -run '^$' -bench=BenchmarkRASPPostgres ./internal/platform/rasp`。
