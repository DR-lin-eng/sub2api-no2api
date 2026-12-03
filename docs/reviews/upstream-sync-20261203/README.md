# 2026-12-03 上游同步验证

冻结范围 `667902572..874e1b337`，共 16 个首父净补丁。按 [UPSTREAM_PRS.json](UPSTREAM_PRS.json) 的 `diff_review_closed` 复用具体补丁的决定，实际功能覆盖以对应 `capability_complete` 为准。

```sh
python3 tools/verify-upstream-ledger.py \
  --ledger docs/reviews/upstream-sync-20261203/UPSTREAM_PRS.json --require-ancestry
```

## 性能评估

- #9221：上游对候选用户做 `GROUP BY user_id` 聚合，会扫描这些用户的全部用量行。本地改为 `unnest` 加 `LATERAL ... ORDER BY created_at DESC LIMIT 1`，每个用户只读 `(user_id, created_at)` 索引的一项，查询量随分页大小而非用量行数增长。
- #9218：没有 `;base64,` 的文本直接返回原字符串，不运行正则也不分配。只有签名和结尾完整的栅格图片才会替换，审核扫描的文本因此变短。
- #9231：诊断只在选号失败路径读取已加载的模型冷却状态。原因被归一为有限集合，不增加 Redis 或数据库访问。
- #9239 保留现有准入。HTTP Upgrade 后，原提案以请求 context 等待用户槽位，无法及时释放断开的客户端。待单一读取路径、帧交接和断线释放均可验证后重开。
- #9241：会话种子 JSON 规范化改为单趟流式写出，不能证明与 `encoding/json` 字节等价时回退原实现。`BenchmarkNormalizeCompatSeedJSONLargeContent` 中 64 个工具定义由约 0.73 ms 降到 0.22 ms，分配从 4113 次降到 1347 次；512 KiB 内联图片由约 2.7 ms 降到 0.83 ms，内存由 1.78 MB 降到 1.07 MB。上游合并重复扫描的部分已由本地请求体索引覆盖，不重复移植。
- #9166：签名过滤、函数结果排序和 document 转换都是对已解析消息的线性遍历，不增加上游请求。
- #9230：只在上游 `/models` 全部失败或清单为空时读取分组可调度账号，正常路径没有额外查询。

## 升级与回退

本批沿用既有迁移、Redis 键和配置。#9213 的上游消息上限只存于进程内的 10000 条账号缓存，记录在 24 小时后失效。#9158 需要请求显式启用缓存，旧节点仍按原策略转发，各节点按上游实际用量结算。旧节点回放 #9166 带前缀的 Vertex 签名时会丢弃，依赖该连续性的请求应落到已升级节点。Antigravity 额度缓存只存于进程内，凭据变动后重新拉取。

## Docker 验证

- 后端使用 `golang:1.26.11-alpine` 运行 `go test -tags=unit ./...`，全部通过。`gateway_accept_encoding_test.go` 的自赋值 vet 警告在基线上已存在，与本批无关。
- 仓储集成测试在独立 PostgreSQL 18.1 与 Redis 8 容器上运行，覆盖代理主机搜索和最近使用时间。
- 前端使用 `node:22-alpine` 运行 lint、类型检查，以及代理、账号和公共数据组件的 87 个测试文件、692 项测试，全部通过。
