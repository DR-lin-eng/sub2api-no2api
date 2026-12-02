# 历史暂缓项补齐 A1（2026-12-01）

本轮重新核对此前登记为 `capability_complete=false` 的小型上游 PR，按当前分层补齐缺失能力，或确认当前 owner 已覆盖。机器台账见 [UPSTREAM_PRS.json](../diagnostics/upstream-deferred-reopen-20261201/UPSTREAM_PRS.json)，对同 PR 的 `capability_complete` 生效。

## 能力与归属

| 上游 PR | 能力 | 当前 owner | 状态 |
| --- | --- | --- | --- |
| #6473 | OpenAI 流在成功终态事件边界收尾，不等待传输 EOF | `openai_gateway_response_handling.go`、`openai_gateway_passthrough.go` | 已实现 |
| #6542 | 本地准入拒绝返回 `gateway_queue_full` / `gateway_concurrency_limit` code | `transport/http/handler/concurrency_error_response.go`、`gateway_handler_errors.go`、`stream_error_event.go` | 已实现 |
| #7304 | 有模型映射时，上游返回的任意模型名都改回客户端公网模型 | `openai_gateway_response_handling.go`、`openai_gateway_request_body.go`、`openai_gateway_chat_completions_raw.go` | 已实现 |
| #7361 | `simple_mode.auto_create_default_groups` 控制简易模式启动补分组 | `platform/config`、`infrastructure/repository/ent.go` | 已实现 |
| #7294 | 窄屏顶栏保留模型广场图标入口 | `AppHeader.vue` | 已实现 |
| #7395 | 使用密钥对话框的 Codex 配置补齐 `/v1`，Claude 配置用根地址 | `UseKeyDialog.vue` | 已实现 |
| #6320 | 选号时清理本机账号级阻断 | `ratelimit_service.go`、`temp_unsched.go` 的显式清理入口 | 复用当前实现；不移植按快照 fail-open 清理 |
| #7308 | 非 GPT 模型去掉 GPT 身份声明，避免 Antigravity 429 | `shared/antigravity/system_identity.go` | 复用当前实现 |
| #7540 | 硅基流动 Qwen3 Embedding/Reranker 兜底价 | `billing_qwen3_input.go` | 复用当前实现 |
| #7613 | Free Fast 缺 Standard 价时保留用量行 | `openai_gateway_usage.go` | 复用当前实现 |

## 不直接移植的部分

- #6320：调度快照可能落后于本机刚写入的阻断。上游在快照无冷却时清除本机阻断，会让刚 429 的账号在快照刷新前被重新选中。本项目保留由限流、管理员操作和 token 刷新显式清理的 owner。
- #7540：上游用子串匹配，并给国际站未上架的 Reranker-4B 折算价格。本项目沿用精确 ID 白名单，未知档位不猜价。

## 平滑升级

- 错误 code 只在本地准入拒绝时新增字段，HTTP 状态、`type` 和 `message` 不变；其它错误保持原格式。旧节点不输出 code，客户端按 `type` 处理的逻辑不受影响。
- `simple_mode.auto_create_default_groups` 默认 `true`，与旧行为一致。设为 `false` 只跳过启动补分组，不删除已有分组，管理员并发补齐照常执行。
- 模型名改写只影响配置了模型映射的请求；无映射或映射前后同名时不改写。

## 性能

- 成功终态后立即关闭上游 body，避免中继保持连接时请求槽位和 goroutine 一直占用。
- 模型改写先检查事件中是否有 `"model"` 键，没有就不做 JSON 校验和解析；有的事件只读写 `model` 和 `response.model` 两个字段。
- 准入 code 是常量，不增加分配或查询。

## 验证

Docker `golang:1.26.11-alpine` 运行 `go test -tags=unit` 覆盖 `application/service`、`transport/http/handler`、`infrastructure/repository`、`platform/config`。Docker `node:22-alpine` 和 pnpm 11.17.0 运行前端 `typecheck` 与 keys/layout 相关 `vitest`。

## A2 追加（14 项）

| 上游 PR | 能力 | 当前 owner | 状态 |
| --- | --- | --- | --- |
| #7303 | 上游 body 关闭先取消本次尝试再关闭，早关不污染复用连接 | `infrastructure/repository/http_upstream.go` | 已实现 |
| #7811 | Codex manifest 显式 `service_tiers: null` 改为 `[]` | `openai_codex_models_service.go` | 复用当前实现 |
| #8287 | `gateway.max_same_account_retries_gemini` 可配置 | `config_gateway_types.go`、`gemini_messages_compat_service.go` | 复用当前实现 |
| #8352 | 最后管理员降级、禁用、删除返回 400 | `admin_user.go` | 复用当前实现 |
| #8373 | 模型清单刷新在 singleflight 内复查缓存 | `openai_codex_models_service.go` | 复用当前实现 |
| #8390 | 渠道保存保留 web search 平台维度 | `channel_service.go` | 复用当前实现 |
| #8837 | 调度元数据保留 `openai_capabilities` | `scheduler_cache.go` | 复用当前实现 |
| #8962 | Grok 媒体编辑多源图与校验错误 | `grok_media_request_adapter.go` | 复用当前实现 |
| #8736 | 账号模型白名单通配符 | `account.go`、`ModelWhitelistSelector.vue` | 保留本地 `*` 前缀匹配，不采用上游拒绝通配符 |
| #8596、#8598 | 仅上游测试改动 | - | 不适用 |
| #8610 | 请求体内存预算 1 GiB 限制 | - | 不适用：本项目无该运行面 |
| #8790 | 其他平台的渠道 web search 开关 | `channelProviders.ts` | 不适用：渠道开关只覆盖 anthropic/openai |
| #7473 | 跨平台分组 Codex catalog | `openai_codex_models_service.go` | 不适用：manifest 按选中账号代理 |

#6254（可配置图片冷却）、#6590（catalog 搜索能力）、#9085（OpenCode UA，需与现有 OpenCode owner 对齐）转入 B 批。

#7303 每次 `Read` 增加一次无竞争互斥锁，用于保证 `Close` 不与阻塞读并发关闭底层连接；调用方 context 不被取消，计费分离 context 与重试不受影响。完整读完的响应仍复用 keep-alive 连接，HTTP/2 单流关闭不影响同连接其他流。

A2 的审查修复：图片 SSE 错误与 OpenAI/Grok `count_tokens` 准入错误也带 code；图片等待队列已满返回 `gateway_queue_full`，等待超时返回 `gateway_concurrency_limit`；Compose 传入 `SIMPLE_MODE_AUTO_CREATE_DEFAULT_GROUPS`，未设置时传空值，不覆盖 YAML 配置。

## B1 追加（3 项）

| 上游 PR | 能力 | 当前 owner | 状态 |
| --- | --- | --- | --- |
| #7448 | Gemini 传输层错误换号，不再同账号退避重试；持久故障临时摘除账号 | `gemini_upstream_transport_error.go` | 已实现 |
| #7442 | 图片 API Key 账号余额不足：冷却 `openai:image_generation` 5 分钟并换号，耗尽返回 402 `insufficient_balance` | `openai_images_balance.go`、`openai_gateway_support.go` | 已实现 |
| #7609 | 客户端断开统一 499，纯客户端取消不记 Ops 上游错误 | `failover_loop.go`、`ops_error_logger.go`、`openai_upstream_transport_error.go` | 已实现 |

#7448 去掉同账号退避后，传输故障的最坏延迟从多次退避缩短为一次换号；冷却分类复用本地共享的传输错误分类器。#7442 余额识别复用 `isUpstreamInsufficientBalanceError`，池模式账号不冷却，开启余额不足自动禁用时沿用现有禁用路径。#7609 的 googleapi 499→`CANCELLED` 映射本地已有，未重复修改。

## B2 追加（3 项）

| 上游 PR | 能力 | 当前 owner | 状态 |
| --- | --- | --- | --- |
| #7380 | Anthropic 上游真实返回 usage（含显式 0）时，Chat Completions 流无论 `stream_options.include_usage` 都转发用量块 | `gateway_forward_as_chat_completions.go`、`openai_gateway_chat_completions_anthropic_native.go` | 已按本地契约实现 |
| #7427 | 非高级调度路径按 `previous_response_id` 命中持有账号；决策回填选中账号和 `session_hash` 粘性层 | `openai_account_scheduler.go`、`openai_gateway_scheduling.go` | 已按本地契约实现 |
| #7526 | 透传账号模型发现补充默认 OpenAI 模型 | `gateway_service.go` 的 `GetAvailableModels` | 当前 owner 已覆盖 |

#7380 的用量归一化本地已有，只补“是否收到 usage”判断；客户端显式 `include_usage=true` 而上游缺 usage 时仍返回用量块，不照搬上游去掉该块的行为。#7427 复用高级调度器的请求兼容校验（隐私、运行期封禁、代理隔离、模型/渠道、能力、利润门）和传输校验，并按 CLIProxyAPI 池有效并发取槽；校验在取槽前完成，低优先级请求的单次槽位探测不会耗在不可用的持有账号上，任一失败直接回落负载均衡；只在请求带 `previous_response_id` 时多一次状态存储查询，不分配调度运行期统计。

## B3 追加（2 项）

| 上游 PR | 能力 | 当前 owner | 状态 |
| --- | --- | --- | --- |
| #7615 | Codex WS 换上下文窗口（`window_id` 变化）时断开 `previous_response_id` 链，不再推断上一窗口锚点 | `openai_ws_forwarder_ingress.go`、`openai_ws_forwarder_payload.go` | 已按本地契约实现 |
| #7643 | Antigravity 兼容流首个内容前发送 SSE 注释 ping，避免客户端空闲超时 | `antigravity_gateway_compat_stream.go`、`antigravity_gateway_compat_stream_session.go` | 已按本地契约实现 |

#7615 的 `window_id` 在指纹/元数据清洗之前从客户端原始负载读取，只在每轮多一次 gjson 读取。#7643 发送 ping 即提交 HTTP 200，此后失败不能换号，所以只在首个内容 15 秒仍未到达时才发送；15 秒内的空流、读错误仍按原逻辑换号。最长等待 2 分钟，防止只有注释的上游流无限占用槽位。`gateway.stream_keepalive_interval=0` 同时关闭该行为，升级无需改配置。

## B4 追加（2 项）

- #6434：HTTP/SSE 入口经 WSv2 转发时，客户端断开后上游读取改用 `context.WithoutCancel` 继续排空，预算为一次 read timeout；终态前断开返回 `ClientDisconnect`，不做 HTTP 回放、不换号，handler 照常结算已排空用量，已取消请求只标 499。
- #7038：OAuth 账号最终上游模型为 `gpt-5.5` 时，在最终上游请求边界删除 Responses Lite 头和 `client_metadata` 标记；入口请求不变，failover 到原生 Lite 账号仍保持 Lite。

## B5 追加（2 项）

- #7579：Claude Code only 分组配置了降级分组时，`/v1/chat/completions` 与 `/v1/responses` 交给选号阶段在降级分组调度；无降级分组仍在选号前返回 403。
- #6254：OAuth 图片工具不可用冷却可通过 `GET/PUT /api/v1/admin/settings/openai-images-oauth-unavailable-cooldown` 配置（1-120 分钟，默认 30）；仅在冷却写入时读取一次设置，未配置时行为不变。

## B6 追加（2 项）

- #6590：走 Responses→Chat 桥的 API Key 账号，Codex manifest 中未声明 `supports_search_tool` 的模型补为 `true`，Codex 可按需发现 MCP/App 工具；上游显式值优先。
- #7595：分组模型白名单的 `*` 可出现在任意位置（如 `gpt-*-codex`），匹配零分配；仅末尾通配的存量条目行为不变。

## B7 追加（1 项）

- #7646：管理端「最近使用」用户趋势可切换 Token / 实际消费，Top 12 按所选指标排序。复用 snapshot-v2 的单次扫描 user insights SQL，仅切换固定排序列，不增加查询；`users_trend_metric`（snapshot-v2）与 `metric`（`/admin/dashboard/users-trend`）取 `tokens`（默认）或 `actual_cost`，未知值按 `tokens` 处理。默认指标的缓存键和响应 JSON 不变，升级无需迁移；消费排行仍按实际消费排序。

## B8 追加（1 项）

- #7752：新增 `api_key_create.max_active_per_user`（每用户未删除 Key 上限）与 `api_key_create.max_per_user_per_hour`（每用户每小时创建次数）。默认 0 不限制，升级后行为不变；建议值 200 / 60。数量上限在按用户加锁的数据库事务内计数并插入，并发创建不会超限；小时计数为 Redis 固定窗口，删除 Key 不返还，Redis 异常时放行。先校验数量上限再消耗小时额度，达到上限被拒的请求不占小时次数。媒体工作室内部 Key 不计入数量也不消耗次数。Compose 通过 `API_KEY_CREATE_MAX_ACTIVE_PER_USER` / `API_KEY_CREATE_MAX_PER_USER_PER_HOUR` 透传。删除 Key 或修改状态不再清零自定义 Key 失败计数。

## B9 追加（1 项）

- #7378：Responses WebSocket 组合分组现在按首帧模型解析显式组合路由（以前只做内置检测）。与 HTTP 一致，路由的上游模型用于调度、渠道映射和计费，白名单按公开模型校验；后续帧的公开别名自动映射。切换到需要改写或不同目标平台的模型时要求重连。
- #7478：新增 `simple_mode.key_rate_limit_enabled`（默认 false）。开启后简易模式只检查并记录 API Key 的 5h/1d/7d 金额窗口，其他计费仍关闭。准入复用标准模式的 Redis 快照检查，不按上游每请求读库；结算走幂等命令且只写窗口用量；WS 后续 turn 复查。
- #7684/#7726：管理端 Anthropic OAuth 账号可查询 Claude 重置次数并手动兑换。兑换要求 Idempotency-Key，账号/组织 Redis lease 加组织级持久 fence，服务端只兑换上游 next grant；只在管理员点击时访问上游。

## B11 追加（1 项）

- #7212：`GET /api/v1/redeem/history` 带 `page` 或 `page_size` 时返回分页结构（默认 20，上限 100，非法值 400）；都不带时仍返回旧数组，旧客户端不受影响。原实现会在内存读取用户全部历史，本地改为 SQL 计数，两类来源各只读 offset+limit 行后归并。兑换页接入分页组件，加载失败会提示。

## B12 追加（1 项）

- #6188：分组推理强度策略改写了请求时，用量记录保存客户端原值（新列 `usage_logs.requested_reasoning_effort`，本地迁移 268）。用户和管理端的推理强度列显示原值，管理端额外显示实际转发值；未改写的请求和旧记录不受影响。该列可空且无默认值，加列不重写表；只有被改写的请求才写入，不加索引、不改幂等键。HTTP/SSE 和 Responses WebSocket（ingress 与 passthrough）都按 turn 记录。

## B13 追加（1 项）

- #6283：原生远程压缩 v2 请求（`stream=true` 且带 `compaction_trigger`）在用量记录中标记为 `native_compaction_v2`（本地迁移 269，`BOOLEAN NOT NULL DEFAULT FALSE`，加列不重写表、不加索引）。`request_type` 和计费不变。用户与管理端用量列表、统计和趋势接口支持 `native_compaction_v2=true|false` 过滤；管理端用量表显示“压缩”徽标并可筛选。管理端用量页的图表来自 dashboard snapshot v2，暂不按该维度过滤。

## B14 追加（1 项）

- #6555：账号 `extra.upstream_request_id_header` 指定直接上游返回请求 ID 的响应头名后，用量记录保存该值（新列 `usage_logs.upstream_request_id`，本地迁移 270，可空、无索引）。只作诊断，不替换本地 `request_id` 或幂等键；未配置、WS turn 和未接入的转发路径写 NULL。头名在管理端账号创建、更新、批量更新时校验（合法 HTTP 字段名，最长 64 字节）；更新请求不带该键时保留原值。管理端用量表新增“上游请求 ID”列。账号编辑界面暂未加该字段，需通过管理端账号 API 设置。

## B15 追加（2 项）

- #6691：用户 API Key 列表支持多选（跨页保留选择）和批量编辑。只修改勾选的字段：分组路由、状态、额度、5h/1d/7d 金额窗口、过期时间、IP 白/黑名单。前端去重后逐个调用现有 `PUT /keys/:id`，最多 5 个并发，所有权和字段校验仍由单 Key 接口执行，不新增后端批量写入面。分组用本地分组路由编辑器，替换所选 Key 的 `group_bindings` 并同步旧 `group_id`。失败的 Key 保持选中，显示原因，可直接重试。
- #7091：管理端订阅列表支持多选和批量操作（调整时长、重置额度、撤销、恢复），每批最多 100 个。新接口 `POST /admin/subscriptions/bulk-action` 每个订阅单独一个事务，复用单订阅操作的锁和校验，提交后再失效缓存；返回每项结果，已成功项不回滚。必须带 `Idempotency-Key`，执行和结果保存不受客户端断开影响。迁移 381 增加逐项凭证，和订阅变更同事务提交。使用相同键和相同操作重试时，已成功项直接复用，即使汇总结果未写入或已过期。没有照搬上游对共享幂等组件的租约续期改造。

## B16 复核关闭（6 项）

- #7782、#7793：Codex 远程模型发现与组合分组别名列表由当前 modelcatalog 投影覆盖，上游补丁针对本站未启用的 pinned 聚合路径。
- #9085：本站从未硬编码旧版 OpenCode User-Agent，上游修复的故障不存在。
- #8893、#8932：按本地边界已完整（渠道映射筛选账号；显式 audio/input_modalities），关闭差异。
- #7160：滚动日志保留由本地运维设置覆盖（请求日志 `user_request_log_retention_days` 1–3650 天，系统日志 `retention_days`）。本地没有“永久保留”选项，请求日志清理随仪表盘聚合任务运行。

## B17 用户确认的计费/权限项

- #7412：渠道和分组 token 定价可按最终转发的推理强度设置倍率（迁移 271，默认空映射，存量账单不变）。未配置的强度和按次/图片/视频计费按 1 倍；账号统计定价不读取推理倍率。原生 Gemini 路径不记录转发的 thinkingLevel，按 1 倍计费；`none` 在用量中记为无强度，不能单独设倍率。
- #6303：用户可开启“限制可访问的公开分组”（迁移 272，默认关闭，存量用户不受影响）。开启后公开分组也须在用户的允许分组中才能绑定和调用，模型广场同步隐藏；专属和订阅分组规则不变。
- #9052：API Key 账号的请求头覆写值可用 `{{user_id}}`、`{{api_key_id}}`、`{{group_id}}`、`{{request_id}}` 上报网关身份。OAuth 账号和无用户身份的后台请求不发送这类头；WS 握手不含 request_id，且不同身份不共用上游连接。不把上报头写入运维错误记录。
- #9008：账号开启“同步上游分组名称和备注”后，每次自动探测成功会用上游分组的名称和描述替换账号名称和备注（与倍率在同一次更新写入）；上游文字为空或无效时不改。`/v1/sub2api/billing?include=group` 才返回分组信息，默认不多查库。管理端可用已保存账号预览并填入表单。

## C 批（97 项，逐单元记录见 `diagnostics/upstream-c-batch-20261201/`）

新增行为默认关闭或沿用现状，存量账单、权限与调度在升级后不变。迁移 305、315、320、330 为 C 批分段编号。

- 调度/结算：#8251/#8833 调度快照按 Redis 元数据字节一致复用的有界（32 MiB）不可变解码缓存；#6557 精简账号列表。#6510 失败释放会话槽、#7090 无有效探测回落账号倍率、#7681 Redis 在途余额预留均为默认关闭的设置。#8816 由 PostgreSQL 持久队列与有界批量聚合覆盖，不引入内存扣费通道。
- 计费：`pricing.override_file`、`pricing.derive_long_context_from_catalog`、定价文件热重载（#6353/#6535/#8825）；Anthropic 分组推理上限（#6514，复用迁移 271 倍率）；渠道 `inherit_catalog_image_prices`（#7573，迁移 305）；Ultrafast manifest 声明（#6571）。其余计费项此前已实现，本批复核关闭。
- 新业务：Gemini 显式缓存 `/v1beta/cachedContents`（#8006/#8369，迁移 315）；方舟原生视频任务（#7247，部分）；线下提现登记（#7282，迁移 320）；备份月度归档（#7288）；TypeSafe 内容审核引擎开关（#7387，部分）。
- 授权：可信用户风控白名单 `cyber_policy_user_allowlist`（#7679）；管理员 API Key `full_access` 兼容模式（#8476，部分）。#8319 按资源 ID 范围授权未实现。
- 平台：Command Code、Cline 多协议平台（#7618，迁移 330，后续补齐见下文）；Vertex `us`/`eu` 多区域主机（#8827，仅主机）。
- 监控：被动监控按用户分组过滤、用户排行、最小样本门槛（#5866/#6759/#7916）与账号周费用估算（#6760）。插件宿主（#6127/#6775/#7351/#7397/#7764）无法沙箱化原生插件，保持不适用。
- 网关与其余复核：#5816、#7678、#8779、#8800（可选）、#8811、#8813、#8826 等已实现，其余按单元记录中的技术原因保持关闭。

## C 批部分项补齐（#7618、#7247、#8006、#7387）

新增计费行为默认关闭或此前不可计费，存量账单、调度与权限不变。迁移只用 340。

- #7618：Command Code、Cline 官方主机账号可在用量列查询美元积分余额（复用 `/admin/accounts/:id/cn-provider/balance`，中转地址不发送 Key），账号创建与编辑页显示专用说明面板，模型白名单使用内置目录且不预填 Claude 预设。ClinePass/积分钱包冷却与窗口停调未采用，它们会改变调度。
- #7247：方舟原生任务支持 `DELETE`，先查询并结算或释放冻结再删除，运行中任务本地 409，重复取消幂等。渠道 token 模式可按 `usage.completion_tokens` 结算多模态视频，冻结按预估 token。见[方舟原生任务协议](CUSTOM_MODELS_AND_MEDIA.md#方舟原生任务协议)。
- #8006：账号编辑页提供 `explicit_cache_upstream` 开关；`gateway.gemini_cached_content.storage_billing_enabled` 开启后按 token×TTL 小时预收存储费，延长 TTL 幂等补收。
- #7387：OpenAI 与 TypeSafe 审核引擎配置同时保存、按当前引擎或测试请求指定引擎切换；审核日志新增可空 `engine_meta`（迁移 340）。

## D 批：额度展示与产品小项（23 项）

新增行为默认关闭或仅影响展示，存量计费、调度、公开模型列表与对外指纹在升级后不变。本批使用迁移 360。

- 已实现：#6384 用量进度条阈值对齐为 75%/90%；#6388 Ollama Cloud 用量窗口支持 Kimi、智谱、DeepSeek 平台（迁移 360 并发重建部分索引，不重写表）；#6488 Grok 媒体生成资格管理接口与编辑卡片；#8900 Anthropic 7 天窗口本地用量与预估总费用（独立有界缓存）；#9117 图片安全拒绝的保守文本兜底；#7730 OpenAI 套餐 SKU 名称与徽标。
- 默认关闭的开关：#8918 设置 `default_platform_quotas_apply_to_admin_created`（管理员创建的用户应用默认平台额度）；#7736 “使用密钥”对话框的 Codex 远程模型目录选项；#8883 `gateway.anthropic_long_context_model_aliases`（模型列表发布 `[1m]` 条目，只读已加载的账号快照）；#6769 `gateway.ollama_cloud_usage_429_cooldown`（按已缓存用量快照冷却到窗口重置点，不导入上游的异步探测队列）；#9107 `gateway.codex_model_specific_instructions`（gpt-5.6、gpt-6-sol、gpt-6-luna 专用基础提示词）。
- 部分实现：#7401 只实现 Codex 积分余额展示（与限额快照同一次写入），邀请功能未实现；#9107 未同步既有模板的文本更新。
- 当前 owner 已覆盖：#5616（CN 供应商额度服务）、#8747、#8763、#8664、#8800（`gateway.upstream_tcp_dead_peer`）。
- 不适用：#7413（上游发布 CI）、#7555（依赖未吸收的 #6121 自动消耗）、#6960（本站无 WebSocket 会话抢占）。
- 未实现，`capability_complete=false`：#6602 分组级 Codex manifest 固定账号（需新增分组字段与鉴权缓存投影）；#7532 Claude Code CLI 版本自动同步（改变对外版本指纹）；#5925 Grok 兼容改动集（涉及重试与计费口径，需拆分评审）。

## 批次 E：计费规则与中国模型官方价

本批实现台账中 8 项会改变账单的计费项，规则不明确处按上游实现。升级后默认价格下的账单会变化，可用下表配置恢复旧口径。

| 项目 | 默认行为 | 恢复旧账单 |
| --- | --- | --- |
| #8834/#8864 Grok 搜索按次计费 | 分组 `search_price_per_1k`（迁移 370）为空时按 5 USD/1000 次叠加 | 分组填 0 |
| #8639 Anthropic fast 计费 | 原生 Anthropic `speed=fast` 的 Fable/Mythos 5.2、Opus 5、Opus 4.8 按 Standard 2 倍 | 渠道 Fast 倍率设 1 |
| #6353 目录阶梯计价 | `pricing.derive_long_context_from_catalog: true` | 设 false；Gemini 原生旧规则用 `pricing.gemini_legacy_marginal_long_context: true` |
| #8827 Vertex 多区域 | us/eu 端点默认价 ×1.1，区域表外模型回落 global | `pricing.vertex_multi_region_price_multiplier: 1` |
| #7681 按模型估价预留 | 默认关闭；`mode: model` 开启 | 保持 `mode: fixed` 或关闭 |
| #8812 分组强制 Ultrafast | main 已实现，默认关闭 | — |
| #8355 Kimi K3.1 价格 | 内置价目加入 K3.1 Pro / Highspeed | 渠道价或 override 文件 |

中国模型兜底价按各家官网 USD 价目（2026-12-01）校正，只在没有渠道价、远程价和 override 文件时生效：

- 智谱：新增 GLM-5.3-FlashX（$0.37/$1.25，缓存 $0.075）；GLM-5.4 仅 Coding Plan 提供、官网无按量价，按 GLM-5.3 代理计费。
- Kimi：新增 kimi-k3.1-pro、kimi-k3.1-pro-highspeed、kimi-k2.7-code(-highspeed)；kimi-k2.6 缓存命中价改为 $0.16；K3 系列 5 分钟缓存写入按输入价。
- MiniMax：M3 标准价改为 $0.30/$1.20（缓存 $0.06），输入超过 512K 整单 2 倍，Priority 1.5 倍；新增 M3.1-Flash（$0.15/$0.60）。
- DeepSeek：峰时（工作日 UTC 01-04、06-10）2 倍已实现；新增 `pricing.deepseek_off_peak_dates`，列出的北京时间节假日全天按谷时价。分组新增 `deepseek_peak_pricing_enabled`（迁移 380，默认开启），关闭后该分组的 DeepSeek 默认价全天按谷时价；渠道价和分组价不受影响。
- 平台默认模型列表与账号模型白名单补齐上述型号。
- DeepSeek 账号的模型白名单支持“同步上游模型”：按账号 Base URL（未填时用官方地址；以 `/anthropic` 结尾时去掉该后缀）以 OpenAI 格式请求 `/v1/models`，可对接第三方 DeepSeek 上游。
- 网关设置“中国模型计价币种”（`cn_model_cny_pricing_enabled`，默认开启）：DeepSeek、Kimi、智谱 GLM、MiniMax 已核对官网人民币价的模型直接按人民币价数字计费，不做汇率换算（余额单位由管理员自行理解）；关闭后使用官网美元价。渠道价、分组价和 `pricing.override_file` 中的价格仍优先；官网没有人民币价的模型仍按美元价。DeepSeek 峰时 2 倍、MiniMax M3 超过 512K 整单 2 倍和 Priority 1.5 倍、Kimi K3 系列 1 小时缓存写入 2 倍规则在两种币种下一致。GLM-5.4 无按量价，按 GLM-5.3 计。设置读取带 10 秒缓存，保存后本实例立即生效。模型广场和可用渠道页对按人民币计费的模型显示 ¥ 价格（含官方参考价）；渠道显式价格仍显示 $。
