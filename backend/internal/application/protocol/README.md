# Gateway protocol support

跨上游复用的请求/响应转换、Body 引用、字段解析、错误映射与 SSE 行泵。这里不持有业务服务或分布式调度器。ParsedRequest 的 raw range 跟随当前 Body；SSE 泵持有单次尝试的通道、取消和读取时间，调用方通过 Events/Stop/LastReadAt 观察和结束同一泵。

`upstream_response_limit.go` 用 `shared/httpbody` 限制解压后的非流式读取，计数接口保留各自的错误信封。SSE 行读取和流式文件下载使用专用限制。`StartSSELinePump` 和协议转换器会过滤上游在事件之间发送的无字段空行，保留真实 SSE 事件的边界空行和注释心跳。原始读取时间仍用于流空闲超时判断。

不反向依赖 service、渠道实现或有状态调度服务。

`claude_safeguard.go`、`openai_safety.go` 与 `upstream_policy_mark.go` 识别上游拒绝并保留单次请求或 WS 轮次的标记。记录、会话屏蔽与结算分别由内容审核、网关和原计费路径处理。

`chat_history.go` 共享按目标协议清理可见历史推理的规则；`chat_stream_error.go` 为已提交的 Chat SSE 保持错误信封。`gemini_function_ids.go` 用现有 JSON 区间编辑器补齐工具 ID，按最新模型回合、工具名和显式 ID 对应结果，不重新编码媒体或工具参数。

`openai_legacy_responses.go` 转换旧版 messages/prompt/commands，按最终模型处理历史推理，并保留工具、档位与输出限制。原生 input 始终优先。`chat_input_audio.go` 将转换层明确的音频校验错误映射为原协议的 400 或已提交 SSE 错误，具体音频转换留在 shared/apicompat。
