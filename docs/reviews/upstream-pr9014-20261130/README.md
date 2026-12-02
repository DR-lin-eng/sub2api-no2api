# 上游 PR #9014 专项同步验证（2026-11-30）

审查对象是上游仍处于 open 状态的 [#9014](https://github.com/Wei-Shaw/sub2api/pull/9014)，head 为 `63f83b1e1`。它尚未进入上游主线，因此不使用首父区间校验脚本，改为冻结 GitHub 提供的净补丁 [UPSTREAM_PR9014.diff](../../REPOSITORY_ARTIFACTS.md#历史产物)（`diagnostics/upstream-pr9014-20261130/UPSTREAM_PR9014.diff`） 并在 [UPSTREAM_PRS.json](UPSTREAM_PRS.json) 记录其 SHA-256。复核命令：

```sh
sha256sum diagnostics/upstream-pr9014-20261130/UPSTREAM_PR9014.diff
```

处理决定和边界见[专项审查](../../UPSTREAM_SYNC_20261130_PR9014.md)。

## 前缀判定基准

Docker `golang:1.26.11-alpine`、2 CPU、linux/amd64。输入为一条 developer 前缀加 2000 条 user 历史，约 164 KB，各运行三次。上游实现取自冻结补丁，仅用于对比，未提交。

| 实现 | 中位耗时 | B/op | allocs/op |
| --- | --- | --- | --- |
| 上游：对原始字节做 `gjson.GetBytes(body, "input")` | 174610 ns | 172145 | 1 |
| 本项目：在已解码 map 上检查开头项 | 51.46 ns | 0 | 0 |

该基准只测量判定函数。本项目在此位置原本就已持有解码后的请求，所以判定不产生额外解析。提交的 `BenchmarkHasCodexDeveloperPrefix` 保留本项目一侧。

## Docker 验证

- `TestOpenAIGatewayService_CodexOAuthPreservesDeveloperPrefix` 的九个子用例在修改后全部通过。还原 `openai_gateway_forward.go` 后，GPT-6.2、GPT-6.1 和 Responses Lite 加模型映射三个子用例失败，其余六个通过。
- 同一镜像内运行 `go test -tags=unit ./internal/application/service/... ./internal/transport/http/...`。
- 按仓库根目录 Dockerfile 构建候选镜像，与主线镜像共用同一 PostgreSQL 和 Redis 做升级、回退启动检查。

结果见下文“运行记录”。测试用本地假上游捕获请求，真实 ChatGPT 上游、缓存命中率和生产流量不在验证范围内。

## 运行记录

- 后端 unit：`internal/application/service/...` 与 `internal/transport/http/...` 共 11 个包全部 `ok`，退出码 0。
- 候选镜像 `sub2api:upstream-pr9014` 构建成功，`--version` 输出项目版本 `0.1.252`。
- 主线镜像 `sha-5209d3c`、候选镜像、再回到主线镜像依次连接同一个新建的 PostgreSQL 18 与 Redis 7。三个阶段 `/ready` 均返回 `{"ready":true}`，`/health` 均返回 `{"status":"ok"}`，迁移记录均为 322，主线阶段写入的 Redis 值在后两个阶段均读回 21，容器日志没有 panic 或 fatal。

升级回退演练只覆盖镜像启动、同库迁移兼容和缓存读取，没有经过容器向真实 Codex 上游发送请求。
