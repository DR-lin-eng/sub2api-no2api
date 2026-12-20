# 应用运行时防护（RASP）

Sub2API 主服务在执行敏感操作前检查目标和操作类型。**默认仅观察**，无需增加容器、系统权限或数据库迁移。模型提示词、SQL 绑定参数、工具入参、SSE 内容和 WebSocket 帧均不参与规则匹配。

## 配置和回退

在现有 `config.yaml` 的 `security` 节下加入以下配置，或通过环境变量 `SECURITY_RASP_MODE` 设置同一选项。

```yaml
security:
  rasp:
    mode: "audit"
```

| 模式 | 命中后的行为 |
| --- | --- |
| `audit`（默认） | 计数并记录脱敏事件，继续按原业务规则处理 |
| `block` | 计数并拒绝命中的操作，错误由调用点按原协议处理 |
| `off` | 关闭 RASP 检查和事件计数 |

环境变量非空时优先。空值回到文件配置或默认值，拼写错误会导致主服务启动失败。关闭 RASP 不改变鉴权、URL 白名单、公开图片地址校验、备份恢复限制和页面权限。已有检查拒绝的操作在观察模式下仍会被拒绝。

建议先观察一个完整的业务周期，覆盖自定义上游、代理、定时备份、站间迁移和本地页面。确认规则命中后再按节点启用阻断。修改配置文件后重启应用。使用 Compose 时在部署目录的 `.env` 设置 `SECURITY_RASP_MODE=block`，然后在同一目录按实际 Compose 文件执行以下命令。

```sh
docker compose -f docker-compose.yml up -d --no-deps --force-recreate sub2api
docker compose -f docker-compose.yml logs --tail=100 sub2api | grep rasp_started
```

如果发生误拦截，将值改回 `audit` 并重新执行以上命令。需要完全关闭时使用 `off`。配置按进程加载，多实例需逐一检查启动日志。旧版本忽略该配置，只有新版本提供状态与检查。

## 查看命中

使用有运维权限的管理员进入 **运维监控 → 设置 → 应用运行时防护**。展开累计命中查看各条规则的次数和最近时间。每次打开弹窗重新读取快照。统计仅属于处理这次请求的服务进程，进程重启后归零。一个请求可能在多个检查点命中，计数不代表独立请求数。旧后端没有 `rasp` 字段时，界面隐藏这块信息。

管理接口 `GET /api/v1/admin/ops/settings/snapshot` 的 `data.rasp` 返回 `mode` 和 `rules`。每条规则包含 `rule`、`hits` 和可选的 `last_unix`（秒）。模式由部署者配置，管理接口不提供写入。运维监控关闭时仍可查看应用日志。

启动日志关键字为 `rasp_started`。在系统日志或应用日志中查找 `rasp_event`，通过 `rule`、`action`、`operation`、`hits` 和 `request_ref` 排查。`request_ref` 为请求 ID 的 SHA-256 摘要前 8 字节的十六进制表示，无可用 ID 时为空。事件不写原始请求 ID、SQL、参数、目标地址、文件路径、命令行或凭据。每进程每规则每秒最多输出一次告警，每次命中仍执行策略并更新累计值。日志还受既有级别、采样和留存设置影响。

## 覆盖范围

| 操作 | 规则和边界 |
| --- | --- |
| 主 PostgreSQL 连接池 | 在内置迁移结束后检查执行、查询和预处理的模板。识别多语句、文本 COPY、角色切换、部分特权 DDL、文件访问、延时和跨库函数。识别注释、引号、转义字符串和美元引号。保持事务、原生批量 CopyFrom、Server-Timing 与参数绑定。 |
| HTTP、SSE 和 OpenAI WS | 网关、共享 HTTP/req 客户端、Web 搜索和 OpenAI WS 握手检查 URL 及重定向。检查凭据型 URL、元数据和受限非公网地址。受保护的直连 TCP 在实际连接前校验数值 IP，沿用原 DNS、TLS、IPv6 路由和超时。 |
| 本地文件 | 对页面 Markdown、图片和本地前端覆盖文件检查读取边界和文件类型。阻断时使用受限目录内打开的句柄。页面拒绝沿用 404，覆盖文件被拒时回退到内嵌版本。更新包拒绝绝对路径、父目录穿越和链接条目。 |
| 子进程 | 校验备份和恢复使用的 `pg_dump`、`psql` 程序名、绝对路径及参数结构，保留恢复限制和事务选项。原生设备辅助调用检查内置 Node 路径、固定脚本和模块位置。程序安装目录及 PATH 仍需由部署者保护。 |

允许受信私网上游的现有设置 `security.url_allowlist.allow_private_hosts` 可放行私网和回环目标。链路本地、已知元数据地址和其他特殊地址仍受限。用户提交的图片仍须通过独立的公开地址策略。代理连接检查请求目标，远端代理实际解析的地址需由代理侧出口策略限制，应用不会为此强制本地解析。

RASP 在[已接入的调用点](../backend/internal/platform/rasp/README.md)生效。首次安装、独立迁移命令、独立克隆库、恢复脚本内部的 SQL、未接入的第三方传输和其他进程不在主连接池检查范围内。SQL 规则采用有限的[词法分析](https://www.postgresql.org/docs/current/sql-syntax-lexical.html)，仍需参数化查询和最小权限。文件检查依赖可信数据目录及 [Go 目录边界](https://go.dev/blog/osroot)，不会隔离挂载点。入口限流、反向代理和边缘防护继续按[边缘安全指南](../deploy/EDGE_SECURITY.md)配置。

## 验证

从仓库根目录运行 [Docker 验证脚本](../backend/scripts/test-rasp.sh)。

```sh
bash backend/scripts/test-rasp.sh
```

构建容器最多使用 1 个 CPU 和 3 GiB 内存，源码只读挂载。脚本先运行规则竞态和调用点测试，再将测试程序复制到无外网的临时 PostgreSQL 18 容器，验证三种模式、连接复用、事务、批量写入及真实备份恢复。脚本不读取部署连接串，不映射数据库端口，退出时删除本次创建的容器与匿名卷。

首次运行需要可用的 Docker 镜像和 Go 模块来源。已有完整依赖缓存时，可通过 `RASP_GOMOD_VOLUME` 指定只读模块卷并禁用构建容器联网。`RASP_GOBUILD_VOLUME` 可选，指定可写的 Go 编译缓存卷。

在 `backend/` 执行 `go test -tags=integration -run TestRASPPostgres ./internal/shared/pgsql` 时可用 `RASP_TEST_POSTGRES_DSN` 指向隔离测试库，验证同一连接从迁移阶段到运行阶段的切换、真实事务和批量写入。若省略该变量，测试会跳过。备份往返用例 `TestRASPDumperPostgresRoundTrip` 只在一次性 PostgreSQL 容器中显式设置 `RASP_TEST_LOCAL_PG_TOOLS=1` 时运行，要求本机 socket、`rasp` 测试角色和空白的 `rasp_backup_test` 数据库。
