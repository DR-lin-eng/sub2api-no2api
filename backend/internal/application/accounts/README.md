# Accounts

拥有账号生命周期、凭据持久化、手动测试、用量与额度查询、质量巡检、定时测试和上游计费探测。`account_test*`、`account_usage*`、`account_quality*`、`scheduled_test*` 和 `upstream_*` 按各自运行状态维护实现。

`account_video_test_*.go` 负责[管理员视频生成测试](../../../../docs/CUSTOM_MODELS_AND_MEDIA.md#管理员视频生成测试)。仅单独的手动提交接口创建供应商任务。连接测试和定时任务保持只读。幂等记录绑定管理员、账号和测试编号，查询和下载复用同一任务。

`account_test_models.go` 根据 OpenAI 账号配置提供本地测试目录。普通映射探测使用目标模型，自动透传探测保留请求模型。手动同步上游模型继续使用 `upstream_model_catalog.go`。

仓储契约在 `internal/ports`，共享账号模型和巡检结果在 `internal/domain`。上游令牌、额度、TLS、设置、恢复状态和网关图片测试通过消费方接口接入；Wire 绑定现有实例。`ConfigureGatewayRuntime` 保留原启动配置顺序，不复制网关的连接、缓存或锁。

`wire.go` 提供本域 ProviderSet。跨域启动装配保留在 `application/service/wire.go`；外部旧调用通过该包的别名继续兼容。独立回归在 `backend/` 执行 `go test -race -tags=unit ./internal/application/accounts/...`。
