# Vertex

保存 Vertex 服务账号令牌交换、缓存与刷新锁、请求地址和 Anthropic 请求投影。消费 `ports.GeminiTokenCache`，账号与密钥值由 domain 提供。

这里不拥有账号调度、计费或网关响应；这些流程由调用方继续编排。令牌缓存键、锁等待、超时和错误类型保持原行为。
