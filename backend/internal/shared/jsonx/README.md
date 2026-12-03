# jsonx

协议转换热路径的 JSON 编解码入口，只提供 `Marshal`、`Unmarshal` 和 `Valid`，语义与 `encoding/json` 相同。

- 默认后端：`github.com/goccy/go-json`。
- 回退：使用 `-tags=jsonx_std` 构建时切回 `encoding/json`，无需改代码。
- 使用范围：`apicompat`、`antigravity` 及 OpenAI/Gemini/Antigravity 网关的协议转换文件。其他路径继续使用 `encoding/json`，`json.RawMessage`、`json.Number` 等类型和 `Encoder`/`Decoder` 不经过本包。

兼容性由 `internal/shared/apicompat/jsonx_equivalence_test.go` 的逐字节对照测试和 `FuzzJSONXMatchesEncodingJSON` 守护，覆盖自定义 `MarshalJSON`、`RawMessage`、无效 UTF-8、重复 key、零 index 与错误输入。更换后端前必须在默认与 `jsonx_std` 两种构建下运行这些测试，并重跑 `BenchmarkProtocol*`。
