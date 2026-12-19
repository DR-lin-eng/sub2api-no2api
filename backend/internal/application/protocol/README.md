# Gateway protocol support

跨上游复用的请求/响应转换、Body 引用、字段解析、错误映射与 SSE 行泵。这里不持有业务服务或分布式调度器。ParsedRequest 的 raw range 跟随当前 Body；SSE 泵持有单次尝试的通道、取消和读取时间，调用方通过 Events/Stop/LastReadAt 观察和结束同一泵。

`upstream_response_limit.go` 用 `shared/httpbody` 限制解压后的非流式读取，计数接口保留各自的错误信封。SSE 行读取和流式文件下载使用专用限制。

不反向依赖 service、渠道实现或有状态调度服务。

`claude_safeguard.go`、`openai_safety.go` 与 `upstream_policy_mark.go` 识别上游拒绝并保留单次请求或 WS 轮次的标记。记录、会话屏蔽与结算分别由内容审核、网关和原计费路径处理。
