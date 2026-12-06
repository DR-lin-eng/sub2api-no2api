# Claude account upstream

拥有 Claude OAuth 会话、token provider、凭据刷新与对应构造器。共享刷新锁和版本检查属于相邻 refresh 包，账号与 token 缓存属于 ports；账号指纹与出站身份属于 clientidentity。

ProviderSet 保留原 Redis flow store、运行配置、刷新策略与注入顺序。请求的选账号、转发与结算属于网关。

验证：在 backend 执行 `go test -race -tags=unit ./internal/application/upstream/claude/...`。
