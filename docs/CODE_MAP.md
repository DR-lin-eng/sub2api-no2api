# Sub2API 代码地图

本文按“要改什么”组织入口，目标是在不读取整个仓库的情况下快速缩小上下文。表中路径是起点，不代表修改只限于单个文件。

需要先了解功能、页面入口或查找目录 README 时，先读 [功能总览与文档索引](FEATURES.md)。活动运营见 [活动中心](ACTIVITY_CENTER.md)，客服见 [在线客服](SUPPORT_CHAT.md)，模型能力和媒体工作区见 [自定义模型与媒体工坊](CUSTOM_MODELS_AND_MEDIA.md)。

## 一分钟定位

| 任务 | 先读 | 继续追踪 | 优先测试 |
| --- | --- | --- | --- |
| 服务启动、依赖注入 | `backend/cmd/server/main.go`, `wire.go` | 各层 `wire.go`、`server/router.go` | `go test ./cmd/server/...` |
| 新增浏览器/管理 API | `server/routes/user.go` 或 `admin.go` | 对应 handler、application service、repository | 路由测试 + handler/service 测试 |
| 修改 API Key 鉴权 | `server/middleware/api_key_auth.go` | `application/identity/api_key*`, `infrastructure/repository/api_key*` | middleware + gateway route 测试 |
| 修改 API Key 多分组路由 | `domain/api_key_group_routing.go` | `gateway_scheduling.go`, `openai_account_scheduler.go`, `repository/api_key_repo.go`, `api_key_repo_sort.go`, `features/keys/` | service fallback + repository integration + 前端 feature 测试 |
| 设置分组可用模型 | `domain/group_model_allowlist.go`, `transport/http/server/middleware/group_model_allowlist.go` | `ent/schema/group.go`, admin group DTO/page、各模型列表 handler | allowlist service + gateway admission/listing + Docker |
| 修改 JWT/管理员鉴权 | `server/middleware/jwt_auth.go`, `admin_auth.go` | `handler/auth*`, `application/identity/auth*` | auth/middleware 测试 |
| 修改管理员 Key 资源范围 | `server/middleware/admin_key_resource_scope.go`（路由目录） | `domain/adminaccess`, `application/admin/admin_resource_scope.go`, `infrastructure/repository/admin_resource_scope.go` | `routes/admin_key_resource_scope_test.go` |
| 注册邮箱黑名单与批量禁用 | `application/identity/registration_email_blacklist.go`, `application/admin/admin_user_email_blacklist.go` | admin setting/user handler、`repository/user_repo_email_blacklist.go`、`features/admin-settings/` 与 `admin-users/` | 注册/发码/邮箱 OAuth、权限、MCP 撤销集成与设置页测试；见 [同步说明](UPSTREAM_SYNC_20261107.md) |
| 修改前端登录/会话 | `frontend/src/features/auth/data/datasources/authSessionActions.ts`, `authOAuthActions.ts` | `presentation/stores/authStore.ts`, `core/networks/sessionRefresh.ts`, `core/routes/index.ts` | auth/profile + sessionRefresh + route guard 测试 |
| 修改 Claude/Anthropic 网关 | `routes/gateway.go`, `handler/gateway_handler_messages.go` | `handler/gateway_handler_messages_*`, `application/gateway/gateway*` | gateway handler + service 测试 |
| 修改 Codex Remote Control client 证明 | `modules/codexremotecontrol/` | `shared/remotecontrol/device_key.go`, `platform/devicekey/`, `gateway/openai_codex_remote_control_client.go` | JS golden、HTTP/WS challenge、本地 native 可用性与回退测试 |
| 修改 OpenAI/Codex/Responses/Decisions | `handler/openai_gateway_responses.go`, `handler/openai_decisions.go` | `application/gateway/openai_gateway_forward*`, `openai_gateway_stream*`, `openai_ws_forwarder_ingress*`, `openai_ws_forwarder_v2*` | responses/chat/WS/Decisions 的流式与非流式测试 |
| 修改 ChatGPT App 生图与旧版回退 | `application/gateway/openai_images_chatgpt.go`, `setting_openai_images_mode.go` | `modules/chatgptimages/`、admin settings DTO 与媒体工坊协议能力；见 [生图对照](CHATGPT_APP_IMAGES.md) | 新旧选路、PoW/VM、SSE/topic、上传下载、计费保留、设置与前端 + Docker |
| 进程切换、排空与重启探测 | `backend/cmd/server/main.go` | `internal/platform/graceful/`、`transport/http/server/drain/`、`shared/sysutil/` | `graceful_unix_test.go`、`VersionBadge.restart.spec.ts` |
| Grok 独立搜索与 HTTP 语音 | `handler/openai_x_search.go`、`handler/grok_voice.go` | `application/gateway/grok_voice.go`、`openai_gateway_usage.go`、`infrastructure/repository/grok_voice_owners.go` | `TestGrokVoice*`、`TestGrokHTTPRoutes*`、[升级与资源范围](reviews/upstream-sync-20261231/README.md) |
| Gemini Interactions 与 8K | `handler/gemini_v1beta_handler.go` | `application/upstream/gemini/gemini_interaction*.go`、`application/billing/billing_service_media.go` | `gemini_interactions_test.go`、`nano_banana_test.go` |
| Seedance 供应商和币种 | `modules/mediaprotocol/`、`application/billing/billing_seedance.go` | `handler/multimodal_media.go`、`application/gateway/multimodal_seedance.go`、`video_balance_hold*.go`、`features/admin-accounts/presentation/seedance.ts` | `TestSeedance*`、`TestVideoBalance*`、[调用说明](MEDIA_API.md) |
| 管理员视频生成测试 | `handler/admin/account_video_test_handler.go`、`application/accounts/account_video_test_*.go`、`application/gateway/account_video_test_gateway.go` | `features/admin-accounts/presentation/widgets/AccountVideoTestPanel.vue`、`features/admin-channels/presentation/widgets/ChannelVideoTestDialog.vue` | `TestManualVideoGeneration*`、`TestAccountVideo*`、[生成与回执](CUSTOM_MODELS_AND_MEDIA.md#管理员视频生成测试) |
| 渠道视频模型规则与备注 | `features/admin-channels/presentation/widgets/ChannelVideoRules.vue`、`application/routing/channel_video_rules.go`、`application/catalog/channel_video.go`、`application/catalog/video_limits.go`、`application/gateway/video_model_rules.go` | `application/media/media_studio.go`、`handler/multimodal_third_party_video.go`、`features/media-studio/` | `TestChannelVideoRules*`、`channelVideoRules.spec.ts`、[规则和可见性](CUSTOM_MODELS_AND_MEDIA.md#渠道视频模型规则) |
| 方舟与第三方视频互转 | `modules/mediaprotocol/video_bridge.go`、`handler/multimodal_third_party_video.go` | `application/gateway/multimodal_ark_native.go`、`multimodal_media_native.go`、`multimodal_video_proxy.go` | `TestVideoBridge*`、[调度和取片规则](CUSTOM_MODELS_AND_MEDIA.md#方舟与第三方视频互转) |
| 修改 Gemini/Antigravity/Grok | `routes/gateway.go` | `application/upstream/gemini/`, `antigravity*`, `grok*` | 平台专项 service/handler 测试 |
| Gemini Responses 历史与引用 | `application/upstream/gemini/gemini_responses_compat_service.go` | `gemini_responses_state.go`、`gemini_grounding.go`、`repository/gateway_cache_gemini_responses.go` | JSON/SSE 转发、用户与 Key 隔离、Redis 跨实例与 TTL |
| 组合账号归属与跨平台池 | `application/routing/composite_route_resolver.go` | `domain/composite_account_claims.go`、`application/gateway/composite_pool_accounts.go`、`transport/http/handler/composite_pool_attempt.go`；见[组合分组](COMPOSITE_GROUPS.md) | 声明优先级、失败排除、渠道/配额、粘性与槽位释放 |
| Ollama Cloud 平台与定价准入 | `domain/account_ollama_cloud.go` | `application/admin/admin_ollama_pricing.go`、`application/gateway/ollama_pricing_admission.go`、`application/billing/ollama_model_pricing.go`、`features/admin-accounts/` | 三协议、已知/未知价卡、额度与监控迁移 |
| 修改模型列表 | `application/gateway/gateway_model_catalog.go` | `transport/http/handler/gateway_handler_models.go` | 组合组读取次数、模型映射、OAuth 快照与白名单 |
| 模型广场视频展示 | `application/routing/channel_plaza_media.go`、`application/catalog/multimodal_models.go` | `handler/model_plaza_handler.go`、`features/model-plaza/` | `TestPlazaVideo*`、`TestModelPlazaExclusiveVideoVisibility`、`ModelPlazaWorkbench.spec.ts` |
| 修改专属倍率 | `application/billing/user_group_rate_resolver.go` | `application/admin/admin_user.go`、`application/admin/admin_group.go`、`infrastructure/repository/user_group_rate_repo.go` | 事务回滚、跨节点事件、WS 逐轮与余额和订阅对账 |
| 修改账号调度 | `application/gateway/gateway_scheduling*.go`, `openai_account_scheduler.go` | `infrastructure/repository/scheduler*`, `concurrency*` | scheduler、并发、失败切换测试和 benchmark |
| 工作区失效联动停用 | `application/protocol/openai_team_linked_error.go` | `ratelimit_oauth_401_delete.go`、`repository/account_repo_workspace_revocation.go`、`features/admin-settings/` | 开关/清理顺序单测、跨分组与影子/并发工作区变更/原子 outbox 集成测试、设置页 Vitest |
| 修改代理自动分配/测活迁移 | `application/admin/proxy_auto_assignment.go`, `application/proxy/proxy_health_service.go` | `infrastructure/repository/proxy_auto_assignment_repo.go`, `features/admin-proxies/` | service/handler + repository integration + admin-proxies Vitest + Docker |
| 修改管理端账号筛选/额度快照/重置卡 | `transport/http/handler/admin/account_list.go`, `account_handler_list_lite.go`, `openai_oauth_quota.go`, `infrastructure/repository/account_repo_list.go` | `application/admin/admin_account.go`, `application/accounts/account_usage_service.go`, `openai_quota_rate_limit_snapshot.go`, `frontend/src/features/admin-accounts/` | handler/repository 分页筛选与批量重置测试 + OpenAI quota/usage service 测试 + admin-accounts Vitest + Docker |
| OpenAI 自动重置卡与触发窗口 | `domain/openai_quota_auto_reset.go`、`application/upstream/openai/openai_quota_auto_reset.go` | admin 配置校验、scheduler 信号/暂停、repository 游标/受管状态、`features/admin-accounts/` | 窗口/取消/幂等/race + 真实索引与旧表单写入集成 + Docker 升级回退 |
| 修改 OpenAI 实时额度/详细用量 | `application/upstream/openai/openai_usage_push.go`, `openai_usage_details.go`, `transport/http/handler/admin/openai_usage.go` | `openai_usage_push_protocol.go`, `openai_usage_http.go`, 前端 `admin-accounts` usage 组件；见 [用量说明](OPENAI_USAGE.md) | WS 连接/断连/身份/漏消息、HTTP 查询/分页/批量、前端生命周期 + Docker |
| 新增账号巡检/质量监控 | `application/accounts/account_inspection.go`, `application/accounts/account_quality_monitor.go`, `transport/http/handler/admin/account_inspection_handler.go` | `usage_log_repo_stats.go`, `cmd/server/wire.go`, `frontend/src/features/admin-account-inspection/` | service/handler + account probe/group-switch tests + repository hourly stats + feature Vitest |
| OAuth 账号模型能力同步 | `application/upstream/openai/oauth_model_sync_service.go`, `application/gateway/openai_model_mapping.go` | `upstream_models.go`, `account_repo_extra.go`, `scheduler_cache.go`, `deploy/config.example.yaml` | service capability/scheduler tests + Docker |
| OpenAI SIWC 账号授权 | `application/upstream/openai/openai_siwc.go`, `shared/openai/siwc.go` | `repository/openai_siwc.go`, `handler/admin/openai_oauth_handler.go`, `features/admin-accounts/` | SIWC 授权、回调、刷新、HTTP/WS 契约与 Docker；见 [授权说明](OPENAI_SIWC.md) |
| 修改账号 IPv6 出口 | `modules/egress/`, `platform/egress/` | `repository/egress_repo.go`, `http_upstream.go`, `features/admin-egress/`, `deploy/docker-compose.ipv6-egress*.yml`, `deploy/ipv6-egress-sidecar.sh` | route/dialer + repository integration + Docker IPv6/6in4 sidecar + 前端 feature 测试 |
| 修改计费/余额 | `application/gateway/gateway_usage_billing.go`, `openai_gateway_usage.go`, `billing_service*.go` | `infrastructure/repository/usage_billing*`, `billing_cache*`, `channel_repo_pricing.go` | billing unit + repository integration; channel time pricing is validated/cached in `channel_time_pricing.go`; `pricing.override_file` merge/hot reload lives in `pricing_service_overrides.go` |
| 修改分组用量汇总 | `application/groups/group_usage_rollup.go` | `infrastructure/repository/group_usage_rollup_repo.go`, `usage_log_repo_group_rollup.go`, `features/admin-groups/` | rollup unit/integration + admin-groups feature tests |
| 订阅进度与剩余窗口 | `handler/subscription_handler.go` | `application/subscription/subscription_service.go`、`features/subscriptions/data/datasources/subscriptionsDatasource.ts` | `subscription_progress_test.go`、`subscription_progress_owner_test.go` |
| 修改订阅配额 | `application/subscription/` | `repository/subscription*`, middleware | subscription + gateway billing 测试 |
| 修改支付 | `internal/modules/payment/`, `frontend/src/features/billing/paymentContracts.ts` | `routes/payment.go`, payment handlers/repositories；前端 `features/billing/`, `features/admin-orders/` | provider、webhook、订单状态 + 前端 billing/admin-orders 测试 |
| 商户硬限额与退款返利 | `modules/payment/usecase/payment_provider_budget.go`, `payment_refund.go`, `affiliate_refund.go` | `modules/payment/budget.go`, `repository/affiliate_refund.go`, `features/affiliate/` | PostgreSQL 并发准入、追回/解冻/转出、成功凭证重试与欠额展示 |
| 管理密钥卡密权限 | `server/middleware/redeem_secrets.go`, `handler/admin/redeem_secrets.go` | `application/settings/admin_api_keys.go`, `admin_api_key_legacy_scopes.go`, `features/admin-settings/` | 逐出口脱敏、搜索/导出/幂等撤权、旧密钥值兼容与编辑测试 |
| 修改活动中心/抽奖 | `internal/modules/activitycenter/campaign.go`, `transport/http/server/routes/user.go`, `admin.go` | `repository/activity_center_repo.go`, `modules/activitycenter/usecase/activity_center_rewards.go`, 前端 `features/activity-center/` | activitycenter + DTO/handler 编译 + activity-center Vitest/typecheck |
| 修改数据库表 | `backend/ent/schema/` | `backend/migrations/`, repository, DTO | generate + migration/integration tests |
| 修改运行配置 | `platform/config/` | `deploy/config.example.yaml`, setting service/admin UI | config tests + 相关 service/前端测试 |
| 修改 [RASP](RASP.md) | `platform/rasp/`、`cmd/server/main.go` | `shared/pgsql/rasp.go`、`repository/http_upstream*`、`application/openaiws/`、`handler/page_handler.go`、`admin-ops/` | 三模式、PostgreSQL、出站、进程与文件边界、运维快照、Docker |
| 修改多实例节点或集群发布 | `application/cluster/` | `repository/cluster*`, admin cluster handler, `features/admin-cluster/` | cluster service/repository + handler + 页面测试 |
| 修改 Ops/审计 | `handler/admin/ops*`, `application/ops/` | `repository/ops*`, 前端 `features/admin-ops/`, `features/admin-audit/` | query/service + 前端 feature 测试 |
| 修改入口风控或 Cloudflare 封禁联动 | `application/identity/invalid_auth_abuse_limiter.go`, `application/edgeconfig/cloudflare_ingress_settings.go`, `server/middleware/ingress_reject.go` | `repository/cloudflare_ingress*`, `repository/cloudflare_waf*`, admin ops handler, `features/admin-risk-control/` | limiter + 持久密文 + Access Rule/WAF mock + Redis 状态 + 入口页测试 |
| 修改在线客服 | `internal/modules/chat/`, `handler/chat*`, `handler/admin/chat*` | `repository/chat*`, `application/supportchat/`, 前端 `features/support-chat/` 与 `features/admin-settings/` | chat service/repository + handler + 设置/前端 feature 测试 |
| 管理员渠道通知 | `modules/adminnotify/`、`handler/admin/notification_handler.go` | `repository/admin_notification_*`、`ports/balance_alert.go`、`features/admin-settings/` | 小时报告、状态变更、试发、余额信号、Redis 和 PostgreSQL 集成，见[配置说明](ADMIN_NOTIFICATIONS.md) |
| 修改管理端权限组/客服角色 | `application/settings/permission_groups.go`, `server/middleware/admin_permissions.go`, `handler/admin/permission_group_handler.go` | `settings.permission_groups` 迁移、用户角色分配、前端 `features/admin-settings/` 与 `features/auth/` | 权限组/service + middleware + 前端权限/设置测试 + Docker |
| 修改管理 MCP | `modules/managementmcp/`, `application/identity/mcp_oauth*`, `transport/http/managementmcp/` | `routes/mcp.go`, `repository/mcp_oauth*`, `features/mcp/` | OAuth/SDK、拒绝矩阵、SQL 并发、Docker 升级回退 |
| 修改 OAuth2 对外授权服务 | `application/identity/oauth2_provider.go`, `server/routes/oauth2_provider.go` | `repository/oauth2_provider_store.go`, `webassets/embed_on.go`、OAuth2/admin handler、`features/auth/` 与 `features/admin-settings/` | service + Redis store + embedded bypass + route + 授权页/设置面板测试 + Docker |
| 修改前端页面 | `frontend/src/core/routes/index.ts`, `features/<domain>/presentation/pages/` | 同 feature 的 `widgets/`, `composables/`, `stores/`, `data/datasources/` 与 `core/i18n/` | 相邻 spec + typecheck |

## 后端功能前缀

从 [应用包索引](../backend/internal/application/README.md) 选择实际 owner；网关在 `application/gateway`，调度在 `application/scheduler`。`application/service` 保留公共别名、构造器兼容与跨域组合装配。先按 owner 和文件名前缀缩小范围，再读取结构体、构造器和相邻测试。

| 前缀 | 主要职责 |
| --- | --- |
| `gateway*` | Anthropic 兼容请求解析、平台选择、转发、响应和用量 |
| `openai*` | OpenAI/Codex/Responses/Images/WS 请求与调度 |
| `gemini*`, `antigravity*`, `grok*`, `bedrock*` | 平台协议、凭据、限额和错误策略 |
| `account*`, `group*`, `channel*` | 上游账号、分组和渠道配置 |
| `scheduler*`, `concurrency*`, `priority_admission*` | 候选选择、槽位、优先级与背压 |
| `billing*`, `usage*`, `pricing*`, `subscription*` | 价格、结算、用量、余额和订阅 |
| `auth*`, `api_key*`, `oauth*`, `token*`, `totp*` | 用户身份、会话和各平台凭据 |
| `ops*`, `audit*`, `content_moderation*` | 运维指标、审计和内容安全 |
| `setting*`, `notification*`, `backup*` | 持久设置、通知和维护任务 |
| `cluster*` | 逻辑节点身份、心跳与负载采样、共享任务租约、版本就绪与滚动发布 |
| `batch_image*`, `image_task*` | 异步和批量图片任务 |
| `account_egress*`, `http_upstream*` | 已选账号出口路由、HTTP/TLS/WS 客户端接入和连接池隔离 |

同一前缀通常按 `request`, `scheduling`, `forward`, `response`, `usage`, `support` 等职责拆分。不要先打开该前缀所有文件；从公开入口函数追调用即可。

## Repository 前缀

`backend/internal/infrastructure/repository/` 保存端口实现：

| 前缀 | 主要存储/资源 |
| --- | --- |
| `account*`, `group*`, `user*`, `api_key*` | PostgreSQL/Ent 核心业务对象与缓存 |
| `usage_log*`, `usage_billing*`, `billing_cache*` | 用量写入、幂等结算队列、账务缓存 |
| `scheduler*`, `concurrency*`, `session_limit*`, `rpm_cache*` | Redis 调度和限流状态 |
| `ops*`, `audit_log*`, `channel_monitor*` | 运维聚合、审计和探测 |
| `payment*`, `subscription*`, `promo_code*`, `redeem_code*` | 商业对象 |
| `cluster*` | PostgreSQL 节点清单、runner 历史、心跳负载快照、共享任务租约与发布状态机 |
| `http_upstream*`, `proxy*`, `*_oauth_*` | 外部 HTTP、代理和凭据访问 |
| `egress_repo*` | IPv6 池、账号绑定、重叠前缀约束和调度快照失效 |

复杂 repository 按 `query`, `command`, `cache`, `batch`, `recovery` 拆分。事务边界应留在同一个公开 repository 方法内。

## HTTP 入口

| 目录/文件 | 说明 |
| --- | --- |
| `transport/http/server/router.go` | 全局中间件、嵌入式前端和路由聚合 |
| `server/routes/common.go` | 健康检查与公共入口 |
| `server/routes/auth.go` | 登录、注册、OAuth、会话 |
| `server/routes/oauth2_provider.go` | OAuth2 授权服务器、token、userinfo 与撤销 |
| `server/routes/user.go` | JWT 用户 API |
| `server/routes/admin.go` | 管理 API |
| `server/routes/payment.go` | 用户支付、回调和管理支付 API |
| `server/routes/gateway.go` | API Key 模型网关和平台别名 |
| `transport/http/handler/` | 用户、网关和通用 handler |
| `transport/http/handler/admin/` | 管理 handler |
| `transport/http/handler/dto/` | 输入输出 DTO 与实体映射 |

不要依据 README 猜完整端点。需要精确接口时直接在 routes 中搜索 HTTP 方法或路径：

```sh
rg -n '\.(GET|POST|PUT|PATCH|DELETE)\(' backend/internal/transport/http/server/routes
rg -n '"/api/v1|"/v1|"/responses' backend/internal/transport/http/server/routes
```

## 前端地图

| 任务 | 路径 |
| --- | --- |
| 应用启动 | `frontend/src/main.ts`, `App.vue` |
| 路由与访问元数据 | `frontend/src/core/routes/index.ts`, `meta.d.ts` |
| 管理功能 | `frontend/src/features/admin-*/`，各 feature 下分 `data/` 与 `presentation/` |
| 用户功能 | `frontend/src/features/keys/`, `usage/`, `profile/`, `subscriptions/`, `billing/`, `support-chat/` 等 |
| 登录和回调 | `frontend/src/features/auth/presentation/` 与 `data/datasources/authDatasource.ts` |
| 公共页与首次设置 | `frontend/src/common/pages/`, `features/setup/`, `features/channels-user/` |
| 领域组件与交互 | `frontend/src/features/<domain>/presentation/widgets/`, `composables/` |
| 跨功能 UI 与交互 | `frontend/src/common/widgets/`, `common/composables/` |
| HTTP/session 客户端 | `frontend/src/core/networks/client.ts`, `tokenStore.ts`, `sessionRefresh.ts` |
| 具体 API | `frontend/src/features/<domain>/data/datasources/` |
| 全局与领域状态 | `frontend/src/core/stores/`, `features/<domain>/presentation/stores/` |
| 类型与协议 | `frontend/src/types/` |
| 文案 | `frontend/src/core/i18n/locales/` |
| 全局与专题样式 | `frontend/src/core/themes/` |

常规追踪顺序是 `core route -> feature page/widget/composable/store -> feature datasource -> core network client -> backend route`。遇到登录失效或统一错误处理，先读 `core/networks/client.ts`、`sessionRefresh.ts` 和 `tokenStore.ts`，不要在单页重复实现拦截逻辑。

从页面直接追到对应的 feature datasource、Store 或跨功能公开入口。原 `@/api`、`@/api/admin` 和 `@/stores` 汇总导出已移除。

## 数据库与生成代码

- 只在 `backend/ent/schema/` 修改 Ent 模型定义。
- `backend/ent/` 其余大部分是生成代码，不手工编辑。
- 生产升级依赖 `backend/migrations/`；按目录 README 的版本和兼容约定新增迁移。
- Wire 源图在 `backend/cmd/server/wire.go` 和各层 `wire.go`，生成结果是 `wire_gen.go`。
- 前端生产资源由 Vite 生成到 `backend/internal/transport/webassets/dist/`，不要直接修改产物。
- [前端静态加速](FRONTEND_STATIC_ACCELERATION_PLAN.md)入口为 `internal/transport/webassets/frontend_assets.go`、`internal/application/settings/setting_frontend_assets.go`、`frontend/vite.config.ts` 与 `tools/assemble-pages.mjs`。

生成命令：

```sh
cd backend
make generate
```

## 高效检索方式

历史上游同步先读 [当前差异台账](UPSTREAM_DEFERRED_STATUS.md)，按固定 PR、净 diff hash 和 `capability_complete` 核对已有实现或明确未采用范围，再进入当前 owner；不要从旧“暂缓”文档或 Git 祖先关系推断功能状态。

先找定义，再找调用和测试：

```sh
rg -n '^func .*TargetName|^type TargetName' backend/internal
rg -n 'TargetName\(' backend/internal
rg -n 'TargetName|expected behavior' backend/internal -g '*_test.go'
```

按文件前缀缩小大型包：

```sh
rg --files backend/internal/application/gateway | rg '/openai_.*\.go$'
rg --files backend/internal/infrastructure/repository | rg '/usage_billing.*\.go$'
```

前端按页面反查 API：

```sh
rg -n "from '@/features|from '@/common|from '@/core" frontend/src/features/admin-accounts/presentation/pages/AccountsPage.vue
rg -n "adminAccountsDatasource|/admin/accounts" frontend/src/features/admin-accounts frontend/src/core/routes
rg -n 'adminAccountQueries|adminAccountActions' frontend/src/features/admin-accounts
```

跨模块导入边界见 [前端指南](../frontend/README.md)。

## 常见完整改动集合

| 改动 | 通常需要同步 |
| --- | --- |
| 新 API 字段 | DTO/mapper、service、repository、前端 datasource/type/page、兼容测试 |
| 新管理设置 | 持久设置、运行缓存/订阅、admin handler、所属 feature 的 store/page、配置说明 |
| 新数据库字段 | Ent schema、迁移、repository、备份/恢复、DTO、测试 fixture |
| 新网关协议行为 | route/handler、service 转换与上游、流式/非流式错误、计费、审计/日志测试 |
| 新平台/账号类型 | `domain/platforms.go` 清单、常量、账号模型、调度过滤、凭据、探测、管理 UI、导入导出；按模型路由的多协议平台在 `domain/model_routed_providers.go`、`application/routing/model_routed_providers.go` 与管理用例 |
| 新前端页面 | core route、feature page/widget、导航可见性、datasource、core i18n、权限和相邻测试 |

需要理解调用时序时，继续阅读 [关键请求链路](REQUEST_LIFECYCLES.md)。

TypeSafe 和 Ollama Cloud 的 System One 原生协议入口为 [独立模块](../backend/internal/modules/typesafe/README.md)，HTTP/application 编排为 `gateway_systemone.go`，平台资格和旧清单由 `domain/account_systemone.go` 处理；充值阶梯纯规则归属 [支付模块](../backend/internal/modules/payment/README.md)。升级与验证见 [专项适配](UPSTREAM_ADAPT_20261006.md)。

模型发现元数据的纯规则见 [modelcatalog](../backend/internal/modules/modelcatalog/README.md)，刷新与持久化由 `upstream_model_catalog.go` 和 `oauth_model_sync_service.go` 编排，Codex 客户端投影由 `openai_codex_models_metadata.go` 负责。

迁移入口为 `/admin/site-migration` 和 `backend/cmd/server/migrate.go`，站间协议、数据投影及合并归属见 [sitemigration](../backend/internal/modules/sitemigration/README.md)。

## 视频理解和模型发现

- [视频理解](VIDEO_UNDERSTANDING.md) 从 `transport/http/handler/openai_gateway_responses.go` 与 `openai_video_files.go` 进入。原生客户端读取走标准 Responses，服务端兼容由 `application/gateway/codex_video_read_*.go`、`shared/openaivideo/`、`application/billing/billing_inflight_estimate.go` 协作。
- [模型来源与能力](reviews/upstream-sync-20261217-followup/README.md) 从管理员分组的 `codex_models_manifest_config` 进入，经过 `application/admin/admin_group_manifest.go`，保存于分组现有模型列表 JSONB，普通目录和 Codex 目录由 `application/gateway/openai_pinned_models.go` 与 `openai_claude_catalog.go` 生成。
