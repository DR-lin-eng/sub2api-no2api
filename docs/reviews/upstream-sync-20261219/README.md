# 2026-12-19 上游主线审查

本项目基线为 `6165e365a9`，上游区间为 [e1f344e182..27119a9dbf](https://github.com/Wei-Shaw/sub2api/compare/e1f344e182...27119a9dbf)。共 29 个提交，首父链上的 14 个 PR 全部完成本轮能力核对。每个 PR 的源文件、首父净补丁 SHA-256、实际代码位置、测试和重开条件见[机器台账](UPSTREAM_PRS.json)。不更改本项目版本号、发布配置和历史台账。

## 主要决定

| 上游 PR | 本项目的处理 |
| --- | --- |
| [#9558](https://github.com/Wei-Shaw/sub2api/pull/9558) | Bedrock、Claude 缓存与工具、Grok 媒体、Ollama 响应、图片及重试字段改为局部编辑后一次拼接。复用已有的 Antigravity、DeepSeek、Gemini、GPT include 和 Ollama 请求转换。Messages 转 Chat 只认策略处理后的出站档位，保留分段到达的实际档位与用量。 |
| [#9553](https://github.com/Wei-Shaw/sub2api/pull/9553) | 账号在数据库加载或调度缓存解码后准备不可变快照。映射和请求头读取不写共享账号，按值复制安全。凭据替换或内容变化时重新解析。 |
| [#9541](https://github.com/Wei-Shaw/sub2api/pull/9541) | 仅在 OAuth HTTP Responses 缺少缓存键时使用显式会话头补键，以 API Key 和凭据主体隔离。原有 Claude 元数据和显式键优先，排除透传、compact、Messages 桥接和 WS。 |
| [#9336](https://github.com/Wei-Shaw/sub2api/pull/9336) | 模型首次输出后出现的 system、developer 提醒留在原位置，避免历史系统前缀变化。沿用工具调用、结果配对和思考块处理。 |
| [#9513](https://github.com/Wei-Shaw/sub2api/pull/9513) | 编辑渠道、错误透传规则和 TLS 指纹时可清空说明，创建逻辑不变。 |
| [#9556](https://github.com/Wei-Shaw/sub2api/pull/9556) | 设置页只发送经过编辑的安全开关，失败时保留修改供重试。后台省略字段合并和 TOTP 审计已由现有路径覆盖。 |
| [#9555](https://github.com/Wei-Shaw/sub2api/pull/9555) | 大帧前缀比较先排除不可能相等的 JSON 类型。单条连接只保存最后一个模型的 Grok 缓存标识。当前 HTTP 桥接无需为单独取 tools 再解码全部字段。 |
| [#9522](https://github.com/Wei-Shaw/sub2api/pull/9522) | Anthropic API Key SSE 延迟提交头部，按完整事件判断错误。首内容前允许切号，已提交时透传一次并结算已有用量。事件受配置字节数和 4096 行限制，错误策略最多接收 64 KiB。 |
| [#9537](https://github.com/Wei-Shaw/sub2api/pull/9537) | 按实际分组保留原绑定和剩余 TTL，避免先覆盖再恢复。空键准入后才预留，成功以 CAS 续期，失败撤销临时绑定。覆盖 Messages、Chat、Responses、Gemini 原生与跨组回退。 |
| [#9554](https://github.com/Wei-Shaw/sub2api/pull/9554)、[#9547](https://github.com/Wei-Shaw/sub2api/pull/9547) | 图片转存前竞争唯一声明，Redis 按完整 JSON 比对，防止大整数截断、过期重建、重复上传和晚到失败覆盖成功。仅任务所有者能通过轮询结束超时任务。可独立配置终态 TTL。 |
| [#9557](https://github.com/Wei-Shaw/sub2api/pull/9557) | 管理员主动刷新遇到明确撤销的 401，按完整凭据、代理、类型和状态条件更新真实账号，原子写调度事件。保留主体不匹配时的提前拒绝。普通 401、后台查询和受资源范围限制的访问不会触发该变更。 |
| [#9543](https://github.com/Wei-Shaw/sub2api/pull/9543) | 新增可选 SearchApi Google 搜索，复用现有配额、代理和错误脱敏。无结果与服务失败分开处理。 |
| [#9539](https://github.com/Wei-Shaw/sub2api/pull/9539) | DeepSeek Chat 出站温度负数归零，达到 2 时改为 1.99。其他数值、字符串和未设置的字段保持原样。 |

只重开两个依赖子项。复核 [#5925 的原决定](../upstream-deferred-reopen-20261201/UPSTREAM_PRS.json)后，为 #9555 补齐 Grok 输入对象的显式空字段清理，跳过压缩项，保留数组位置、精确数字和已有 #9523 摘要处理。该历史 PR 的其余调度和计费决定不变。复核 [#7683 的原决定](../upstream-deferred-20261115/UPSTREAM_PRS.json)后，为 #9558 补齐 Bedrock 的新版 `output_config.format` 优先级。沿用 [#9367 的本地结算规则](../upstream-sync-20261212-followup/README.md)，缺省按上游实际回显结算，显式配置的中转可忽略 default 回显。用量日志和余额扣减使用同一档位。

## 性能验证

Docker linux/arm64，Go 1.26.12，容器限 1.5 CPU、6 GiB，GOMAXPROCS=2。基线副本仅增加相同的基准函数。以下为三次独立运行各列的中位数，单位分别为 ns/op、B/op、allocs/op。数值反映本地函数开销，不代表线上延迟或模型吞吐。

| 输入 | 基线耗时 | 候选耗时 | 基线字节 | 候选字节 | 分配次数（基线 → 候选） |
| --- | ---: | ---: | ---: | ---: | ---: |
| Bedrock 工具 ID，300 条 | 8,977,227 | 140,295 | 22,724,880 | 86,032 | 4,301 → 310 |
| Bedrock 缓存字段，300 条 | 14,997,385 | 249,128 | 38,184,796 | 152,718 | 5,547 → 1,810 |
| Claude 删除断点，300 条 | 558,036 | 164,871 | 675,300 | 109,456 | 10,779 → 910 |
| Claude 限制断点，300 条 | 611,733 | 240,728 | 635,472 | 305,120 | 10,787 → 908 |
| Claude 修改 TTL，300 条 | 9,222,380 | 247,179 | 22,723,366 | 148,432 | 3,094 → 1,510 |
| WS 排除异类前缀，16 MiB | 78,069,375 | 5.767 | 50,349,380 | 0 | 24 → 0 |
| Grok 普通历史，1000 条 | 506,202 | 419,839 | 474,516 | 57,477 | 28 → 5 |
| Grok 有效推理，1000 条 | 773,666 | 675,133 | 490,906 | 65,670 | 28 → 5 |
| Grok 补摘要，1000 条 | 975,174 | 759,265 | 556,453 | 131,213 | 29 → 6 |
| 图片轮询，模拟 Redis | 11,606 | 12,334 | 944 | 992 | 27 → 27 |
| 图片轮询，本地缓存 | 220.8 | 126.5 | 144 | 192 | 2 → 2 |

WebSocket 输入为 16 MiB 对象与字符串前缀，只测不同类型提前退出。图片轮询基准包含记录复制，新增私有时限与声明字段会增加单次复制字节数。有上传声明或结果有效期极短时，轮询直接访问 Redis，未声明任务保持短时缓存。只有完成、失败、上传声明和超时转换使用条件写入。会话预留只在空键时尝试，成功后按原有一个小时续期。

在 `backend/` 下复测候选可执行以下命令。

```sh
go test -p=1 -tags=unit -run '^$' -bench 'Benchmark(GatewayHistoryRewrites|OpenAIWSLargeRequestRawItemsPrefixReject|GrokResponsesHistory|ImageTaskStoreGet)$' -count=3 -benchtime=150ms -benchmem ./internal/application/gateway ./internal/application/openaiws ./internal/application/protocol ./internal/infrastructure/repository
```

## 升级与回退

- 无 SQL 迁移。现有 Redis 键名、API 格式、余额和结算队列保持兼容。异步图片内部新增可省略的执行时间、转存声明和短保留标记。旧任务无执行截止时间时按原过期规则读取。
- 先停止新建异步任务，等旧节点执行与转存完成后再滚动升级。老节点写入不会检查声明。待全部节点升级后再启用 SearchApi 或修改 `image_task_result_ttl_seconds`。默认 86400 秒，执行时限、对象存储 URL 有效期和图片并发上限独立。回退前移除新增搜索提供商配置并排空图片任务，避免旧版本将未知提供商按默认提供商处理。
- 混跑期间，旧网关仍可能在选中账号时刷新绑定。新网关临时预留 30 分钟，完成后续期为 1 小时，失败清理会保留已改绑的键和刚由并发请求续期的键。操作不需要清库。已产生的使用记录和已确认的授权撤销状态不会随代码回退而撤销，恢复账号需重新授权。

## 验证记录

- Docker 使用隔离的 Go、Node 工作副本。后端分层检查与 golangci-lint v2.9 通过。首次全量单测发现调度载荷测试把进程内私有缓存也用于相等比较，已改为核对完整序列化字节和映射结果。修正后 `make test-unit` 全部通过，含 service 619 项、handler 892 项分片用例及 MCP SDK 互操作检查。异步图片、账号、调度、网关、额度和共享协议专项复测通过。前端 ESLint、类型检查、生产构建及 498 个文件的 3054 项测试通过。Playwright 实测 1440 像素中文和 390 像素英文组件。修正窄屏搜索配置状态和删除按钮挤压后再跑该卡片的 ESLint、17 项设置测试、生产构建和窄屏预览。
- 通过 Docker 中构建并嵌入前端的基线及候选二进制，在隔离 Alpine 容器共用同一个 PostgreSQL 18 与 Redis 7，按基线、混跑、候选、回退、再升级运行。每阶段检查 `/health`、`/ready`、首页及公开设置。346 条迁移按文件名排列，文件名与校验值拼接后的 MD5 均为 `4cb6e242ed3b0bf0eae44bda1a870c29`。另在回滚事务内运行凭据条件更新 SQL，旧凭据未写入，命中一次后重复调用未新增事件。
- 两个模拟 Anthropic 账号验证 SSE。上游心跳后首字前 529 切到备用账号，已输出后收到 529 只返回一次错误，保留 31 个输入 token。两个账号都冷却时返回 503，清除测试冷却后非流式复测成功。共 4 笔结算，输入 124、输出 12，测试余额从 17.12500000 降为 17.12444800。回退与再升级后余额加实际费用均为 17.12500000。
- 实际 Redis 双客户端覆盖并发上传、授权归属、过期键、迟到结果和粘性绑定。HTTP 轮询旧记录返回 200，其他 Key 返回 404，过期执行转成 504 失败记录，5 秒保留期结束后返回 404。对象存储、搜索和模型上游使用测试替身，未使用生产数据或真实付费账号。

```sh
python3 tools/verify-upstream-ledger.py --ledger docs/reviews/upstream-sync-20261219/UPSTREAM_PRS.json --require-ancestry
```
