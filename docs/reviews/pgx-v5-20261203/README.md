# PR #268 PostgreSQL 驱动迁移

驱动从 lib/pq 切到 pgx/v5 stdlib，Ent 继续使用 database/sql。启动、安装、维护命令和站间迁移共用驱动入口。沿用已修复的数组类型表并发隔离、时间戳时区、文本标量和 JSONB 参数兼容。冻结净补丁见 [DIFF_REVIEW.json](DIFF_REVIEW.json)。

应用默认使用 cache_describe，缓存 SQL 参数和结果类型。启动与安装共用 DSN 构造，带空格、引号或反斜杠的连接参数保持原值。直连或会话池可显式选择 cache_statement。现有安装、迁移、用量队列和清理任务使用会话级锁，运行这些任务的实例需要直连 PostgreSQL 或使用会话池。

Docker 中用 PostgreSQL 18.1 和 PgBouncer 1.25.1 验证事务池查询。代理关闭 prepared statement 跟踪并在事务后重置连接时，cache_statement 和 describe_exec 可返回 SQLSTATE 26000。默认模式通过重复查询、JSONB 参数和 COPY。这个验证覆盖事务池运行时 SQL。完整应用升级和启动以直连 PostgreSQL 验证。

## Docker 性能

Linux arm64、Go 1.26.11，固定 PostgreSQL、相同 SQL 和输入。单容器限 2 CPU，每项运行 250 ms，重复 5 次，取中位数。

| 场景 | lib/pq | pgx 默认模式 | 分配字节/次 |
| --- | ---: | ---: | ---: |
| 标量与 512 B JSONB 查询 | 115.8 µs | 59.5 µs | 2,896 → 2,936 |
| 1,024 个 bigint 参数 | 134.5 µs | 77.5 µs | 22,488 → 29,192 |
| 256 行 COPY | 935.0 µs | 673.0 µs | 152,873 → 91,454 |

原候选的大数组文本转换每次分配约 303 KB。借助 pgx 的原生编码和专用 bigint 数组计划，最终降至约 29 KB。新增回归覆盖空数组、NULL、负数和 64 位整数两端。COPY 错误仍整批回滚，成功行数由服务器返回。

## 滚动升级与回退

迁移 SQL 和持久数据格式沿用主线。Docker 中用发布镜像验证旧 lib/pq 与新 pgx 同时运行，两版签发的令牌均能在另一版本使用。回退旧镜像时保留同一 PostgreSQL、Redis 与原配置。验证前后的 339 条迁移记录摘要一致，Redis 测试键和登录态可读。默认查询模式可直接用旧配置启动。

配置、安装和全量仓储 Docker 回归通过。最终数组编码提交另验证数组、SQLSTATE、COPY 原子性和完整镜像启动。
