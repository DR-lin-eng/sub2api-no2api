# Custom model catalog

`CustomModelConfigService` 拥有自定义模型配置、请求模板、模型属性校验和五秒运行缓存。`custom_model_capability_resolver.go` 是服务入口，`model_attributes.go` 与 `model_attribute_runtime.go` 负责属性规范化、编译和验证；`wire.go` 提供独立 ProviderSet。

共享配置 DTO 与错误值在 `internal/domain`，仓储接口和只读能力契约在 `internal/ports`。网关消费只读快照，不在每个请求上回查数据库；保存后的缓存失效、精确匹配与前缀匹配规则保持原流程。

`channel_video.go` 解析[渠道视频模型规则](../../../../docs/CUSTOM_MODELS_AND_MEDIA.md#渠道视频模型规则)，仅将允许公开的备注放入工坊可用的限制对象。`video_limits.go` 校验视频请求中的素材和生成参数，供各视频入口共用。

本包不导入网关或 `application/service`。图片请求到通用属性 map 的投影由网关 `model_attribute_endpoints.go` 完成。

`multimodal_models.go` 提供多模态账号的公开模型名、视频系列识别和 Seedance 计价型号解析。模型广场按一次目录构建固定自定义能力快照，复用精确匹配和最长前缀匹配。

验证：在 `backend/` 执行 `go test -race ./internal/application/catalog/...`。
