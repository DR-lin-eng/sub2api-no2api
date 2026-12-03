# jsonx

协议转换热路径通过 `Marshal` 和 `Unmarshal` 调用 goccy/go-json。快速解码限定在 1 MiB 及以下的输入和零值目标，限制解码池保留的输入缓冲大小。

大包、已有值的目标及自定义 `UnmarshalJSON` 方法内部使用 `encoding/json`。快速解码出错时先重置目标，再由标准库完成解码并返回其错误，保留错误类型及目标状态。自定义解码器直接使用标准库，避免 Responses 工具树的递归回退重复运行。

纯校验、Responses 转 Anthropic 的请求转换和需要 `UseNumber` 的路径继续使用标准库。调用方继续使用 `json.RawMessage` 和 `json.Number`。

Go 构建添加 `-tags=jsonx_std` 即切回标准库。Docker 使用 `--build-arg GO_EXTRA_BUILD_TAGS=jsonx_std`。对照测试和升级记录见 [PR #269 审查](../../../../docs/reviews/protocol-json-codec-20261203/README.md)。
