# OAuth refresh coordination

持有统一 OAuthRefreshAPI、进程内互斥、分布式刷新锁、锁预算、凭据版本重读及持久化上下文。提供者通过 ports.OAuthRefreshExecutor 执行刷新；通用协调器不导入具体提供者实现。

锁失败降级、并发刷新竞争恢复、Grok 凭据快照 CAS、不可逆 token 轮换后的独立保存与清理顺序均沿用原实现。请求路径标记与错误类型只有一个所有者；纯凭据错误快照属于 domain。

ProviderSet 创建共享协调器。各提供者通过小接口消费它；后台扫描、节流和恢复队列属于 application/tokenrefresh。

验证：在 backend 执行 `go test -race -tags=unit ./internal/application/upstream/refresh/...`。

`WaitOAuthRetry` 为 Gemini 和 Antigravity 的刷新与项目查询提供可取消的退避等待。已成功轮换的凭据继续沿用原有持久化上下文。
