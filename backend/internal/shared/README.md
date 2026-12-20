# Shared Packages

本目录包含无业务流程、可被多个上层模块复用的低层包。

## 包索引

| 分组 | 包 |
| --- | --- |
| 协议与兼容 | `anthropicfp`, `apicompat`, `claude`, `gemini`, `googleapi`, `openai_compat`, `openaitiming`, [openaivideo](openaivideo/README.md), `remotecontrol` |
| 上游客户端 | `antigravity`, `geminicli`, `openai`, `xai`, `websearch` |
| HTTP 与网络 | `httpbody`, `chatgptcookies`, `httpclient`, `httputil`, `ip`, `proxyurl`, `proxyutil`, `response`, `responseheaders`, `servertiming`, `urlvalidator` |
| OAuth 与安全 | `codexsimulation`, `oauth`, `oauthstate`, `tlsfingerprint`, `logredact`, [migrationhttp](migrationhttp/README.md) |
| 通用基础 | `cachelimit`, `linebuffer`, `ctxkey`, `errors`, [jsonx](jsonx/README.md), `logger`, `pagination`, `pgsql`, `sysutil`, `timezone`, `usagestats` |

shared 包不得导入 `application`、`infrastructure`、`modules` 或 `transport`。出现业务名词和持久状态时，应建立模块或 application 端口，而不是继续扩充 shared。

`pgsql.ProtectRuntime` 把主连接池的语句模板交给 [RASP](../platform/rasp/README.md)，保留 pgx 的类型、事务与原生 COPY 接口。`httpclient` 和 `websearch` 在复用传输层的同时执行目标检查。

`urlvalidator` 对管理员配置的上游 base URL 同时接受 HTTP 和 HTTPS，不再要求 `allow_insecure_http` 开关；URL 格式、主机白名单及私网策略仍分别执行。用户提交的图片 URL 使用独立公开地址校验，HTTP 图片与 HTTPS 到 HTTP 重定向继续由该开关控制。

`remotecontrol/device_key.go` 维护 desktop controller 的域分隔载荷、身份摘要与 P-256/DER 验签；注册状态和 HTTP/WS 编排归属 `modules/codexremotecontrol`，硬件调用归属 `platform/devicekey`。

`pgsql` 是 PostgreSQL 驱动（`jackc/pgx/v5`，经 `database/sql`）的唯一入口：连接必须通过 `pgsql.Open` 或 `pgsql.NewConnector` 打开，数组参数用 `pgsql.Array`，服务端错误用 `*pgsql.Error`/`pgsql.ErrorCode`，批量写入用 `pgsql.CopyFrom`。不要在其他包直接导入 `lib/pq` 或 `pgx/v5/stdlib`。`compat.go` 为每个连接保留迁移前的取值约定（`timestamptz` 按会话时区返回、整数/浮点/布尔可绑定到 text 参数）。
