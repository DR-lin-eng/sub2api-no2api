# 2026-12-02 上游同步验证

冻结范围 `f53641e53..4f41f253f`，共 33 个首父净补丁。按 [UPSTREAM_PRS.json](UPSTREAM_PRS.json) 的 `diff_review_closed` 复用具体补丁的决定，实际功能覆盖以对应 `capability_complete` 为准。

```sh
python3 diagnostics/upstream-sync-20261127/verify_ledger.py \
  --ledger diagnostics/upstream-sync-20261202/UPSTREAM_PRS.json --require-ancestry
```

性能对比在同一 Docker linux/arm64 环境用 Go 1.26.11、2 CPU 和 Redis 7。每档运行三次，取中位数。重放样本的历史项正文约 2 KiB，追加同一轮输入。调度写入样本用相同的完整和精简账号载荷，分别重复刷新 250 和 1,000 个账号。

Redis 内逐键比较的实验方案省掉重复键写入，但 250 和 1,000 账号的刷新耗时均超过基线两倍。候选使用有界 `MSET` 批量写入，保持写入及覆盖语义，减少 Redis 命令和客户端分配。

| 样本 | 基线中位耗时 | 候选中位耗时 | 基线分配 | 候选分配 |
| --- | ---: | ---: | ---: | ---: |
| WS 256 条历史 | 193.5 µs | 35.4 µs | 1,207,913 B/op | 21,672 B/op |
| WS 4,096 条历史 | 2.21 ms | 15.9 µs | 19,177,951 B/op | 106,904 B/op |
| Redis 250 个账号 | 1.29 ms | 1.06 ms | 1,366,727 B/op | 1,275,542 B/op |
| Redis 1,000 个账号 | 5.33 ms | 4.25 ms | 5,466,076 B/op | 5,060,765 B/op |

Redis 的写命令数分别从 500 降至 1、从 2,000 降至 4。每批仍写入相同数量的键。WS 基准测量本地重放构造，Redis 基准测量快照账号写入。整站吞吐及真实上游时延未纳入这两项基准。

根目录 Dockerfile 构建的项目基线和候选镜像均报告项目版本 `0.1.252`。两者共用隔离 PostgreSQL 18 与 Redis 7。原节点、两个混合节点、仅候选节点及回退节点的 `/health` 和 `/ready` 均通过，338 条迁移记录的摘要一致，预置 Redis 哨兵均为 `21`。

前端使用 Node 24 和 pnpm 11.17.0，lint、类型检查及 459 个测试文件的 2,829 项测试通过。

后端使用 Go 1.26.11 Docker 可写副本，全量 unit 和 MCP 官方 Go SDK 互操作通过。初次全量运行的只读挂载不允许 Ent 生成测试目录。额度重置测试夹具也已更新为分别模拟详情查询与兑换请求，验证精确 ID 和查询失败时的原兑换请求。

[逐项审查与兼容边界](../../docs/UPSTREAM_SYNC_20261202.md)
