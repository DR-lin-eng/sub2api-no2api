# Media

媒体工作区配置、图片/视频费用预估、API Key 协调、异步图片任务及结果对象存储。`media_studio*`、`image_task*`、`image_storage*` 分别持有各自状态。API Key、网关计价与备份 S3 设置通过消费接口接入同一实例；任务所有者校验、过期、超时、上传与轮询格式保持不变。

`wire.go` 提供本域 ProviderSet，组合装配绑定既有运行实例。外部旧调用经 `application/service` 兼容别名继续使用相同公共 API。

从 `backend/` 运行 `go test -race -tags=unit ./internal/application/media/...` 验证本域；涉及数据库或 Redis 的回归使用仓库集成测试流程。
