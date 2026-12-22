# Billing

定价目录、渠道价格解析、分时价格、计费准入缓存、在途预留、用量任务池、记录清理、余额通知和平台额度刷盘的应用用例。

`ProviderSet` 提供本域服务，渠道读取、定时任务、聚合报表、限流回源和邮件发送通过消费方小接口或 ports 注入。`BillingDeps` 与 `PostUsageBillingParams` 表达一次结算所需的快照，账号最后使用时间更新通过小接口协作。

`SubmitBilling` 等待仓储确认或任务退出，已入内存队列的任务仍可能因进程中断而丢失。`user_group_rate_resolver.go` 优先读取请求或 WS 轮次已知倍率，兼容路径只缓存专属倍率或无覆盖状态。

持久账务和幂等结算使用 `ports.UsageBillingRepository`；用量池继续使用有界排队、背压和原有同步兜底。日志批处理失败继续同步写入，超时窗口耗尽时建立新的独立窗口。数据库、Redis 与可恢复队列实现不在本包。

`user_platform_quota_flusher.go` 拥有脏集批次、失败重入队和刷盘指标。定时器通过 `QuotaFlushScheduler` 绑定同一时间轮，保留 Redis 绝对值快照写入与原开关语义。

跨渠道、网关与定价的组合测试暂留兼容门面包，定价和配额的独立单元测试位于本目录。

统一费用入口保留在 `billing_service.go`。`billing_service_fallback.go` 和 `_pricing.go` 管理回退价卡与查询，`_tokens.go`、`_cache.go`、`_tier.go` 和 `_policy.go` 处理令牌、缓存、档位及长上下文。按次和多媒体计算分别见 `_request.go` 与 `_media.go`。

Nano Banana 3 的分辨率单价在 `billing_service_media.go`，离线 token 价格在 `billing_service_fallback.go`。显式 8K 组价可以为零，未设置时回退到模型单价。

`billing_seedance.go` 保存两地官方在线推理价格。与 `billing_cny_pricing.go` 共享国产模型币种设置，参考价按 720p 无视频输入展示。网关按已选账号映射后的型号、实际分辨率和输入类型定价。币种和预估 token 数随冻结记录持久化，详见[计价说明](../../../../docs/CUSTOM_MODELS_AND_MEDIA.md#seedance-价格和币种)。
