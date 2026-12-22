# CN Provider

国内及模型路由平台的套餐额度和账户余额探测。`cn_provider*` 与 `model_routed_provider_balance*` 复用已配置的账号出口、HTTP 上游、响应分类及持久化规则。

`wire.go` 提供本域 ProviderSet，组合装配绑定既有运行实例。外部旧调用经 `application/service` 兼容别名继续使用相同公共 API。

从 `backend/` 运行 `go test -race -tags=unit ./internal/application/upstream/cnprovider/...` 验证本域；涉及数据库或 Redis 的回归使用仓库集成测试流程。

MiniMax 大陆站 `https://api.minimax.cn` 的 Coding 账号使用 M Plan 已用百分比接口，旧主机继续解析原有剩余百分比。自定义上游白名单需显式允许使用的主机，探测复用账号出口。
