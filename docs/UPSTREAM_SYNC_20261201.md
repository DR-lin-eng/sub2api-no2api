# 历史计费能力补齐（2026-12-01）

本轮补齐此前台账中标记为 `capability_complete=false` 的分组 OpenAI 档位、推理强度策略、OpenAI 缓存写入时长计价、渠道档位倍率和渠道分时展示。机器台账见 [UPSTREAM_PRS.json](../diagnostics/upstream-billing-capabilities-20261201/UPSTREAM_PRS.json)。

## 能力与归属

| 上游 PR | 能力 | 当前 owner | 状态 |
| --- | --- | --- | --- |
| #6443 / #8812 | 分组强制 Fast / Ultrafast | `openai_gateway_request_body.go`、`openai_gateway_forward.go` | 已实现 |
| #6444 | 分组 Fast 按 Standard 向用户计费 | `openai_gateway_usage.go` | 已实现 |
| #6425 / #6447 | 推理映射 exact/prefix/suffix 与模型作用域；超限降档或拒绝 | `openai_reasoning_effort_policy.go`、`composite_platform.go` | 已实现 |
| #8606 / #8174 | OpenAI 30m/12h 缓存写入用量；渠道 1h/12h 缓存写入单价 | `billing_service.go`、`openai_gateway_response_handling.go`、`usage_log_repo_*` | 已实现 |
| #5851 / #8914 | 渠道 Fast / Flex / Ultrafast 倍率 | `billing_service.go`、`channel_repo_pricing.go` | 已实现 |
| #6089 / #6109 | 分时倍率仅工作日；模型广场显示分时倍率 | `channel_time_pricing.go`、`PlazaModelPricingTable.vue` | 已实现 |
| #6700 / #6969 | 账号统计与结算共用 `pricingAt`；高峰配置非法返回 400 | `account_stats_pricing.go`、`admin_group.go` | 已实现 |
| #7412 | 推理强度独立计价倍率 | — | 未实现 |
| #8825 | `pricing.override_file` 中 DeepSeek 显式价 | — | 本项目无该运行面；分组/渠道显式价已不叠加峰谷倍率 |

## 平滑升级

- 迁移 265、266、267 只追加列。布尔与计数列为 `NOT NULL` 常量默认值，PostgreSQL 11+ 只改元数据；价格与倍率列可空，CHECK 以 `NOT VALID` 添加，不扫描旧行。
- 默认值保持旧行为：不强制档位，Fast 按原价，超限降档，无 12h 单价时沿用缓存写入价，倍率为空时沿用默认 2× / 0.5× / 模型 Ultrafast 价卡。
- 旧节点不写 30m/12h 列，数据库默认 0，结算按聚合缓存写入价。新节点在两桶之和不等于聚合时同样回到聚合价。
- API Key 鉴权快照版本升到 v29，旧快照失效后重新加载新分组字段。

## 性能

- 分组档位判断只读请求 context 中已加载的分组，不新增查询。
- 30m/12h 用 gjson 在已解析的 usage 对象上读取两个字段；不一致时直接放弃分桶。
- 渠道倍率在已解析的价格对象上做常数时间覆盖。
- 免费 Fast 仅在命中时多算一次 Standard 价格，复用同一价格解析结果，不重复访问仓储。
- 模型广场只透传已缓存的渠道分时配置，前端格式化摘要。上游的广场服务重写和逐请求价格计算未采用。
