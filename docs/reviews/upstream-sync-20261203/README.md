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
- #9239：等待复用 HTTP 的用户排队计数和指数退避，最多等待 60 秒，排队数受 `CalculateMaxWait` 限制。优先级准入路径不变。
- #9241 的零拷贝重构改变请求体所有权，本批不移植，重开条件见台账。

## 升级与回退

本批不新增迁移、Redis 键、配置项或序列化格式。旧节点继续使用原错误映射、立即拒绝的 WS 用户槽位和原诊断日志格式，新旧节点可以混合运行。Antigravity 额度缓存只在进程内，新键包含 token 摘要，升级后首次查询重新拉取。

## Docker 验证

- 后端使用 `golang:1.26.11-alpine` 运行 `go test -tags=unit ./...`，全部通过。`gateway_accept_encoding_test.go` 的自赋值 vet 警告在基线上已存在，与本批无关。
- 仓储集成测试在独立 PostgreSQL 18.1 与 Redis 8 容器上运行，覆盖代理主机搜索和最近使用时间。
- 前端使用 `node:22-alpine` 运行 lint、类型检查，以及代理、账号和公共数据组件的 87 个测试文件、692 项测试，全部通过。
