# PR #269 协议转换 JSON 性能审查

[PR #269](https://github.com/DR-lin-eng/sub2api-no2api/pull/269) 加速 Anthropic、OpenAI Responses、Chat Completions 和 Gemini/Antigravity 的兼容转换。冻结原提交为 407f0d2ffbcf56f1d0f0c671e3593603329b3703，比较基线为含 PR #270 容量重试修复的 503204e97c504d20947c615a5f06ccef5b5d6984。范围与关闭决定见 [DIFF_REVIEW.json](DIFF_REVIEW.json)。

## 兼容性与内存

- 原 PR 已覆盖尾随垃圾、解码失败后目标状态和递归工具树。此次沿用相关测试，额外比对具体错误类型。零值目标快解失败后清空再交给标准库，已有值的目标和自定义解码器内部直接使用标准库。
- go-json v0.12.0 将输入复制到池化缓冲。快速解码上限设为 1 MiB。纯校验沿用标准库，避免复制不断增长的工具参数。
- 分配 profile 指向 Responses 转 Anthropic 请求转换的内容数组。该请求转换沿用标准库。这个样本的分配字节增幅从早期候选的约 9% 收窄至 5.8%，耗时比当前 main 低 25.1%。
- 保留 RawMessage、Number、UseNumber 和现有 SSE 事件出口。兼容测试比对 Unicode、JSON 转义、工具结构、零索引与错误输入。

原 PR 的 pprof 在协议夹具中观察到标准库 checkValid 和 appendCompact 的 CPU 占比分别为 22.5% 和 16.4%。原始候选对照中，json/v2 路线出现逐字节 wire 差异，Sonic 对 RawMessage 中的无效 UTF-8 处理不同。最终采用已有间接依赖的 goccy/go-json v0.12.0，应用到已验证的转换范围。

## Docker 复核

当前 main 和候选源码使用同一组协议夹具，在 Linux arm64、Go 1.26.11、2 CPU、3 GiB、GOMAXPROCS=2 和禁网容器对比。每项 250 ms，重复 5 次，下表取中位数。基线的夹具调用 encoding/json。B/op 是每次操作的累计分配量。

| 夹具 | 当前 main | 候选 | B/op 变化 |
| --- | ---: | ---: | ---: |
| Anthropic → Responses 请求 | 3.984 ms | 1.400 ms | -16.5% |
| Chat → Responses 请求 | 1.545 ms | 0.397 ms | -11.2% |
| Responses → Anthropic 请求 | 6.843 ms | 5.127 ms | +5.8% |
| Responses → Anthropic SSE | 0.864 ms | 0.302 ms | -21.0% |
| Responses → Chat SSE | 0.864 ms | 0.336 ms | -16.3% |
| Anthropic → Responses SSE | 1.360 ms | 0.585 ms | -13.6% |
| Responses → Anthropic 响应 | 22.8 µs | 17.5 µs | -1.3% |
| Claude → Gemini 请求 | 1.461 ms | 0.695 ms | -20.1% |
| Gemini → Claude 响应 | 0.524 ms | 0.197 ms | -15.8% |
| Gemini → Claude SSE | 0.911 ms | 0.561 ms | -15.0% |

四种常见 SSE 事件编码耗时下降 7%–14%，分配量与次数相同。1 MiB 自定义工具输入流的耗时约从 8.34 ms 降到 3.61 ms，分配字节减少 23%。这些是函数与转换链路的局部样本，线上网络、吞吐和真实上游延迟未测量。

在 Go 镜像内、backend 目录执行以下命令可复跑同组夹具。jsonx_std 也可在候选树上提供标准库对照。

~~~sh
GOMAXPROCS=2 CGO_ENABLED=0 go test -tags=unit -run '^$' \
  -bench '^BenchmarkProtocol' -benchmem -benchtime=250ms -count=5 \
  ./internal/shared/apicompat ./internal/shared/antigravity
~~~

## 升级与回退

两种构建共享既有数据库迁移、Redis 键和配置格式。可以逐个替换网关实例。回退使用先前镜像，或者从同一源码构建标准库镜像。

~~~sh
docker build --build-arg GO_EXTRA_BUILD_TAGS=jsonx_std -t sub2api:jsonx-std .
~~~

默认与标准库构建的协议回归覆盖请求、流式与缓冲响应、工具参数和用量。发布跟踪以 PR 的最终 head 和合并提交的 Actions 记录为准。
