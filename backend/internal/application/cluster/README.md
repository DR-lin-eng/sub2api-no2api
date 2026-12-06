# Cluster

本包拥有节点心跳、运行负载采样、分布式任务租约、滚动发布和请求就绪状态。入口为 `cluster_service.go` 与 `cluster_release_service.go`，`wire.go` 启动同一组后台服务。

共享节点、任务、发布目标与就绪值对象在 `internal/domain`；仓储契约在 `internal/ports`。发布服务通过本包的 `ClusterReleaseUpdater` 使用版本解析与安装能力，由组合根绑定实际更新器。可选更新器在构造边界规范化 typed nil，维持缺失更新能力时原有返回行为。

心跳、锁续期、发布目标的领取、安装、重启、验证和确认顺序保持原流程。`GetReadiness` 与在途请求计数由同一服务持有，停止流程释放原上下文和后台任务。不要复制节点身份或另建就绪状态。

验证：在 `backend/` 运行 `go test -race -tags=unit ./internal/application/cluster/...`，并检查 Wire 生成、公共 `/ready` 与网关请求排空链路。
