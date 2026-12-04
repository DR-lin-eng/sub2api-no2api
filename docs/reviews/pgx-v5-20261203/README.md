# PR #268 PostgreSQL 驱动迁移

驱动从 lib/pq 切到 pgx/v5 stdlib，Ent 继续使用 database/sql。启动、安装、维护命令和站间迁移共用驱动入口。沿用已修复的数组类型表并发隔离、时间戳时区、文本标量和 JSONB 参数兼容。冻结净补丁见 [DIFF_REVIEW.json](DIFF_REVIEW.json)。

按原 PR，空配置使用 pgx 的 `cache_statement` 默认模式。无法保留预处理语句的事务池连接可显式使用 `cache_describe`。启动与安装共享 DSN 构造，安装、迁移及会话级锁仍要求会话绑定。

原 Docker 测试用 PostgreSQL 18.1 和 PgBouncer 1.25.1 验证：代理关闭预处理语句跟踪并在事务后重置连接时，`cache_statement` 和 `describe_exec` 可能返回 SQLSTATE 26000。`cache_describe` 在该夹具中通过重复查询、JSONB 和 COPY。

## Docker 性能

Linux arm64、Go 1.26.11，固定 PostgreSQL、相同 SQL 和输入。单容器限 2 CPU，每项运行 250 ms，重复 5 次，取中位数。

| 场景 | lib/pq | 当时的 pgx cache_describe 候选 | 分配字节/次 |
| --- | ---: | ---: | ---: |
| 标量与 512 B JSONB 查询 | 115.8 µs | 59.5 µs | 2,896 → 2,936 |
| 1,024 个 bigint 参数 | 134.5 µs | 77.5 µs | 22,488 → 29,192 |
| 256 行 COPY | 935.0 µs | 673.0 µs | 152,873 → 91,454 |

原候选的大数组文本转换每次分配约 303 KB。借助 pgx 的原生编码和专用 bigint 数组计划，最终降至约 29 KB。新增回归覆盖空数组、NULL、负数和 64 位整数两端。COPY 错误仍整批回滚，成功行数由服务器返回。

## 滚动升级与回退

迁移 SQL 和持久数据格式沿用主线。Docker 中用发布镜像验证旧 lib/pq 与新 pgx 同时运行，两版签发的令牌均能在另一版本使用。回退旧镜像时保留同一 PostgreSQL、Redis 与原配置。验证前后的 339 条迁移记录摘要一致，Redis 测试键和登录态可读。这次混跑的候选使用当时的 cache_describe 默认值。

配置、安装和全量仓储 Docker 回归通过。最终数组编码提交另验证数组、SQLSTATE、COPY 原子性和完整镜像启动。
