# OpenAI account upstream

拥有 OpenAI OAuth 会话、token provider/refresher、账号 quota/reset、usage push/details、活跃账号后台同步和 OAuth 模型能力同步。账号请求使用原有出口、TLS、凭据重读及持久化规则；HTTP/WS 协议值与解码由 protocol 复用。

OAuthRefreshAPI 通过消费方刷新接口注入，token 与账号缓存接口归 ports。网关仍负责请求准入、重试和可靠结算。PAT 元数据构建返回凭据更新，网关保留发布和持久化顺序；凭据轮换后的 WS 清理通过端口回调。

wire.go 导出 OAuth/token provider 的 ProviderSet；quota、usage sync 与网关之间的生命周期绑定由根装配完成。可变 worker、推送连接和缓存状态保持私有。

验证：在 backend 执行 `go test -race -tags=unit ./internal/application/upstream/openai/...`。
