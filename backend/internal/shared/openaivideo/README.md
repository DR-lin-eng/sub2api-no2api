# OpenAI 视频理解

账号选择、策略、计费和响应提交由 [gateway](../../application/gateway/README.md) 与 HTTP handler 负责。

- `client.go` 识别原生客户端读取，校验应用回传的引用、帧和音频，不解析路径或拉取 URL。
- `files.go`、`upload.go`、`storage.go`、`mp4.go` 管理服务端兼容模式的内存配额、文件归属、读租约、超时和过期清理。
- `mcp_probe.go` 负责 OAuth 上传前的工具目录检查。`remote.go`、`mcp.go`、`frames.go` 和 `readers.go` 使用调用方注入的 HTTP 传输执行上传、抽帧与有界响应读取。
- `turn.go` 和 `document.go` 负责工具调用回放、终态验证与输出用量合并。`RewriteReferenceFileID` 仅替换已校验的单个服务端文件引用。外部审核通过回调执行。

在 `backend/` 执行 `go test -race ./internal/shared/openaivideo`。真实容器格式夹具需要本机 FFmpeg。详见[视频理解与升级](../../../../docs/VIDEO_UNDERSTANDING.md)。
