# jsonx

默认构建用 goccy/go-json 编码和校验。`Unmarshal` 对零值目标使用快速解码，输入大小没有 1 MiB 阈值。已有值的目标通过 `encoding/json` 合并字段。快速解码出错时清零目标，再通过标准库恢复预期的错误类型与目标状态。

自定义解码方法可以使用 `UnmarshalNested` 解码临时值，成功后再赋给接收者。需要 `UseNumber` 等标准库专用行为的调用方继续直接使用标准库。

Go 构建添加 `-tags=jsonx_std` 即切回标准库。Docker 使用 `--build-arg GO_EXTRA_BUILD_TAGS=jsonx_std`。对照测试和升级记录见 [PR #269 审查](../../../../docs/reviews/protocol-json-codec-20261203/README.md)。
