# Account Transport

负责从已加载账号解析 HTTP 出口、TLS profile、虚拟客户端隔离和请求上下文。只使用 domain、ports、platform 和低层工具，不重新读取数据库，也不改变请求路由与代理优先级。

`WithAccountEgressContext` 保留公开的账号出口标记；`WithAccountEgressProxyContext` 接受本次调用已选定的代理。HTTP profile、重定向和公网上传/下载限制与原入口一致。

`ollama_request.go` 与 `ollama_reasoning.go` 统一官方 Ollama 的最后出站模型、输出预算与推理字段，避免不同入口出现不同载荷。Codex zstd 复用 gateway 的既有压缩与恢复 owner。


TLSFingerprintProfileService 也归本包：缓存、订阅和稳定账号画像保持私有，设置只通过 RuntimeConfig 消费方接口读取，仓储与缓存接口归 ports。ProviderSet 创建原实例；网关与 quota 通过 TLS profile 解析接口使用它。
