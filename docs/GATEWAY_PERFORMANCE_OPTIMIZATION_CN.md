# 网关性能优化与 Rust 评估

本文面向维护者，记录大 JSON、WebSocket 和协议转换的优化边界及 Docker 验证方法。起始版本为 `af1bcc3fce7aafcee6a908a407977e46455e52e3`。单次 helper benchmark 不能代表线上端到端吞吐，实际收益取决于请求大小、协议、并发和上游等待时间。

## 优化建议与实施顺序

| 优先级 | 区域 | 当前决定 |
| --- | --- | --- |
| P0 | 大 Responses JSON 的完整 map 解码与多次改写 | 保留复杂转换的完整解码；优先减少简单改写的整包复制。Rust SIMD JSON codec 为后续候选，需与优化后的 Go 路径对比。 |
| P0 | WS payload 重复序列化 | 在请求内复用完成 metadata 投影后的握手快照；prewarm 改写后失效。 |
| P1 | Anthropic / Responses / Chat 流式编解码 | 先消除文本、参数、未签名思考的逐片字符串复制，并减少每个 SSE delta 的动态 map 编码。 |
| P2 | 本地 token counting | 当前流式首包采用字节估算；只有完整 tokenizer 的实际 CPU 占比显著时再评估 Rust。 |
| 暂缓 | 鉴权、Top-K 调度、Redis、数据库和可靠计费 | 已有缓存、候选索引及有界算法；数据库/Redis 往返、锁和事务成本不能靠换语言消除。 |

2026-11-03 的探索性测试中，16 MiB fixture 完整解码为 `map[string]any` 约 76 ms、28.5 MB 分配；该数字只描述完整解码 helper，不能推导所有网关请求都会触发该成本。当前轻量字段提取和 raw patch 路径已经避免部分完整解码。

## 本轮实现

1. **合并大请求 set patch。** 对至少 64 KiB、包含多个普通 set 的请求，把涉及的小字段复制到局部 JSON，由既有 sjson 按原顺序应用嵌套改写，再一次性拼回完整请求。未触及的 input、未知扩展字段、大整数、JSON 空白及字符串转义直接保留原始字节。删除、特殊路径、重复根字段、被改写的大子树以及小请求继续使用既有路径。实现位于 [openai_request_set_patches.go](../backend/internal/application/gateway/openai_request_set_patches.go)，入口仍为 `openAIRequestView.ApplyPatches`。
2. **复用 WS 握手快照。** `forwardOpenAIWSV2` 在 turn metadata 投影后，为 session、Responses Lite 和语义头共享一次编码。早于 metadata 清理的 OAuth 身份读取仍使用当时的 payload；连接预热可能生成新的 `previous_response_id`，因此后续日志缓存必须失效，发送仍编码最终 payload。实现位于 [openai_ws_forwarder_v2.go](../backend/internal/application/gateway/openai_ws_forwarder_v2.go)。
3. **线性累积流片段。** `AnthropicEventToResponsesState` 的文本、工具参数及未签名思考使用请求内 `strings.Builder`，保留原公开字符串快照。块结束时释放 builder，已生成的 done/terminal 事件继续持有其字符串内容。原有签名 envelope、计费、结束原因及断流结算语义沿用既有 owner。实现位于 [anthropic_to_responses_response.go](../backend/internal/shared/apicompat/anthropic_to_responses_response.go)。
4. **用固定结构编码高频 SSE 事件。** text、reasoning、function arguments 和 custom input 的 delta/done 使用小型 typed wire struct，避免每次分配 map、排序 key 和装箱数字。保持空文本、零 index、可选标识字段和原有 JSON key 顺序。较少发生的 item/part 及未知事件沿用原路径。定义位于 [responses_stream_text_wire.go](../backend/internal/shared/apicompat/responses_stream_text_wire.go)。

这些改动没有数据库迁移、配置开关或新运行时依赖。回退可直接回退代码；共享缓存与持久化协议未变化。

## Docker 证据

对照固定为 Linux arm64、`golang:1.26.10-alpine`、`CGO_ENABLED=0`、2 CPU、3 GiB 内存、`GOMAXPROCS=2`。源码只读挂载，容器禁网，使用预热后的 Go module/build 缓存。每项运行 300 ms、重复 3 次，汇总取中位数。时间为 helper/pipeline 的局部结果，B/op 是累计分配量，不是 RSS。

原始日志、fixture 边界和复跑命令见 [Docker 性能证据](reviews/gateway-performance-20261104/README.md)。其中 WS fixture 使用内存中的上游连接，测量真实 forward/header 准备流程；不包含网络等待及真实连接发送时的 JSON 编码。大 JSON raw patch 与完整 map 解码是不同操作，不能将其耗时差直接称为同一功能的加速比。

同一容器约束下的中位数对照如下（MB 为十进制累计分配量）：

| 场景 | 耗时：优化前 → 后 | 分配量：优化前 → 后 |
| --- | --- | --- |
| 16 MiB 请求的两项 raw set patch | 11.13 → 7.60 ms（减少 31.7%） | 33.57 → 16.79 MB |
| 256 KiB WS 请求准备 | 1.17 → 0.70 ms（减少 40.5%） | 1.22 → 0.33 MB |
| 256 KiB 分片文本累积 | 5.15 → 0.14 ms（减少 97.3%） | 34.57 → 1.24 MB |
| 256 KiB 分片工具参数累积 | 5.30 → 0.18 ms（减少 96.7%） | 34.57 → 1.24 MB |
| 256 KiB 分片未签名思考累积 | 5.74 → 0.18 ms（减少 96.8%） | 34.57 → 1.24 MB |
| 单个 output_text.delta 编码 | 1414 → 796 ns（减少 43.7%） | 1360 → 624 B；21 → 4 次分配 |

多项 raw set 的小对象管理使总分配次数从 9 增至 24，但 4–32 MiB fixture 的分配字节减少约一半、耗时减少约 32–37%；该路径仅用于大请求。完整 map 解码仍保留，其原有成本没有被本轮改写器消除。基准只证明上述具体场景的收益，不代表线上整体加速倍数。

验证完成：Docker 全量 `go test -tags=unit ./... -count=1` 通过（73 个有测试的包），JSON 批量改写与原有 sjson 的对照模糊测试通过（20 秒、35,003 次执行），官方 Go MCP SDK OAuth 互操作检查和 `CGO_ENABLED=0` Linux arm64 编译通过。针对性测试覆盖空字符串、零 index、Unicode/无效 UTF-8 编码、分片快照、元数据、流式/非流式用量及不修改 failover 原始请求体。

本轮没有修改前端。仓库既有门禁仍有三处问题：`docs/README.md` 引用缺失的 PR169 文档，`payment_fulfillment_test.go` 有 1201 行，`pricing_service.go` 有 1218 行；`make check-docs` / `make check-layout` 因此失败。新增/更新的专题文档链接、Go 格式及 diff 空白检查通过。

## 继续引入 Rust 的条件

优先试验边界清晰的 JSON/SSE codec，而不是迁移 HTTP/TLS、计费和账号调度。Go 当前发布链路使用 `CGO_ENABLED=0`；FFI 会增加构建/交叉编译维护成本，sidecar 会增加进程通信和故障处理成本。Rust 原型需计入输入/输出复制及 FFI/IPC 开销，并验证 HTTP/WS、流式/非流式、工具续链、签名思考、未知字段、整数精度、错误及断流用量。

只有在优化后的 Go 基线仍占据显著 CPU、且 Rust 原型在代表性负载下改善整体 CPU 或尾延迟时再合入。当前证据不包含 Rust 实现的对照，不能承诺换语言后的倍数收益。

## 第二轮调查

合并 PR #177 后的下一批候选、实施改动与新 Docker profile 见 [第二轮性能调查](reviews/gateway-performance-round2-20261104/REPORT.md)。诊断快照准入、Chat→Responses 工具参数线性累积、图片计数及 WS 校验/解析复用已落地；完整 tokenizer 仍作为有条件的 Rust 原型候选。

## 协议转换 JSON codec

Anthropic、Responses、Chat Completions 和 Gemini 的兼容转换通过 [`internal/shared/jsonx`](../backend/internal/shared/jsonx/README.md) 加速常用的 JSON 编解码。零值目标使用快速解码，已有值的目标由标准库合并字段。Docker 可用 `--build-arg GO_EXTRA_BUILD_TAGS=jsonx_std` 构建标准库版本。函数级基准、升级回退和差异决定见 [PR #269 审查](reviews/protocol-json-codec-20261203/README.md)。

PR #271 为原先独立分配缓冲的流式读取路径复用 64 KiB 缓冲池，已有池化的路径共享读取泵。同步路径继续按原方式逐行推进。见 [PR #271 性能与回退记录](reviews/sse-stream-pump-20261204/README.md)。

## 2026-12-13 协议转换与组内调度

本轮以 `f1ce50cd1` 为基线。Docker 环境为 Linux arm64、Go 1.26.12、`GOMAXPROCS=4`，容器上限为 6 CPU、5500 MiB。两版使用相同基准，按原版、新版、新版、原版的顺序循环三次，每例 300 ms。下表为各自六轮中位数，B/op 是一次操作累计分配的字节数。

| 场景 | 基线 → 本轮耗时 | 基线 → 本轮 B/op |
| --- | ---: | ---: |
| Responses 转 Anthropic 请求，约 114 KB | 2.410 → 1.054 ms | 3,174,556 → 1,566,246 |
| 128 个并行工具调用及逆序返回，仅输入转换 | 14.324 → 0.433 ms | 18,173,300 → 565,281 |
| Anthropic 转 Responses 请求，含通用对象往返 | 1.454 → 1.088 ms | 1,741,499 → 1,708,035 |
| Chat 转 Responses 请求 | 452 → 417 µs | 803,952 → 719,821 |
| Responses 转 Chat 非流式响应，512 个正文片段 | 6.186 → 0.128 ms | 11,382,553 → 207,549 |
| Anthropic 转 Responses 整段 SSE | 674 → 414 µs | 921,378 → 640,172 |
| Responses 转 Chat 整段 SSE | 352 → 279 µs | 624,926 → 446,674 |
| Responses 转 Anthropic 整段 SSE | 309 → 282 µs | 450,267 → 431,744 |
| 256 KiB 正文经 Chat 回退，含模拟上游读写 | 2.175 → 0.877 ms | 5,442,769 → 2,754,774 |
| 同上，含 additional_tools | 2.034 → 0.846 ms | 5,342,034 → 2,785,684 |
| 调度 V2，64 个 API Key 候选的单页读取 | 25.9 → 16.3 µs | 86,012 → 44,534 |
| 组内 512 个候选，首次获取槽位 | 70.2 → 68.9 µs | 32,484 → 23,012 |
| 组内 512 个候选，优先级和负载混合，全部抢槽失败 | 446.8 → 158.8 µs | 59,633 → 50,068 |
| 组内 512 个候选，优先级和负载相同，全部抢槽失败 | 1,243.5 → 120.4 µs | 2,823,424 → 50,055 |
| 嵌入首页首次渲染，含品牌配置 | 16.3 → 7.8 µs | 51,232 → 26,168 |
| 嵌入首页首次渲染，另含 64 KiB 自定义正文 | 775.8 → 178.9 µs | 905,699 → 97,592 |
| 嵌入首页缓存命中 | 4.04 → 3.99 µs | 12,369 → 12,369 |

Chat 回退的两项数据来自最后一次工具解析调整后的六轮独立对照。单测工具发现函数时，普通历史的分配次数为 6 → 6，带发现结果的耗时为 144 → 150 µs，分配次数为 73 → 73。该函数单独调用没有稳定加速。整条回退链路的主要收益来自复用同一请求的历史和工具集合、减少字节复制。调度基准使用内存快照和槽位替身，测试失败后继续尝试及最终等待计划，不涉及真实 Redis 往返。上述数据不能推算生产吞吐或首包延迟。

### 行为边界

- [请求转换](../backend/internal/shared/apicompat/README.md)先合并同角色内容块，再按调用顺序配对并补齐用户轮次，最后编码。单独的用户字符串仍保持字符串。纯文本 SSE 保留 JSON 转义、零索引和空字符串，正文与引用同时出现时完整保留 `annotations`。
- [普通组内调度](../backend/internal/application/gateway/README.md)只重排本次请求可立即尝试的候选。启用最早窗口重置策略或存在重复 ID 时继续逐轮筛选。模型路由、粘性、会话拒绝释放、优先准入终态和兜底排队沿用各自规则。没有新增跨请求缓存、数据库迁移或配置项。
- 默认和 `jsonx_std` 构建分别与基线对照 10,034 组工具与消息历史，另用 10,000 组固定随机种子输入比较五个请求转换方向、工具预检、回退结果和错误。两组对照均一致。随机对照使用临时程序，仓库保留关键边界测试和上述基准。
- [嵌入首页](../backend/internal/transport/webassets/README.md)的两版均使用相同 Vite 构建产物。首次渲染只解析一次格式正常的公开设置，最后才插入完整 JSON。缓存命中时仍按请求替换 nonce。修正预期过时的 ETag 测试，分别验证有 nonce 时返回 200 和新正文、无 nonce 时返回 304 和空正文。

### 验证结果

- 后端默认、unit、标准库编码器专项、六个包的 unit 竞态检查及 `embed` 资源包的竞态检查通过。Go 1.26.12 编译普通版和嵌入版均成功。CI 固定的 golangci-lint 2.9 默认全仓和嵌入资源包检查均为零告警。另用 2.14 加 `unit` 标签检查 gateway 和 apicompat，关闭输出数量限制后基线和本轮均为 136 项，按文件及告警内容比较无新增。
- PostgreSQL 18.7 和 Redis 8.4 临时实例运行 7 个集成测试包，其中 2,080 项通过，含子测试。两项需要公网的 TLS 测试在独立联网容器通过。Redis 突发、集群计费与 5 万笔同步提交另行通过。未运行真实上游账号、本地 PostgreSQL 套接字恢复、三项专用 IPv6 环境和两项特殊 TLS 测试。
- 前端 ESLint、类型检查、Vitest 两片共 488 个文件 2,967 项、Vite 构建和懒加载检查通过。仅按需加载的 `vendor-xlsx` 超过 500 kB。嵌入版在空库启动后，健康、就绪、安装状态、首页、账号页和设置页均返回 200。实测首页条件请求刷新 nonce，散列资源保留 immutable 缓存。使用临时服务，未部署生产。

### 复跑

在仓库根目录执行下列命令。首次使用需要容器能下载 Go 依赖，已有缓存可挂载到 `/go/pkg/mod` 和 `/root/.cache/go-build`。比较旧版时，给基线临时副本补入本轮新增的基准和对应测试夹具，排除仅引用新增私有函数的测试。

```sh
docker run --rm --cpus 6 --memory 5500m -e GOMAXPROCS=4 -e GOMEMLIMIT=3600MiB \
  -e GIN_MODE=release -v "$PWD:/src:ro" -w /src/backend golang:1.26.12 \
  go test -tags=unit -run '^$' -benchmem -benchtime=300ms -count=6 -p=1 \
  -bench '^Benchmark(Protocol.*|ResponsesToAnthropicParallelCalls|ResponsesToChatTextParts|SyncEffectiveResponsesTools|GatewayGroupLoad|GatewayLoadSelectionBusySlots|GatewayCandidatePage|ResponsesChatFallback)$' \
  ./internal/shared/apicompat ./internal/application/gateway
```

首次渲染与缓存命中基准使用单独的 `embed` 构建。在前端产物已生成的仓库根目录执行。

```sh
docker run --rm --cpus 6 --memory 5500m -e GOMAXPROCS=4 -e GOMEMLIMIT=3600MiB \
  -v "$PWD:/src:ro" -w /src/backend golang:1.26.12 \
  go test -tags=embed -run '^$' -benchmem -benchtime=300ms -count=6 \
  -bench '^BenchmarkFrontendServer(InjectSettings|ServeIndexHTML)$' ./internal/transport/webassets
```

集成复跑每次使用全新的仓储库、站间迁移库和独立限流 Redis。上轮残留记录会改变列表计数和并发挑战测试的结果。额外的 5 万笔计费测试使用独立 PostgreSQL 磁盘卷，按 [计费复跑说明](reviews/code-quality-20261213.md) 串行执行。多轮迁移和压测共用的 1.25 GiB 临时盘曾在四节点阶段写满，使用新卷后 1、2、4 个逻辑节点和并发突发对账均通过。
