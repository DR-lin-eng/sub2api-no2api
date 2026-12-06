# Batch Image

负责批量图片任务的创建、上游提交、队列调度、状态恢复、冻结余额、幂等结算、下载和清理。持久任务值在 `domain/batch_image.go`，共享账务和日志端口在 `ports`。

`ModelPricingReader` 是消费方定义的价格读取端口；账号传输和 Vertex 服务账号请求分别复用 `application/accounttransport` 与 `application/upstream/vertex`。共享日志落库策略归属 `application/billing`，保留原有同步兜底和独立结算超时。

`ProviderSet` 提供 API 服务、下载、清理和 worker runtime。队列并发、锁续期、持久冻结、幂等请求 ID、重试次数及清理顺序沿用原实现。旧入口由 `application/service/batchimage_alias.go` 兼容。

验证：`go test -race -tags=unit ./internal/application/batchimage/...`。
