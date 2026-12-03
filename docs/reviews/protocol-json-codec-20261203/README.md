# 协议转换 JSON codec 评估 — 2026-12-03

起始版本 `0d41f2a1f`。目标是在 Anthropic / OpenAI Responses / Chat Completions / Gemini(Antigravity) 协议转换的大包编解码路径上，用 Docker 基准和 pprof 选出可替换 `encoding/json` 的 codec，并保持 wire 输出逐字节兼容。

## 环境

- `mirror.gcr.io/library/golang:1.26.11-alpine`，Linux amd64，`CGO_ENABLED=0`。
- 最终对照：`--cpus=2 --memory=3g --network=none`，`GOMAXPROCS=2`，源码只读挂载，`-benchtime=300ms -count=6`，benchstat 取中位数。
- 宿主机是共享 VM，部分 std 样本的 ± 偏大；所有结论项 p=0.002。

```sh
# 从 backend/ 执行；默认构建为 goccy，jsonx_std 为 encoding/json
go test -tags 'jsonx_std' -run '^$' -bench '^BenchmarkProtocol' -benchmem -benchtime=300ms -count=6 \
  ./internal/shared/apicompat/ ./internal/shared/antigravity/ > std.txt
go test -run '^$' -bench '^BenchmarkProtocol' -benchmem -benchtime=300ms -count=6 \
  ./internal/shared/apicompat/ ./internal/shared/antigravity/ > goccy.txt
benchstat std.txt goccy.txt
```

## pprof：标准库耗时集中在哪里

`encoding/json` 基线 CPU profile（apicompat 7 个 benchmark，20.3 s 采样）中 `json.Unmarshal` 累计 60.8%，`json.Marshal` 累计 29.5%。最大的单项是 `checkValid` 22.5% 与 `appendCompact` 16.4%：标准库会对每个 `json.RawMessage` / 自定义 `MarshalJSON` 结果重新校验并压缩，而协议类型大量使用 RawMessage 和自定义 wire marshaler。

## 候选 codec（apicompat 7 项 geomean，sec/op）

| Codec | 相对 `encoding/json` | 兼容性 | 决定 |
| --- | --- | --- | --- |
| `encoding/json/v2`（`GOEXPERIMENT=jsonv2`） | -32% | 需 `GOEXPERIMENT`，不适合发布构建；实现与下一行同源，逐字节测试未通过 | 不采用 |
| `go-json-experiment/json/v1` | -33% | `TestChatChunkToSSE_ContentDeltaMatchesEncodingJSON`、`TestWire_TextEventsKeepIdentitiesAndJSONEscaping` 失败 | 不采用 |
| `bytedance/sonic` | -52% | 模糊测试发现 RawMessage 中无效 UTF-8 被替换为 U+FFFD，与标准库不同 | 不采用 |
| `goccy/go-json` v0.12.0 | -71% | 对照测试与 3 分钟模糊测试（527 万次执行）无差异 | 采用 |

## 最终对照：`jsonx_std` → 默认（goccy）

| Benchmark | sec/op | B/op | allocs/op |
| --- | --- | --- | --- |
| Anthropic → Responses 请求 | 5.503 → 1.524 ms（-72.3%） | -18.8% | -40.0% |
| Chat → Responses 请求 | 2.112 → 0.542 ms（-74.4%） | -11.4% | -24.2% |
| Responses → Anthropic 请求 | 11.276 → 2.847 ms（-74.8%） | +3.0% | -40.3% |
| Responses 流 → Anthropic SSE | 2.219 → 0.643 ms（-71.0%） | -22.0% | -32.3% |
| Responses 流 → Chat SSE | 1.562 → 0.663 ms（-57.6%） | -17.0% | -33.4% |
| Anthropic 流 → Responses SSE | 2.525 → 1.081 ms（-57.2%） | -14.0% | -33.4% |
| Responses 响应 → Anthropic 响应 | 66.6 → 19.5 µs（-70.7%） | -20.5% | -46.2% |
| Claude → Gemini 请求 | 2.191 → 0.645 ms（-70.6%） | -20.1% | -38.5% |
| Gemini → Claude 响应 | 0.980 → 0.308 ms（-68.6%） | -16.3% | -26.7% |
| Gemini 流 → Claude SSE | 2.237 → 1.125 ms（-49.7%） | -14.9% | -46.6% |

这些是协议转换函数级结果（含请求解码），不含网络、上游等待、鉴权、调度和计费，不能直接等同于网关整体 CPU 或延迟降幅。实际收益取决于协议转换在线上 profile 中的占比。

## 错误路径语义

goccy 在遇到尾随垃圾或嵌套类型不匹配前可能已经部分填充目标，而多处调用方忽略错误后仍读取目标（例如 Gemini SSE 收集）。`jsonx.Unmarshal` 对零值目标在出错时重置目标并用 `encoding/json` 重新解码，得到与标准库一致的状态和错误类型。顶层类型不匹配（“先试 string、再试数组”的探测模式）时标准库不写入目标，只重置并返回 goccy 错误，避免每次探测都回退。已有内容的目标无法重置：无效输入直接走标准库，合法输入的类型不匹配可能与标准库合并结果不同。对照测试和 fuzz 在出错时同样比较目标状态。

## 验证

- Docker：`go build ./...`，以及 `go build -tags jsonx_std ./...`。
- `go test -tags unit` 与 `-tags 'unit jsonx_std'`：`internal/shared/apicompat`、`internal/shared/antigravity`、`internal/application/service/...` 均通过。
- `FuzzJSONXMatchesEncodingJSON`（出错时也比较目标状态）150 s，约 550 万次执行，无差异；sonic 与 goccy 溢出数字的失败输入保留在 `testdata/fuzz` 作为回归种子。
- golangci-lint v2.9：改动包 0 issues。
