# Gemini

拥有 Gemini OAuth、Token、配额策略、Native/Messages/Chat 转发与显式上下文缓存。缓存选号仅接收已选账号和原槽位释放回调；网关私有准入状态保持在网关 owner。共享转换、签名清理和 SSE 工具位于 application/protocol。

wire.go 导出独立 ProviderSet；调度快照、限流和其它上游能力通过消费方接口注入。
