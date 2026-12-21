# apicompat

Anthropic、Chat Completions 与 Responses 的双向协议转换。`*_to_*` 负责转换，`*_bridge*` 负责兼容桥接，`responses_stream_*` 负责流事件，`codex_bootstrap*` 负责识别 Codex Desktop 的合成首轮输入，`types.go` 定义公共结构。

Chat 兼容桥通过 `responses_chat_input.go` 在请求内复用拆分后的历史。`PrepareResponsesChatInput` 和 `EffectiveResponsesTools` 都解析 additional_tools 和已完成的 tool_search_output。更换输入或工具声明时需要重新准备。直接转换先报告消息错误，网关预检先报告工具错误。heartbeat 与 delegation 均由共享 bootstrap owner 严格验证。

`responses_to_anthropic_turns.go` 在内容块上合并相邻消息、匹配工具结果，最后编码各轮内容。并行结果按调用顺序紧跟在助手消息后，同 ID 的最后一个结果生效。未合并的用户字符串保留字符串形式。

`responses_to_chatcompletions.go` 只对单选项纯文本分片使用快速编码。携带引用、工具、用量或结束原因的分片使用完整 JSON 编码。非流式文本和拒绝信息分别累积，链接位置按正文 Unicode 码点计算。

`codex_page_context.go` 在同一 bootstrap owner 中识别 Desktop `agent` 命名空间，将无真实 `call_id` 的合成结果改为不可信 `user` 文本。已知快照仍验证格式，未知标签名只接受 ASCII 字母、数字及下划线，否则使用固定标签。重复键和真实工具结果继续走原验证路径。`ResponsesOutput` 的 opaque encrypted function args 与 namespace 在 added/done/terminal 补全中保留原始 JSON。

`responses_client_tools*` 负责 function 兼容上游的客户端工具降级与恢复。流恢复器与 Chat Completions 回退桥共用增量解码器，逐片解码根级 `input` 字符串，保留跨片的 JSON 转义、Unicode 代理对和 UTF-8 字符；完成事件仅补发尚未输出的后缀。原生 OpenAI Responses 透传直接保留 custom 工具协议。

`reasoning_usage.go` 统一读取上游 reasoning/thoughts 计数，区分未报告与明确的 0，供管理员用量日志使用；它不改变输出 token 总量或计费。

`anthropic_usage.go` 保存 usage 字段存在性、原始 5m/1h TTL 明细和转换器的累计合并规则。
省略/null 与显式零在反序列化和再次编码时保持区别；转换到 Anthropic 的合成响应仍显式返回缓存零字段。
应用计费规则与本地零占位兼容由 application owner 处理，见 [同步边界](../../../../docs/UPSTREAM_SYNC_20261118.md)。

`anthropic_to_responses_response.go` 使用请求内 builder 线性累积文本、参数和未签名思考；`responses_stream_text_wire.go` 为高频 delta/done 提供固定字段结构，保留空字符串、零 index 和原 wire 顺序。性能及兼容验证见 [网关性能优化](../../../../docs/GATEWAY_PERFORMANCE_OPTIMIZATION_CN.md)。

`chatcompletions_tool_arguments.go` 按工具 index 累积 Chat→Responses 参数；单片参数直接保留，后续分片才创建 builder。它与 Anthropic 流共享 `stream_fragments.go`，保留既有快照和终止参数校验。

Responses 缓冲工具调用的 `encrypted_content` 在 added/done 和 terminal 补全中保留，既有终态非空值优先；Chat json_schema 未指定 strict 时显式 false。

`responses_server_side_search.go` 统一识别 xAI 的 xs_/as_ 服务端 custom 调用；只有调用方已确认 xAI 时，
流式转换和空终态缓冲才抑制客户端工具调用。其它平台同名前缀保持原语义，计费继续由 application owner 决定。

Anthropic 转 Chat 和 Responses 时共用服务器工具过滤。未映射的服务器工具不能变成客户端函数。删除对应的显式选择，保留普通用户函数、合法的网页搜索映射与已有的客户端工具历史。
