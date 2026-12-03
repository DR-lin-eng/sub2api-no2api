# jsonx

协议转换热路径的 JSON 编解码入口，只提供 `Marshal`、`Unmarshal` 和 `Valid`，语义与 `encoding/json` 相同。

- 默认后端：`github.com/goccy/go-json`。
- 回退：使用 `-tags=jsonx_std` 构建时切回 `encoding/json`，无需改代码。
- 使用范围：`apicompat`、`antigravity` 及 OpenAI/Gemini/Antigravity 网关的协议转换文件。其他路径继续使用 `encoding/json`，`json.RawMessage`、`json.Number` 等类型和 `Encoder`/`Decoder` 不经过本包。

出错时零值目标的状态与标准库一致：goccy 可能先部分填充目标，`Unmarshal` 会重置并用 `encoding/json` 重新解码；顶层类型不匹配只重置目标。已有内容的目标无法重置，无效输入直接走标准库。

自定义 `UnmarshalJSON` 方法内部使用 `UnmarshalNested`：它只对无效 JSON 回退到标准库，避免递归类型（如嵌套 Responses 工具）出错时每层重复解码导致指数级耗时；接收者只应在成功后赋值。

兼容性由 `internal/shared/apicompat/jsonx_equivalence_test.go` 的逐字节对照测试和 `FuzzJSONXMatchesEncodingJSON` 守护，覆盖自定义 `MarshalJSON`、`RawMessage`、无效 UTF-8、重复 key、零 index 与错误输入。更换后端前必须在默认与 `jsonx_std` 两种构建下运行这些测试，并重跑 `BenchmarkProtocol*`。
