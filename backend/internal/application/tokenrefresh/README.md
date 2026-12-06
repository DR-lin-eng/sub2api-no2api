# Background credential refresh

持有后台 OAuth 候选分页、按提供者节流/并发门、重试与失败统计，以及 Grok 凭据修复的预览和执行流程。共享 OAuthRefreshAPI 属于 upstream/refresh，网络 token 刷新由各提供者适配器实现。

根装配提供 TokenRefreshRegistrations 工厂。本包先建立原上下文和状态，再按原顺序创建五个适配器，最后配置依赖并启动 worker。可选设置、锁预算和运行时隔离通过消费方接口协作；服务状态与重试预算保持私有。

ProviderSet 导出 worker 的完整装配；service/tokenrefresh_alias.go 仅保留原构造 API 的转发和提供者组合。独立测试可使用相同适配器的构造脚手架，不复制刷新算法。

验证：在 backend 执行 `go test -race -tags=unit ./internal/application/tokenrefresh/...`。
