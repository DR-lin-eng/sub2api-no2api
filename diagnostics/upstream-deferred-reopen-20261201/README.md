# 2026-12-01 历史暂缓项补齐 A1

[UPSTREAM_PRS.json](UPSTREAM_PRS.json) 重新打开此前登记为 `capability_complete=false` 的 27 个上游 PR，记录固定 merge SHA、净 diff SHA-256、当前 owner 和能力状态。本台账对同 PR 的 `capability_complete` 生效；继承台账的原始字节不改，其 SHA-256 记录在 `inherited_ledgers`。

7 项在当前分层实现，11 项确认由当前 owner 覆盖，1 项保留本地契约，5 项在当前范围不适用，均标记 `capability_complete=true`。详细边界见[审查记录](../../docs/UPSTREAM_SYNC_20261201_DEFERRED.md)。
