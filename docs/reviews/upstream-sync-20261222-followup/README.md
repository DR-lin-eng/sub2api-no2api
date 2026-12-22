# 2026-12-22 第二批上游主线审查

基线为 [#313](https://github.com/DR-lin-eng/sub2api-no2api/pull/313) 合并点 `c603f764c91f83e1903b820873ecd6cdd602c62e`。冻结 [22a447a4b..998890b2d](https://github.com/Wei-Shaw/sub2api/compare/22a447a4b238a3bddcb7966554796707e962bed0...998890b2d8841464191cea06a297b27d39adb2f6)，共 29 个提交、74 个文件。首父链含 12 个 PR 和一次版本变更。[机器台账](UPSTREAM_PRS.json) 记录每项首父净补丁、当前代码、证据和重开条件。项目仍独立发布 0.1.264，上游 v0.2.32 只改 VERSION。

## 逐项决定

| PR | 本批交付 | 保留的边界 |
| --- | --- | --- |
| [#9582](https://github.com/Wei-Shaw/sub2api/pull/9582) | 授权参数、RFC 7636 向量、随机值、会话生命周期和并发回归 | 本地与 Redis 会话按值读写，保留 30 分钟有效期和独立副本。 |
| [#9622](https://github.com/Wei-Shaw/sub2api/pull/9622) | Codex OAuth 普通、透传、compact 与 WS 逐轮去除顶层 max_tool_calls。API Key 首次保留。 | 复用 #9604 的完整 400、无用量、明确拒绝、去重和总次数限制。错误建议或参数校验不触发重试。 |
| [#9615](https://github.com/Wei-Shaw/sub2api/pull/9615) | OpenAI Responses 清除空项及显式空类型、none、null。工具清空后撤掉并行标志。 | 保留缺少类型的旧声明、选择 none、未来类型、大整数和嵌套内容。不改变 Grok。 |
| [#9388](https://github.com/Wei-Shaw/sub2api/pull/9388) | OpenAI HTTP 透传与 Antigravity 直通记录出站 ID。每次重试重新观察回包模型。 | 只为透传保留同名记录，普通用量继续省略冗余值。无改写不虚构映射链，保留原计费选择。 |
| [#9620](https://github.com/Wei-Shaw/sub2api/pull/9620) | Free 和 free-tier 默认走正式 daily 端点。模型同步、配额和推理共用同一选择器。 | 复用 #9586 的付费识别。未知套餐仍走生产主机，显式环境配置优先。 |
| [#9606](https://github.com/Wei-Shaw/sub2api/pull/9606) | 补齐国产模型目录、GLM 视觉价、M4 高速价和 Kimi 高速别名。 | 复用 #8355 和已有 K3、K2.7、K2.6、GLM-5.4 价卡及渠道和人民币策略。K3.1 未知后缀需要显式价格。 |
| [#9613](https://github.com/Wei-Shaw/sub2api/pull/9613) | MiniMax 的 Codex 目录支持 M3、M3.1 Flash、M4 与 M4 Highspeed。用户消息和工具结果的 HTTP(S) 图片引用可转 Messages。 | 按实际官方 HTTPS 出口识别，普通中转需声明。显式文本能力优先，混合池取交集。网关不下载图片，文档仍限数据 URI。 |
| [#9614](https://github.com/Wei-Shaw/sub2api/pull/9614) | 大陆站 M Plan 支持 5 小时与周窗口、已用百分比、耗尽和无限制状态。 | 精确匹配 api.minimax.cn 和 HTTPS 默认端口，原主机保留剩余百分比解析。无有效窗口时保留旧快照。 |
| [#9608](https://github.com/Wei-Shaw/sub2api/pull/9608) | 资料请求以最新成功结果为准，旧会话响应不能覆盖余额、角色及运行模式。刷新只在同一会话内合并。 | 保留内存令牌、HttpOnly cookie 和跨标签页锁。新请求网络失败时仍接纳同一会话较早成功结果。 |
| [#9611](https://github.com/Wei-Shaw/sub2api/pull/9611) | 用量快速分页的下限标记贯通仓储、管理员响应及中英文桌面和移动端。 | 继续多读一行，无全表计数。导出仍用精确值，旧响应兼容。 |
| [#9616](https://github.com/Wei-Shaw/sub2api/pull/9616) | 文本探测要求可见文本和成功终态，支持末帧、无尾换行、只返回 done 文本，避免重复显示。 | 保留推理计数、质量监控和错误事件。只限制测试响应为 8 MiB，普通代理流量不受此限。 |
| [#9535](https://github.com/Wei-Shaw/sub2api/pull/9535) | [组合分组选号失败](../../COMPOSITE_GROUPS.md#account-selection-errors)使用专用关键词，按目标或候选池和优先级匹配。 | 只改本地无账号 503，保留模型 404、限流、基础设施错误、真实上游错误、并发释放和协议响应格式。 |

## 价格与升级

新增美元回退单价按每百万 token 计算。精确配置与现有渠道规则优先。新型号启用前核对对应账号、渠道和地区的价卡。

| 型号 | 输入 | 输出 | 缓存读取 |
| --- | ---: | ---: | ---: |
| GLM-4.5V | 0.60 | 1.80 | 0.11 |
| GLM-4.6V | 0.30 | 0.90 | 0.05 |
| GLM-4.6V-Flash | 0 | 0 | 0 |
| GLM-4.6V-FlashX | 0.04 | 0.40 | 0.004 |
| MiniMax-M4-Highspeed | 1.60 | 6.20 | 0.10 |
| kimi-for-coding-highspeed，按 K2.7 Code 高速代理计价 | 1.90 | 8.00 | 0.38 |

核对 [Z.AI 官方价](https://docs.z.ai/guides/overview/pricing)、[Kimi 官方价](https://platform.kimi.ai/docs/pricing/chat) 和 [MiniMax 标准 API 价](https://platform.minimax.io/docs/pricing/overview)。美国托管价格单列，不能把标准价视为该地区报价。图像能力和大陆站配额依据 [MiniMax Codex 说明](https://platform.minimax.io/docs/m-plan/codex) 及 [M Plan 使用规则](https://platform.minimax.cn/docs/m-plan/usage-rules)。

1. 无 SQL、强制配置、队列和 Redis 格式变更。先升级后端，再更新前端。自定义出站白名单需按实际使用情况允许大陆站主机。Free 出口需要保留旧行为时配置 `GATEWAY_ANTIGRAVITY_FORWARD_BASE_URL=prod`，此配置对该实例所有套餐生效。
2. 混跑时将新模型、依赖占位清理和参数拒绝重试的请求送往新节点。新增分组规则等全部节点升级后再开启。旧节点可能把专用关键词与状态码当作普通上游条件。升级前检查自定义 K3.1 后缀和受空响应影响的健康测试。
3. 回退先停用新增规则和新型号流量，排空请求及结算，再切回旧版。无需清库或清理共享缓存。旧版对快速分页没有下限提示，原有未记录出站 ID 的历史数据保持原样。

## 性能

在 Docker linux/arm64、Go 1.26.12、2 CPU 下，用同一份 [基准](../../../backend/internal/application/gateway/openai_tools_sync_bench_test.go) 对 1 MiB 文本的 WebSocket 单帧处理各跑 3 轮，每轮至少 350 ms。下表为中位数。初版为接入新字段和工具处理、尚未加入快速筛选的本地版本。

| 输入 | #313 ns/op | 初版 ns/op | 最终 ns/op | 最终 B/op | 最终分配次数 |
| --- | ---: | ---: | ---: | ---: | ---: |
| 无工具 | 33,165 | 338,177 | 34,783 | 0 | 0 |
| 正常函数声明 | 42,846 | 789,727 | 34,480 | 0 | 0 |
| 占位与正常声明混合 | 40,912 | 847,928 | 564,043 | 1,056,768 | 1 |

旧版对占位项不做修正。候选只在确需修改时拼接输出，保留未触及的原始字节。普通帧中位数比主线高约 1.6 μs。稀疏大帧最多预查 96 个引号，转义或密集结构回到完整 JSON 判断。目录按账号解析来源和元数据，规则缓存加载时标记本地条件，均不新增数据面查询。数据仅用于本地路径对照。

## Docker 验证

本地使用 Go 1.26.12、Node 24、pnpm 11.17.0。构建容器各限 2 CPU，Go 5 GiB、Node 4,800 MiB。Chrome 在 1280×800 和 375×812 下检验真实分页组件，中英文切换和从下限翻到末页均符合预期。测试预览页未提供 favicon。Vite 提示部分现有分块大于 500 KiB。

- 147 个后端包的单元测试、目录与依赖方向检查、嵌入式资源检查通过，golangci-lint 2.9.0 为 0 个问题。前端类型检查、ESLint、构建和 502 个文件的 3,106 项测试通过。并发用例先复现新登录收到旧刷新失败，再移除重复等待队列并复测通过。
- 以 #313 旧后端、嵌入前端的候选程序、PostgreSQL 18、Redis 8.4 和隔离模拟上游运行同库验证。管理员使用项目滚动升级脚本的测试状态。未访问生产数据库或真实供应商推理和配额服务。
- 第一轮含调试请求结算 34 笔。最终镜像中程序与编译结果 SHA-256 一致。第二轮旧版、混跑、新版、回退和再升级的累计笔数为 38、48、54、58、64。共 90 次模拟调用，26 次明确参数拒绝，64 条用量与 64 条去重记录一一对应。JSON 和 SSE 各 32 笔，每笔输入 1,000、输出 100、费用 0.004。费用合计 0.256 加余额 9.744 等于初始 10，无未结算任务。始终为 349 条迁移，按文件名排序拼接文件名与校验值后的 MD5 为 `83b0b3402907adc11ecec3f80177ab9c`。
- 旧版对无账号请求返回 503，新版在测试规则下返回 429。Responses、Chat、Messages 和两种计数入口都没有发起额外上游调用。新版按实际出站记录直接透传和 `local-alias→gpt-5.4`，未写虚假映射链。旧记录不回填。管理端快速分页返回 6 且标注下限，精确分页与末页恢复实际总数。MiniMax 别名目录区分图片和纯文本模型。
