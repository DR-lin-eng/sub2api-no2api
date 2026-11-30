# 2026-12-01 历史计费能力补齐验证

[UPSTREAM_PRS.json](UPSTREAM_PRS.json) 重新打开此前登记为未采用或部分采用的 15 个上游 PR，记录固定 merge SHA、净 diff SHA-256、当前 owner 和能力状态。本台账对同 PR 的 `capability_complete` 生效；继承台账的原始字节不改，其 SHA-256 记录在 `inherited_ledgers`。

13 项在当前分层实现并标记 `capability_complete=true`。#7412（推理强度独立倍率）和 #8825（`pricing.override_file` 中 DeepSeek 显式价）保持 `capability_complete=false`。详细边界见[审查记录](../../docs/UPSTREAM_SYNC_20261201.md)。

## 验证

Docker `golang:1.26.11-alpine` 运行后端 `go test -tags=unit ./...`。Docker `node:22-alpine` 和 pnpm 11.17.0 运行前端 `typecheck`、`vitest run` 和 `lint:check`。
