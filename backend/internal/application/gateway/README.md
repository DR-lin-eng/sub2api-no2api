# Gateway

本包拥有 Anthropic 与 OpenAI 兼容入口的请求编排，包括 Responses、Chat、Messages、Images、Decisions、Live 和多模态转发。入口是 `gateway_service.go`、`openai_gateway_service.go`；装配与后台恢复启动在 `wire.go` 和 `wire_openai_gateway.go`。

| 职责 | 入口 |
| --- | --- |
| 消费方能力契约 | `dependencies.go` |
| 账号选择、失败排除和粘性会话 | `gateway_scheduling*.go`、`gateway_forward_sticky.go`、`openai_account_scheduler.go` |
| 组合分组的模型目录 | `gateway_model_catalog.go` 按请求读取一次账号，区分缺省目录与显式空目录 |
| 组合账号归属与跨平台池 | `composite_model_ownership.go`、`composite_pool_accounts.go`、`composite_pool_channel.go` |
| 无可用账号诊断与恢复提示 | `gateway_model_availability.go`、`model_availability_diagnosis_cache.go`、`model_availability_recovery.go` |
| 转发阶段 | `openai_gateway_forward*.go`、`gateway_forward*.go` |
| OpenAI Responses 自动透传 | `openai_gateway_passthrough.go` 持有请求编排；`openai_gateway_passthrough_request.go` 构建上游请求；`openai_gateway_passthrough_stream.go`、`_stream_support.go`、`_stream_errors.go` 分别处理流转发、事件状态与失败映射；`_nonstream.go`、`_errors.go`、`_headers.go` 处理聚合响应、错误响应和头部策略 |
| HTTP/SSE 单次尝试 | `openai_gateway_forward_http.go`、`openai_gateway_stream*.go` |
| Chat Completions 回程 | `openai_gateway_chat_completions.go` 处理流式事件，`openai_gateway_chat_completions_buffered.go` 聚合非流式 JSON，`openai_stream_rule.go` 按本次尝试的原始错误帧执行停调策略 |
| Grok 原生网页和 X 搜索、语音 | `openai_x_search.go`、`grok_voice.go` 负责上游请求、语音归属与计量 |
| WS 入口与逐轮编排 | `openai_ws_ingress_dial.go`、`openai_ws_forwarder_ingress*.go`、`openai_ws_forwarder_v2*.go` |
| App / 原生 Images | `openai_images*.go` |
| Seedance 视频任务、计价与归属 | `multimodal_media*.go`、`multimodal_seedance.go`、`multimodal_ark*.go`、`multimodal_video_token_billing.go`、`video_balance_hold*.go` |
| 方舟与第三方视频互转 | `multimodal_ark_native.go` 按客户端协议生成回执，`multimodal_media_native.go` 按任务原协议读取并交付成片。双向转换复用归属校验和结算，见[互转规则](../../../../docs/CUSTOM_MODELS_AND_MEDIA.md#方舟与第三方视频互转)。 |
| 渠道视频模型规则 | `video_model_rules.go` 按目标平台与客户端公开名读取规则，`multimodal_video_catalog.go` 汇总账号可接受的参考素材并批量解析工坊组合路由。详见[规则和备注](../../../../docs/CUSTOM_MODELS_AND_MEDIA.md#渠道视频模型规则)。 |
| 第三方视频供应商 | `multimodal_third_party_video.go` 处理任务请求和回执找回，`multimodal_video_proxy.go` 代理成片，`multimodal_video_catalog.go` 解析模型来源。计费复用 `video_balance_hold*.go`。 |
| Astra 请求、API Key 持续模式与推理上限 | `openai_gpt63_request.go`、`openai_gpt63_persistent.go`、`openai_reasoning_effort_policy.go` |
| OpenAI 响应档位与订阅计费 | `openai_service_tier_billing.go` |
| 计费交接 | `gateway_usage_billing.go`、`openai_gateway_usage.go` |
| 账号运行态删除 | `openai_account_runtime_block_fastpath.go` |

[openaiws](../openaiws/README.md) 管理连接池、租约和连接读写生命周期；网关拥有请求重放、身份、准入和逐轮结算。单次 SSE 提交状态、WS 会话状态和逐轮用量保持各自生命周期，状态字段不对其他应用包开放。

调度快照、默认 OpenAI 选择器、并发和限流由 [scheduler](../scheduler/README.md) 管理。网关通过消费方接口使用相同的快照、缓存、设置和计费对象；可选接口在构造边界规范化 nil，保留原指针存在性判断。`gatewaySettings` 保留设置服务原有 nil receiver 默认值。

用量交给 [billing](../billing/README.md) 的可靠、幂等结算流程。错误信封、JSON、SSE 和 WS 协议保持原约定；不要在重构中改变重试预算、已输出后的换号边界或槽位释放顺序。

自动账号归属与跨平台池由 `gateway.composite_account_pools_enabled` 显式启用。routing 解析不可变池；每次尝试在独立 context 中固定平台，再执行渠道、配额与模型映射。显式组合路由优先。升级和启用顺序见[本次同步审查](../../../../docs/reviews/upstream-sync-20261207/README.md)。

`RunChatGPTAppImageTest` 接受明确依赖与事件回调，供账号测试复用同一 App 图片会话流程。跨域测试使用正式构造器；私有状态和连接行为测试留在所属包。

验证：在 `backend/` 执行 `go test -race -tags=unit ./internal/application/gateway/...`；涉及公共协议、计费或调度时同时运行对应 owner、transport 和 repository 测试。

通用调度由 `gateway_scheduling_load.go` 按组编排，`_sticky.go` 区分模型路由内和普通粘性选择，`_slots.go` 管理槽位与完整账号回填。候选筛选、窗口及 RPM、排序和失败诊断分别见 `_candidates.go`、`_limits.go`、`_order.go` 和 `_failure.go`。候选页和最终列表共用额度预取逻辑，各阶段仍独立检查额度。

组内普通负载选择的前两次尝试按优先级、可选重置窗口、负载、精确最后使用时间分层筛选。连续抢槽失败后，若未启用最早重置策略且剩余账号 ID 唯一，就对请求内的可用列表排序并打乱完全并列的账号。开启最早重置时，每轮重查窗口是否过期。兜底排队始终使用完整候选集，沿用原有的秒级并列和等待策略。

`openai_gateway_responses_chat_fallback.go` 在协议改写后调用 `apicompat.PrepareResponsesChatInput`。路由、Chat 请求构造和回程工具还原使用同一次工具解析。模型策略仍可在构造 Chat 请求前调整采样和推理参数。

`openai_ws_v2_passthrough_*.go` 把帧策略、逐轮元数据、生命周期、超时与错误映射分开。自动监测的目标调度在 `openai_codex_turn_state_probe.go`，进程级并发和 429 退避在 `openai_codex_probe_budget.go`。普通用户的转发不占用后台探测额度。

`codex_video_read_*.go` 负责直连 OAuth 服务端视频桥接、候选筛选和轮次响应。API Key 视频中继由 `codex_video_read_apikey_files.go` 管理上游文件生命周期，`codex_video_read_apikey_relay.go` 负责策略、单次推理和用量交接。`openai_turn_billing.go` 按轮次定价，仍只提交一次结算。原生客户端视频工具走标准 Responses API Key 路径。参见[视频理解](../../../../docs/VIDEO_UNDERSTANDING.md)。

`openai_pinned_models.go` 在显式分组配置下按序合并目录，`openai_claude_catalog.go` 在 Anthropic 及组合目录中按可路由模型交集声明图像能力。

`openai_terminal_client_error.go` 判断 HTTP 200 流中的确定性请求错误，并按响应提交状态处理。Gemini 图片模型走 `openai_images.go` 的 API Key 中继，调度时和转发前分别检查最终映射。

`openai_response_hints.go` 仅处理 Responses 协议允许清理的字段，同一请求的删除操作合并执行。`openai_responses_rejected_field_retry.go` 在 HTTP、Chat 与 Messages 转换路径共用响应判定及重试上限。空 SSE 心跳的有界前瞻位于 `openai_sse_json_documents.go`。

`openai_responses_empty_messages.go` 在 Responses 客户端下行移除已完整结束、仅含空白 `output_text` 的 assistant message，SSE 交付适配位于 `openai_responses_empty_messages_sse.go`。HTTP 原生与透传、非流式 JSON、WS 中继与 WS/HTTP 桥接共用该规则。候选消息按 64 KiB、256 个事件和每轮 1024 个跟踪项限制缓冲。首个非空白正文到达即释放原始前导空白，未完成、超限、重复字段或未知语义均保留。已交付的消息不再删除，正常段落、工具调用、reasoning 密文与原始用量保持完整。过滤后的事件序号和输出索引同步调整，计费及续传收集器仍使用原始事件。该过程不会清理客户端已经保存的历史消息。

没有候选消息且尚未发生索引重排时，常见的 SSE 事件直接沿用原始帧；`output_index` 或 `item_id` 仍用于保护已交付的输出项。

HTTP SSE 额外缓冲的单帧上限为配置的最大行长加 64 KiB。还没有删除项目时，超限帧原样透传并关闭本轮过滤。已有项目序号或索引改写后遇到超限帧时，返回下游写入错误，避免发出不一致的序号或索引。

`gateway_upstream_transport_error.go` 将 Anthropic/Bedrock 的无响应传输错误交给原 handler 换号，并复用共享的可达性/代理认证冷却。客户端取消保留原取消路径。流内额度耗尽、心跳和升级范围见[本次审查](../../../../docs/reviews/upstream-sync-20261223/README.md)。

`openai_encrypted_content_lineage.go` 按上游明确拒绝的条目记录摘要，在当前 API Key 和目标账号内恢复请求；进程内 TTL 与容量由 `openaiws/invalid_encrypted_lineage.go` 管理。`openai_codex_service_tiers.go` 复用 `modelcatalog` 的按 ID 交集。`openai_gateway_runtime_bindings.go` 保存启动期运行依赖绑定。协议、缓存、计费与滚动边界见[本轮复审](../../../../docs/reviews/upstream-sync-20261225/README.md)。
