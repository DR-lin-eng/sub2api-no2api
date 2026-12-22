# Antigravity

拥有 OAuth/Token、转发、额度探测和有界重试。账号、模型、容量等待和单账号退避沿用原有预算与状态对象；HTTP 出口和持久化通过端口，设置/错误策略/快照通过小接口读取。

wire.go 导出独立 ProviderSet。跨协议的请求转换与单次 SSE 泵位于 application/protocol。

推理、额度与模型同步复用 `ResolveAntigravityForwardBaseURL`。Free、free-tier 和已识别付费套餐默认走正式 daily 主机，未知或缺少套餐的旧账号留在生产主机。显式 `GATEWAY_ANTIGRAVITY_FORWARD_BASE_URL` 优先。
