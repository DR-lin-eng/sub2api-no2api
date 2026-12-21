# OpenAI account upstream

拥有 OpenAI OAuth 会话、token provider/refresher、账号 quota/reset、usage push/details、活跃账号后台同步和 OAuth 模型能力同步。账号请求使用原有出口、TLS、凭据重读及持久化规则；HTTP/WS 协议值与解码由 protocol 复用。

OAuthRefreshAPI 通过消费方刷新接口注入，token 与账号缓存接口归 ports。网关仍负责请求准入、重试和可靠结算。PAT 元数据构建返回凭据更新，网关保留发布和持久化顺序；凭据轮换后的 WS 清理通过端口回调。

wire.go 导出 OAuth/token provider 的 ProviderSet；quota、usage sync 与网关之间的生命周期绑定由根装配完成。可变 worker、推送连接和缓存状态保持私有。

验证：在 backend 执行 `go test -race -tags=unit ./internal/application/upstream/openai/...`。

`openai_quota_auto_reset*.go` 拥有默认关闭的自动重置 worker，复用当前定向消费、出口、幂等、租约、审计和恢复接口。通知冷却、队列与并发均有上限；已启用账号扫描只取 ID。纯配置和状态投影归 domain，管理校验归 admin，暂停和轻量通知归 scheduler。启用与回退见 [2026-12-12 审查](../../../../../docs/reviews/upstream-sync-20261212/README.md)。

额度查询不调度兑换。自动重置只接受显式布尔授权，常规和账号传输均在每次消费前重读母账号。手工兑换保持原有鉴权和影子账号限制。
