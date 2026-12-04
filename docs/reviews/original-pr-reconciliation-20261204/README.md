# 原始 PR 差异复核

复核基线是 `main` 的 `7d9f139`。下表的原始提交是各次审查修改前实际读到的 PR 头。各专项台账保留原提交和净补丁摘要。

| PR | 原始提交 | 复核结果 |
| --- | --- | --- |
| #267 | `90aa329` | 恢复普通 WS 每轮的有界等待、断开后取消等待、获槽后重新检查简单模式计费、Claude API Key 自动缓存，以及握手限额按账号保留完整的有效周期。 |
| #268 | `ff3e9ecd` | 恢复 pgx 空配置使用 `cache_statement`，保留显式 `cache_describe`、DSN 转义和数组兼容。 |
| #269 | `407f0d2` | 恢复 JSON 校验、Responses 转 Anthropic、Gemini 兼容及嵌套反序列化的原快速编解码范围。保留错误状态、`UseNumber` 和标准库构建。 |
| #271 | `04f5c20` | 原 SSE 调用链已共用读取泵，补回负队列容量使用默认值的行为。 |
| #272 | `ec52cbe` | 恢复原 382 覆盖索引、默认开启、可见分组的全日志聚合、短窗口与六小时趋势一起更新、健康接口冷快照回源、30 秒私有缓存和前端首次并行加载。 |
| #273 | `d62d350` | 恢复原范围的 Codex、Claude Code、GUI、IDE、SDK 模板，包含 Gemini 和媒体组。通用 Codex 配置使用原模型默认值、工具设置和远程目录选项。 |
| #274 | `b90204c` | 复核 Compose 显式环境值透传。API 专用节点可同步 Redis 快照，聚合由符合后台任务配置的节点执行。 |

#272 健康数据按原 PR 的可见分组权限返回。组内统计包含该组的日志观测模型。普通日志表执行原迁移的并发索引 SQL。分区日志表先并发构建叶索引，再创建父索引，未来分区继承定义。参见 [PostgreSQL 18 CREATE INDEX](https://www.postgresql.org/docs/18/sql-createindex.html#SQL-CREATEINDEX-CONCURRENTLY)。

#273 原始差异是客户端模板生成。使用文本模板需要有文本访问权限的 Key 与适用模型。运行时的媒体 Key 权限、OpenAI Messages 分组配置、Gemini Responses 及远程目录端点仍采用网关现有契约。原模板的 TypeSafe 和 Claude Code 专用组例外仍适用。

切换到原 pgx 默认值前，缺少预处理语句跟踪的事务池配置应显式设置 `DATABASE_QUERY_EXEC_MODE=cache_describe`。Claude 自动缓存可能产生上游缓存写入费用，客户端可通过 `cache_control: false` 跳过。

Docker 验证覆盖两种 JSON 构建、175 项前端测试、20 轮 WS 读取与 SSE 读取泵竞态用例、PostgreSQL 分区继承、两条覆盖索引有效性、Redis 快照和 pgx 数组与 COPY。同库混跑应用 382 后，旧镜像回退可启动，旧会话、Redis 测试键和原有 339 条迁移记录摘要保持一致。密钥页入口在 Vite 生产构建中仍为 30.07 kB gzip，接入弹窗单独为 12.68 kB gzip。
