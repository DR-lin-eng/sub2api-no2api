# Update

本包拥有本机版本检查、允许的回退版本列表、签名验证、安全下载、归档解包和二进制安装。`wire.go` 注入当前构建信息并提供独立 ProviderSet；仓储与 GitHub 下载端口定义于 `internal/ports`，共享发布值对象在 `internal/domain`。

`NormalizeReleaseVersion` 由本包和集群发布复用，版本选择、签名公钥、下载域名、大小限制及回退规则保持原值。集群发布通过消费方接口调用 `ResolveReleaseVersion` 与 `InstallVersion`，安装完成后的发布状态由 cluster 包管理。

验证：在 `backend/` 运行 `go test -race -tags=unit ./internal/application/update/...`；测试使用临时文件和测试签名，不执行真实服务器更新。
