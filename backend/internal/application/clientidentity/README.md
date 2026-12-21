# Outbound client identity

拥有 Claude 账号指纹与 metadata 重写，以及 Codex 出站身份、强制身份开关、canonical User-Agent resolver 和官方版本后台同步。指纹值归 domain，指纹缓存归 ports。

跨请求缓存和原有原子 resolver 均由本包单独持有，迁移门面转发到同一对象。ProviderSet 创建 IdentityService 和版本同步 worker；版本写入后通过消费接口使原设置缓存失效。服务不依赖网关或旧 service 门面。

验证：在 backend 执行 `go test -race -tags=unit ./internal/application/clientidentity/...`。

共享指纹不得复用第三方调用者的专属标识。修复缓存时保留原 ClientID，账号用量探测使用独立网关标识。请求方标识与计费入口的来源保持一致。
