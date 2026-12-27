# Media

媒体工作区配置、图片/视频费用预估、API Key 协调、异步图片任务及结果对象存储。`media_studio*`、`image_task*`、`image_storage*` 分别持有各自状态。API Key、网关计价与备份 S3 设置通过消费接口接入同一实例；异步任务先验证所有者，上传前取得独占声明，使用 Redis 条件写入保存首个终态。执行超时与结果保留期分别配置，公开轮询格式保持兼容。

`media_studio_video_provider.go` 为视频模型列表与预估读取同一渠道的模型规则。列表只包含允许公开的备注，工坊结合 `video_provider` 和模型配置计算可用范围，网关在实际提交时再次校验。

`wire.go` 提供本域 ProviderSet，组合装配绑定既有运行实例。外部旧调用经 `application/service` 兼容别名继续使用相同公共 API。

从 `backend/` 运行 `go test -race -tags=unit ./internal/application/media/...` 验证本域；涉及数据库或 Redis 的回归使用仓库集成测试流程。
