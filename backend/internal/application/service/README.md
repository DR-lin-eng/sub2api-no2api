# Application Services

本包是现有业务兼容层，集中保存应用端口、核心用例和跨模块编排。package 名仍为 `service`，以保持现有构造器和调用方稳定。

## 文件索引

| 前缀 | 职责 |
| --- | --- |
| `account*`, `admin_account*`, `admin_group*`, `admin_user*` | 账号与管理用例 |
| `auth*`, `oauth*`, `token*`, `totp*` | 身份、会话和凭据刷新 |
| `gateway*` | Anthropic/Claude 通用网关请求、调度、转发和计费 |
| `gateway_systemone.go`, `account_test_service_typesafe.go` | TypeSafe 原生非流式转发与账号测试，复用完整账号出口和可靠计费 |
| `openai*` | OpenAI/Codex/Responses/Images/WS 管线 |
| `opencode_go.go`, `model_routed_providers.go` | 按模型选择上游协议的多协议 API Key 平台（OpenCode、Command Code、Cline）：默认 base URL、协议规则、协议收敛与测试模型；Cline 只走 Chat Completions |
| `vertex_locations.go` | Vertex location 到 API 主机映射（global、us/eu 区域端点、单区域）；Gemini 账号多区域按模型区域表回落 global，并给出多区域默认价倍数（`pricing.vertex_multi_region_price_multiplier`，由 `upstream_price_factor.go` 作用于默认价 token 费用） |
| `openai_images_chatgpt*`, `setting_openai_images_mode.go` | 默认 App 生图与验证、上传/下载、SSE/topic 恢复和旧版回退；见 [协议与开关](../../../../docs/CHATGPT_APP_IMAGES.md) |
| `openai_lenovo_attribution.go`, `setting_openai_auxiliary.go` | 独立 OAuth 证明/Lenovo 开关、账号持久归因 CAS 与有界后台获取；见 [设备请求](../../../../docs/codex/oauth-device-requests-20261115.md) |
| `openai_oauth_auth_context.go` | OAuth 个人/工作区套餐连续性、access-token exp 与凭据期限；见 [桌面请求对照](../../../../docs/codex/desktop-request-alignment.md) |
| `openai_usage*` | OAuth 调用触发的后台额度 WS、10 分钟活跃窗口、快照校验、详细用量与缓存；见 [用量说明](../../../../docs/OPENAI_USAGE.md) |
| `openai_request_set_patches.go` | 大 JSON 的多项普通 set 局部改写与一次拼接，保留 sjson 回退路径 |
| `openai_capacity_retry.go` | 请求级容量错误的 HTTP/SSE/WS 等待提示解析；有限数值先限幅，沿用现有重试预算 |
| `openai_capacity_model_cooldown.go` | 容量错误的显式模型级自定义规则；只匹配真实错误字段，沿用当前规则命中后的换号与持久化失败隔离 |
| `openai_auth_recovery.go`, `openai_tls_handshake_recovery.go` | OAuth 401 刷新候选分类；刷新后的已知主体由 `openai_chatgpt_headers.go` 与 token provider 核对，变化时终止当前轮次重放；普通 HTTP Responses 的 TLS 握手超时恢复、请求发送追踪及单次重试边界 |
| `openai_oauth_body_compression.go`, `openai_oauth_compression_recovery.go` | OAuth HTTP 默认 zstd 压缩，以及裸 400/显式编码 415 的请求级单次兼容恢复；每个新请求仍默认压缩，保留完整输入、身份和安全重放边界 |
| `openai_http200_stream_recovery.go`, `openai_http200_json_error.go`, `openai_responses_error_event.go` | HTTP 200 通用失败的安全单次恢复、JSON 错误惰性适配和输出后断流的 Responses 终止事件；保留已输出数据及 zstd 协商状态 |
| `openai_ws_size_recovery.go` | 内嵌图片/大 JSON 请求发送前的 HTTP 选路、1009/断连后一次安全回退与完整历史重放边界 |
| `openai_ws_image_compression.go` | 有界内嵌图片扫描、Alpha/EXIF 安全策略、JPEG 阶梯压缩、双预算 WS 路由准备和字符串化工具输出兼容 |
| `openai_ws_fallback_response.go` | WS 终止错误的 HTTP/SSE 映射、1009 大小限制提示与已提交响应保护 |
| `openai_ws_non_streaming*.go` | HTTP 非流式请求的有界 WS 输出聚合、终态校验，以及预热模式下可安全重放的临时 5xx HTTP 恢复 |
| `openai_live*` | Codex CLI/旧 Desktop Live、Sideband 控制、分钟结算和持久恢复 |
| `gemini*`, `grok*`, `antigravity*`, `bedrock*` | 各上游协议适配与重试 |
| `scheduler*`, `channel*`, `ratelimit*`, `concurrency*` | 调度、通道和并发控制 |
| `model_plaza_health_service.go` | 可选的模型广场健康快照。Worker 按分钟协调短窗口，六小时趋势单独降频，API 专用节点从 Redis 同步 |
| `billing*`, `usage*`, `pricing*`, `subscription*` | 计费、用量和订阅 |
| `media_studio*`, `model_attribute*`, `multimodal_media*`, `video_balance_hold*` | 媒体配置/预估、编译模板属性、有界媒体协议与视频冻结编排；浏览器历史不入服务端存储 |
| `payment*`, `batch_image*` | 支付应用编排与批量图片任务；支付方式启停统一依据服务商实例和支持类型，见 [支付配置](../../../../docs/PAYMENT_CN.md) |
| `ops*`, `audit*`, `content_moderation*` | 运维、审计和内容策略 |
| `setting*`, `notification*`, `backup*` | 配置、通知和维护用例 |
| `proxy_auto_assignment*`, `proxy_health*` | 代理池强制均衡分配、定期测活和失活迁移 |
| `oauth_model_sync_service.go` | OpenAI OAuth 实时模型能力快照与定时同步 |
| `timing_wheel_service.go` | 基于 Go 标准库的后台时间轮，每秒推进一次。取消或替换任务后，正在执行的旧回调不会再次注册 |
| `oauth2_provider.go` | 管理员控制的 OAuth2 客户端、PKCE 授权码、token 校验与 userinfo |
| `cluster*` | 稳定节点身份、心跳清单、任务租约、就绪门禁与串行版本发布 |
| `wire.go` | application provider 集合 |

### 核心拆分索引

| 文件组 | 职责 |
| --- | --- |
| `content_moderation.go` | 内容审核常量、传输模型、端口和服务状态 |
| `content_moderation_typesafe.go` | 可选 TypeSafe `/v1/systemone` 文本审核引擎（`engine=typesafe`，默认 `openai`） |
| `content_moderation_engine_profiles.go` | 双引擎独立配置：平铺字段始终等于当前引擎（旧版本回滚可读），`engine_profiles` 保存另一引擎草稿；按请求 `engine` 切换/测试，日志写入 `engine_meta` |
| `content_moderation_config_api.go`, `content_moderation_config_rules.go`, `content_moderation_validation.go` | 配置读写、默认规则和校验 |
| `content_moderation_check.go`, `content_moderation_queue.go` | 同步审核决策与异步任务处理 |
| `content_moderation_runtime.go`, `content_moderation_cleanup.go`, `content_moderation_admin.go` | 运行快照、清理和管理查询 |
| `content_moderation_client.go`, `content_moderation_key_health.go` | 上游审核 API 和密钥健康状态 |
| `content_moderation_side_effects.go`, `content_moderation_cyber_policy.go` | 命中后的账户、通知和网络安全事件处理 |
| `content_moderation_test_input.go` | 管理端测试输入和确定性评分辅助 |
| `setting_parse.go`, `setting_parse_core.go` | 持久设置默认值、解析编排与基础站点设置 |
| `setting_parse_identity.go`, `setting_parse_oidc.go` | LinuxDo、DingTalk、OIDC、OAuth 与微信身份源设置 |
| `setting_parse_features.go`, `setting_parse_gateway.go`, `setting_parse_notifications.go` | 功能开关、网关调度与通知展示设置 |
| `setting_update.go`, `setting_update_prepare.go` | 持久设置更新编排、首错顺序与跨域预处理 |
| `setting_update_core.go`, `setting_update_identity.go`, `setting_update_product.go` | 注册访问、身份源与产品默认设置写入 |
| `setting_update_gateway.go`, `setting_update_notifications.go` | 网关调度、通知与平台额度设置写入 |
| `setting_codex_simulation.go`, `setting_codex_turn_state_replay.go`, `openai_codex_turn_state_auto_replay.go`, `openai_codex_turn_state_probe.go` | Codex A/B/C 数据库覆盖、强制关闭、Turn State 手工随机池/质量同步、关注模型的可配置字符长度自动池、首次无效立即探测与 45 分钟刷新、默认走账号正常出口的 32 目标乘 4 尝试有界并发、可选专用/代理池竞速和 5 秒无限轮次恢复，以及身份密钥生成与后台同步的无 DB 热路径快照 |
| `wire_openai_gateway.go` | OpenAI gateway provider、代理库与跨实例探测锁装配及后台探测启动 |
| `api_key_group_routing.go` | API Key 有序分组候选、倍率保护过滤和请求内实际分组切换 |
| `openai_codex_request_headers.go`, `openai_codex_metadata_projection.go`, `openai_gateway_request_decode.go`, `openai_ws_handshake_compatibility.go` | OAuth 出站身份/metadata 投影、metadata 保精度解码与 WS 不可变握手身份 |
| `openai_codex_identity_plan.go`, `openai_codex_simulation_state.go` | Codex request root、per-principal 身份计划与短状态 fallback |
| `openai_codex_cache_identity.go` | 按主体与会话 root 原子固定首次 UUIDv7，会话/缓存键跨请求、重连和实例复用及有界本地 fallback |
| `openai_codex_continuation.go` | Codex continuation 分类、owner 策略、跨主体 sanitizer 与成功回写 |
| `openai_oauth_gateway_rate_limit.go` | 统一配置、按账号分桶且跨实例共享的 OpenAI OAuth RPM/burst 准入、逻辑请求去重与协议错误投影 |
| `image_independent_scheduling.go`, `setting_image_scheduling.go` | 画图模型独立候选的请求策略、持久开关和 5 秒运行时缓存；账号错误与图片限流仍由原调度链路检查 |
| `openai_request_timezone.go`, `setting_openai_request_timezone.go` | OpenAI HTTP/WS 用户环境与搜索时区替换、管理员全局开关与 IANA 目标、60 秒缓存及写后立即刷新 |
| `openai_location.go`, `setting_openai_location.go` | OpenAI OAI-Location 管理设置、账号持久化偏移、按请求生成的 10 分钟缓存偏移与 3–20 米随机精度 |
| `openai_request_integrity_observe.go` | OpenAI OAuth 兼容转换前后语义字段的只观察差异诊断 |
| `openai_chatgpt_headers.go`, `openai_codex_request_headers.go`, `openai_codex_metadata_sanitize.go` | OpenAI OAuth 凭据 principal 校验、HTTP JSON/SSE/Compact 媒体类型和证明/完整性状态的跨账号边界 |
| `openai_integrity_state.go`, `openai_oauth_proof.go`, `openai_proof_binding.go`, `openai_desktop_devicecheck.go` | 发送点 proof 生成、principal/installation/origin 状态隔离；Responses/Compact 清除旧 integrity receipt，其他既有调用面保留 Redis 原子 CAS helper；独立 Desktop DeviceCheck 注册/cookie 链 |
| `openai_quota_account_transport.go` | OpenAI quota/reset 通过账号级 HTTP/TLS upstream 的辅助请求路径 |
| `account_quality_runtime_snapshot.go` | 质量巡检私有 artifact 的非敏感请求运行画像快照 |
| `ratelimit_oauth_401_delete.go` | 网关 OAuth 401 自动删除准入、凭据 CAS 结果和运行态清理 |
| `openai_codex_remote_control_client.go` | 绑定 OAuth credential owner、安装状态与账号出口的 native controller client 工厂 |
| `openai_codex_remote_control_store.go` | Codex Remote Control enrollment token 的账号级加密持久化适配 |
| `openai_gateway_forward.go`, `openai_gateway_forward_routing.go`, `openai_gateway_forward_payload.go` | Responses 的入口编排、协议分流、请求改写和图片计费参数 |
| `openai_gateway_forward_http.go`, `openai_gateway_forward_ws.go` | HTTP 尝试与 WS 重连。各路径管理自己的重试预算，WS 回退时交还可供 HTTP 重放的请求 |
| `openai_gateway_stream*.go`, `openai_gateway_response_*.go` | SSE 读取、事件处理和首次输出暂存，非流式聚合与共享的用量解析 |
| `sse_stream_pump.go`, `sse_scanner_buffer_pool.go` | 上游 SSE 读取泵与 64 KiB scanner 缓冲池。泵交接事件和缓冲所有权，调用方管理 HTTP body、计时、排水与结算 |
| `openai_ws_forwarder_ingress*.go` | 下游 WS 的首帧、HTTP 桥接、池化租约、请求续链与逐轮转发 |
| `openai_ws_forwarder_v2*.go` | HTTP 转上游 WS 的握手、发送、响应读取与输出收尾 |
| `openai_account_scheduler*.go` | 账号选择入口、粘性会话、负载排序/槽位、额度与成本信号、配置和指标 |
| `account_capabilities.go`, `account_model_mapping.go`, `account_upstream_endpoints.go`, `account_quota.go`, `account_retry_policy.go` | 账号能力、模型映射、上游端点、配额窗口及重试配置的读取规则 |
| `gemini_messages_forward.go`, `gemini_native_forward.go`, `gemini_messages_request_conversion.go`, `gemini_compat_response.go`, `gemini_upstream_error_policy.go` | Gemini Messages 与原生入口的转发、协议转换及共享错误策略 |
| `ratelimit_service.go`, `ratelimit_429.go`, `ratelimit_anthropic_window_state.go`, `ratelimit_gemini_quota.go`, `ratelimit_recovery.go` | 上游错误分派、429 冷却、供应商窗口状态与账号恢复 |
| `openai_responses_image_api_bridge.go`, `openai_responses_image_plan.go`, `http_upstream_profile.go` | Responses 图片/遮罩解析、共享下载与单图子请求；用户远程输入携带独立公开地址策略，管理员私网上游配置不放宽此策略 |
| `invalid_auth_abuse_limiter.go`, `cloudflare_ingress_settings.go` | 无效 API Key 来源计数、本地临时封禁，以及 Access Rule/WAF 双模式的 Cloudflare 加密持久设置与边缘端口 |

## 拆分约定

JSON patch、WS 握手快照复用及流式编解码的性能边界与 Docker 对照见 [网关性能优化](../../../../docs/GATEWAY_PERFORMANCE_OPTIMIZATION_CN.md)。

`openai_request_integrity_observe.go` 在诊断准入后捕获原始请求快照；`image_output_accounting_view.go` 为图片计数提供局部只读投影，并在重复字段时保留原路径查询语义。WS JSON 修复/校验状态由 `openai_sse_json_documents.go` 管理，envelope 的持久身份字符串独立保存。

按状态和生命周期确定职责。路由阶段产生协议选择，改写阶段交给传输已准备的请求，传输管理本次尝试的连接和重试。SSE 的提交状态仅属于当前上游尝试。原生 WS 的模型继承和租约属于会话，事件计数、临时缓冲与用量属于单轮。使用这些阶段本身的输入和结果接续流程。新增独立功能优先在 `modules/<domain>` 建立自己的接口和实现。

本包禁止导入 `internal/infrastructure/repository`；例外只能在 lint 配置中显式记录并附迁移原因。

Codex manifest 的显式管理员模型映射投影归属 `openai_codex_models_mapping.go`；不修改共享缓存、不启用 pinned 聚合前置。WS 逐轮分组价格刷新与混合版本 TPS 行为见 [本轮同步审查](../../../../docs/UPSTREAM_SYNC_20261008.md)。

OAuth 历史 `web_search_call` 的缓存搜索声明由 `openai_oauth_web_search_history.go` 负责；标准/Lite、HTTP/WS、compact/API-key 隔离和工具链修补分支见 [2026-10-09 同步记录](../../../../docs/UPSTREAM_SYNC_20261009.md)。

GPT-6.1 Sol 的订阅模型长上下文豁免由 `openai_subscription_long_context.go` 判断实际凭据与发送模型，通过 `CostInput.DisableModelLongContextPricing` 接入既有计费流程；自定义价格区间保留。分组展示译文由 `group_i18n.go` 规范化，HTTP 输出负责语言选择。同步和回退证据见 [2026-10-12 同步记录](../../../../docs/UPSTREAM_SYNC_20261012.md)。

`subscription_progress.go` 保存订阅进度值；名称译文仅作为不序列化的输出参数从已加载分组带到 handler，单条与批量用户进度保持同一语言规则，不增加数据库查询。

`payment_confirmation.go` 拥有回调校验、同实例上游确认和原子收款转换；`payment_recovery.go` 按订单 `expires_at` 管理固定恢复窗口与迟到支付审计，已收款重试由 `payment_fulfillment.go` 幂等履约。`payment_order_updates.go` 限定下单完成/失败只修改未收款的待支付订单，查单不再写入履约锁版本。`payment_refund_claim.go` 同事务认领退款、扣减实际到账余额或调整订阅，普通退款不足额则回滚，显式强制退款保留可用余额扣减；`payment_refund_credit.go` 从使用记录追溯活动膨胀额度。`payment_refund.go` 将 pending 扣减凭证和状态同事务保存，成功不重复扣减，失败同事务归还；被撤销的订阅通过既有订阅 owner 恢复。旧审计读取、混合版本退款管理暂停与回退前结清要求见 [2026-10-16 同步审查](../../../../docs/UPSTREAM_SYNC_20261016.md)。

`payment_provider_budget.go` 在创建事务中锁商户并按最终报价硬性准入，金额/UTC 占用规则复用 payment 模块。`affiliate_refund.go` 定义窄返利追回端口；退款成功、历史实际返利比例追回和审计共享事务，已转出部分记返利欠额。`admin_api_key_legacy_scopes.go` 将旧版密钥的可编辑权限绑定到原密钥摘要，不更换集成使用的值；`admin.redeem.secrets` 是独立显式授权，具体边界见 [Admin API](../../../../docs/ADMIN_API.md)。

临时不可调度的可选规则范围由 `temp_unsched_scope.go` 选择；重试耗尽、Bedrock 和 token 计数透传调度器使用的模型键。`openai_responses_input_rejection.go` 只识别转换后结构化 input 的明确类型拒绝，Chat 回退保留原始开始时间。冻结差异、滚动升级启用顺序和新缓存能力的专项边界见 [2026-10-13 同步审查](../../../../docs/UPSTREAM_SYNC_20261013.md)。

`apicompat_config.go` 将可配置输出下限带入现有协议转换；`gateway_anthropic_credentials.go` 在原生 Anthropic 构造器和 token 计数入口检查凭据协议。`gemini_vertex_token_error.go` 保存固定 token 端点的明确 SA 失效分类，错误策略结果只在同一次响应内复用。`billing_gemini_argon.go` 与 `pricing_antigravity_aliases.go` 分别保存 Argon 回退价和模型别名规范化。升级、端点发现与未关闭子项见 [2026-10-15 同步审查](../../../../docs/UPSTREAM_SYNC_20261015.md)。

`gemini_compat_thinking.go` 管理兼容入口的档位与历史思考清理；实际转发配置决定用量展示。`openai_model_retirement.go` 复用当前映射链检查 ChatGPT 退休目标，`openai_responses_created_at.go` 仅修补普通兼容出口缺失时间戳。搜索模拟的共享 gate/writer 保留完整账号出口；详见 [本轮增量审查](../../../../docs/UPSTREAM_SYNC_20261016_FOLLOWUP.md)。

`gemini_messages_stream.go`、`gemini_native_stream.go` 和 `gemini_stream_client_abort.go` 分别维护 Messages/Native SSE、请求内写失败和下游取消后的累计用量保留；Chat 保持已支持的图片 Markdown，并只对中断路径按成功写出数计图。`image_storage.go` 继续通过既有 public-destination HTTP 端口下载结果，拒绝声明、嗅探均非图片的内容。缓存专有用量、性能、升级和关闭边界见 [2026-10-19 同步审查](../../../../docs/UPSTREAM_SYNC_20261019.md)。

`gateway_forward_compat_stream.go` 和 `gateway_forward_compat_idle.go` 管理 Anthropic 兼容流的字节级扫描、阻塞读取超时和断连后最终用量；`account_quota_support.go`、`request_metadata_single_account.go` 分别维护 service account 配额类型和请求内延迟单账号探测。Gemini 图片权限、工具 schema 和关闭台账见 [2026-10-22 同步审查](../../../../docs/UPSTREAM_SYNC_20261022.md)。

`billing_grok_fast.go` 持有 Grok 4.7 Fast 的明确 ID 与内置兜底价；捆绑快照使用本项目已支持的显式长上下文字段。两个 Fast ID、边界与价格优先级见 [#8170 同步记录](../../../../docs/UPSTREAM_SYNC_20261022_PR8170.md)。

`grok_model_catalog.go` performs strict Grok catalog parsing and computes a source fingerprint. It reuses modelcatalog persistence and the existing OAuth model worker. Detail diagnostics are pure; `openai_compat_tool_model.go` enforces mapped Sol/Terra tools on Responses-capable paths. See [2026-10-27 sync](../../../../docs/UPSTREAM_SYNC_20261027.md).

Claude 指纹的 UTF-16 前缀、Gemini fileData 计图、DeepSeek Pro/缓存读取、OpenCode 角色、模型广场固定价及上传完整性见 [2026-10-28 同步记录](../../../../docs/UPSTREAM_SYNC_20261028.md)。非流式畸形工具调用复用有界 collector 并返回明确 502；没有替换既有调度与可靠结算。

`api_key_auth_lookup.go` 拥有 API Key 入口查找；`api_key_auth_bloom.go` 在本地鉴权缓存之后、Redis L2/数据库之前预筛不存在的凭据，维护有界后台预热与回退计数。共享位图只用于否定判定，可能存在时仍走完整鉴权。

`multimodal_ark_cancel.go` 在方舟原生 DELETE 前查询并结算或释放冻结，`multimodal_video_token_billing.go` 保存渠道 token 模式视频的预估与按实际 token 缩放结算；`gemini_cache_storage_pricing.go` 保存默认关闭的显式缓存存储预收与内置单价；`model_routed_provider_balance.go` 只读查询 Command Code/Cline 官方积分余额。

`gemini_declared_models.go` 对原生模型元数据复用单次账号读取；Gemini 可配置同号重试、渠道平台维度合并和 OAuth 非流式终止响应聚合见 [2026-10-29 同步记录](../../../../docs/UPSTREAM_SYNC_20261029.md)。

`mcp_oauth*` owns OAuth/PKCE management authorizations and repository ports; tool schemas remain in `modules/managementmcp` and HTTP/SDK adaptation stays in transport.

图片尺寸路由由 `openai_image_size_routing.go` 持有，保留有序分组和现有调度准入；Antigravity 系统身份转换和 Responses 指令回显分别由 `antigravity_system_identity.go`、`openai_responses_instructions_echo.go` 持有。新增档位须全节点升级后启用，见 [同步审查](../../../../docs/UPSTREAM_SYNC_20261104.md)。

2026-11-07 同步的注册邮箱黑名单由 `registration_email_blacklist.go` 与 `admin_user_email_blacklist.go` 持有；
名单缓存和别名规则继续使用当前注册 owner。请求解析快照和无修改 thinking 预检分别在
`gateway_request_state.go`、`gateway_thinking_precheck.go`。`openai_account_eligibility.go` 保存当前候选准入规则，
`auth_registration_email_blacklist.go` 保存认证入口的邮箱策略钩子，避免继续扩大兼容大文件。`openai_privacy_group.go` 保存请求所属分组的
只读隐私条件，鉴权 v27 同时携带已确认的 RPM 分组。`billing_notification_worker.go` 只处理提醒，
`gateway_platform_quota_persistence.go` 留在计费 worker 内执行。共享摘要缓存的主动过期与内存边界由
`session_memory_cache.go` 管理；已有 OpenAI 兼容会话缓存继续由原 owner 管理。
关闭/暂缓边界与 Docker 证据见 [同步审查](../../../../docs/UPSTREAM_SYNC_20261107.md)。

2026-11-07 后续同步的原生 Images 2.6 请求/响应由 `openai_images_direct.go` 接入既有图片、账号出口和可靠计费 owner；`pricing_openai_defaults.go` 保存静态价卡，`openai_codex_known_metadata.go` 保存启动期 Terra 描述。Antigravity 分组额度和模型级 INTERNAL 500 仍由对应前缀持有。边界见 [后续同步](../../../../docs/UPSTREAM_SYNC_20261107_FOLLOWUP.md)。

`openai_images26_options.go` 校验 2.6 参数和安全标识；原生 Images 用量在 OAuth 与 API Key 路径共享解析。`openai_images_svg_billing.go` 分别计价参考图片与 SVG 作者，再合并到既有结算命令；计费及目录边界见 [2.6 适配](../../../../docs/GPT_IMAGE26.md)。

`account_test_image_options.go` 与 `openai_images_output_validation.go` 负责账号测试的原生 SVG/GIF 参数和有界文件校验；GIF 扫描不解压像素。`openai_images_frame_billing.go` 只在实际张数计费开启时按返回帧数累计 GIF 计费单位，并保持尺寸档位和 token 用量独立。

ChatGPT App 账号测试对 GIF 使用 App conversation 的动画意图并验证实际 `image/gif` 文件；SVG 没有 App Images 原生输出选择器，测试会在当前 probe 内静默回退到 Codex legacy Images 链路，不修改全局 legacy 设置，也不把内部回退策略写入 SSE、请求体或用户可见文案。

`openai_images_protocol_selection.go` 在发送前决定普通 OAuth 图片请求是否需要原生参数路径；API Key 与 SIWC 始终使用标准 Images。
`openai_images_chatgpt_gif.go` 统一普通 OAuth GIF API 与账号测试的动画指令和实际帧数/帧时长校验，复用现有 App 会话、出口和可靠计费；不向 App 添加原生 Images 字段。
`http_upstream_profile.go` 的 public-upload 标记供 App 参考图的有界 HTTPS PUT 使用，保持与 GET/HEAD 下载独立的方法门禁；默认 GIF 复杂度与审核参数不改变协议选路。
`openai_image_output_decode.go` 与 `openai_images_response_files.go` 规范化 SVG 文件编码并复用于账号测试/API 响应，保留图像与作者用量；GIF 帧扫描继续使用流式 Base64 解码，不解压像素。

2026-11-16 同步的配置池成员与读时到期过滤由 `scheduler_snapshot_membership.go` 所有；
`gemini_tool_call_boundary.go` 区分并行同名工具，`gemini_compat_response_format.go` 承接 Chat 结构化输出。
`openai_codex_additional_tools.go` 在统一 OAuth replay owner 保留声明 ID，
`openai_compat_terminal_account.go` 在兼容流末尾调用既有账号错误策略，
`ratelimit_bedrock.go` 保存 Bedrock 语义分类和调度模型 context。
`gateway_compat_observation.go` 与 `chat_completions_metadata.go` 保持协议观测和客户端 metadata 的小边界。
范围及混合版本限制见 [同步说明](../../../../docs/UPSTREAM_SYNC_20261116.md)。

`gemini_content_session.go` 按租户和首轮稳定内容生成 Gemini 原生请求的会话 hash，局部规范化使用保精度数值。
Hydrogen 价卡在既有 Gemini fallback owner；模型发现与前端选择器同步维护，不替换旧账号映射。

2026-11-16 后续适配的透传模型筛选由 `account_openai_passthrough.go` 接入现有调度与模型目录；
`openai_tool_schema_patterns.go` 对 OpenAI 工具 schema 执行有界局部修改，不替换 null/required 和根联合 owner。
额度观测的新鲜度由 `account_usage_openai_freshness.go` 和原 usage owner 维护。能力及混合版本边界见
[后续审查](../../../../docs/UPSTREAM_SYNC_20261116_FOLLOWUP.md)。

`billing_qwen3_input.go` 保存已核实的 SiliconFlow Qwen3 输入价卡与精确 ID 兜底匹配。
未核实美元价的 Reranker-4B 不推算；分组/渠道/动态价格及已有可靠结算继续由原 owner 持有。
已关闭的分组强制档位边界和混合版本价格顺序见 [2026-11-17 审查](../../../../docs/UPSTREAM_SYNC_20261117.md)。

`openai_gpt62_request.go` 在原生 Responses 和 Chat 兼容入口复用局部参数补丁；GPT-6.2 的目录、价卡和 Ultrafast 优惠时间边界见 [模型说明](../../../../docs/GPT6_MODELS.md)。兼容转换在终止事件保留实际 service tier，交给既有可靠结算。

`gateway_anthropic_usage.go` 合并累计缓存 TTL、provider prompt 总量与读取别名；
`gateway_usage_tokens.go` 将其投影为客户计费和账号统计共用的互斥 token 桶。
`openai_stream_read_flush.go` 仅在原性能模式下按上游 Read 合并 raw Chat 刷新；
idle timeout 沿用现有首输出安全重放与一次换号预算。范围、保留契约与升级顺序见
[2026-11-18 审查](../../../../docs/UPSTREAM_SYNC_20261118.md)。
