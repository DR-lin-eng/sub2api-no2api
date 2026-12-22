# 2026-12-22 上游主线审查

本项目基线为 `e7a75ea696d57660a9178c4cc55f88635e4e08ac`。上游 [eb78a3370..22a447a4b](https://github.com/Wei-Shaw/sub2api/compare/eb78a3370021d777dba47b3c5774e8165c49eea3...22a447a4b238a3bddcb7966554796707e962bed0) 共 4 个提交，首父链只有 [#9624](https://github.com/Wei-Shaw/sub2api/pull/9624)。按 [机器台账](UPSTREAM_PRS.json) 核查全部 37 个文件及 3 个分支提交，分别覆盖新模型、Bedrock 与回退修正、前端依赖修复。旧台账保留原摘要。

## 功能与边界

- 通过现有 Claude 目录、编译期 modelcatalog 回退和账号映射提供 Opus/Sonnet 5.6。上下文 1,000,000，最大输出 128,000。保留明确的上游元数据、管理员覆盖和分组限制。原生 OpenCode 导出包含文本、图片、PDF 输入以及 low、medium、high、xhigh、max 五档。账号页面新增原生与 Bedrock 预设、模型白名单和限流短标签。保留 Antigravity 独立目录，支持已有分档别名计价。
- 以映射后的上游 ID 校验请求，支持供应商前缀、点号版本、分档及 Vertex 日期。Responses 和 Chat 默认使用 medium 自适应思考。原生 Messages 与计数允许显式空采样值和空预算，拒绝非空采样、手动预算、禁用思考、between_tools 和强制工具选择。账号测试及 OAuth 不注入 temperature。签名与脱敏思考沿用原有界回放帧，保留片段次序、已报告用量、客户端模型名和错误响应。
- Bedrock 的默认与显式 Global 配置不会被端点区域改写。InvokeModel 复用 #9558 的 schema 内联，仅保留有效 effort。已开启的 CC 兼容转换先按真实模型处理 enabled 和旧预算，disabled 仍被拒绝。新电脑和浏览器工具集在最终出站头及 Bedrock 请求体中移除冲突的旧流式 beta，保留工具级 eager_input_streaming 和其他允许的 beta。本站既有动态过滤规则继续生效。
- 仅重开 #7509 和 #7683 中本次直接依赖的旧模型模板、Sonnet 5.5 全局配置、effort 与稳定工具集过滤。保留 Sonnet 5.5 的 between_tools、#8381 缓存价及既有回放逻辑。移除本次新导出的四个型号后，原有 OpenCode 模板的字节长度与 SHA-256 保持一致。
- 通过本项目 pnpm 11 工作区覆盖将 parse5 从 7.3.0 固定到 8.1.1，解决 [GitHub 公告 GHSA-wp8c-jm64-5g84](https://github.com/advisories/GHSA-wp8c-jm64-5g84)。只影响 jsdom 测试依赖及其 entities 子依赖。主线与候选生产审计的 2 项低危、3 项中危公告编号完全相同，无高危或严重项。

## 价格与升级

按 [Anthropic 价格表](https://platform.claude.com/docs/en/about-claude/pricing)、[Opus 5.6](https://platform.claude.com/docs/en/models/opus-5-6/overview) 和 [Sonnet 5.6](https://platform.claude.com/docs/en/models/sonnet-5-6/overview) 核对，单位为美元每百万 token。

| 模型 | 输入 | 输出 | 5 分钟写入 | 1 小时写入 | 读取 |
| --- | ---: | ---: | ---: | ---: | ---: |
| claude-opus-5-6 | 4 | 20 | 5 | 8 | 0.20 |
| claude-sonnet-5-6 | 2 | 10 | 2.50 | 4 | 0.10 |

- 原价格资源中的 256 项均未修改。两张新卡与冻结补丁一致。动态目录滞后与完全离线均使用独立回退，旧版 Opus 5 不会模糊选中新卡。保留精确分档、自定义价和渠道倍率。标准价覆盖 1M，原生 Opus 5.6 Fast 标准费率为 2 倍，覆盖两种缓存写入时长。上游报告 standard 时按既有规则降回标准价。Bedrock 不启用这项原生 Fast 计价。
- 无 SQL、强制配置、凭据、队列或 Redis 格式变更。现有账号映射保持原值。旧节点缺少 5.6 参数和内置价格，混跑时仅在新版接入 5.6，统一升级前避免通过通配组放量。回退先停止新模型流量并排空在途请求和结算，再切回旧二进制。保留原库、共享缓存和历史用量。

## 性能复核

Docker linux/arm64，Go 1.26.12，2 CPU。相同 1 MiB 历史，5 轮各至少 500 ms，中位数如下。5.6 对照直接提取冻结版本的校验函数、effort 归一化和别名表，用相同工具链、gjson 和 [基准输入](../../../backend/internal/application/gateway/gateway_claude56_test.go) 编译。旧模型对照使用基线与候选的原有基准。

| 校验 | 对照 ns/op | 候选 ns/op | 对照分配次数 | 候选分配次数 |
| --- | ---: | ---: | ---: | ---: |
| 5.6 参数，和冻结 PR 对比 | 1,175,516 | 169,844 | 1 | 0 |
| 5.5 参数，和项目主线对比 | 183,352 | 168,803 | 0 | 0 |
| 5.5 分片思考，和项目主线对比 | 2,156,552 | 2,049,102 | 1,072 | 1,072 |

5.6 校验通过同一次只读遍历提取所需字段，每次从 16 B 降至 0 B。工具集过滤仅在出现旧 beta 时查看工具数组，不复制整段工具定义。不增加数据库查询、网络调用、后台任务或重试。基准只反映这些函数的本机开销。

## 验证记录

- 旧后端与嵌入前端的候选程序在同一隔离网络共享 PostgreSQL 18 和 Redis 8.4。使用模拟 API Key 上游，未访问真实 Anthropic、Vertex 或 AWS 推理服务。旧版、混跑、新版、回退、再升级均验证就绪与用量。覆盖 Messages、Responses、Chat 的 JSON 与 SSE，另测 count_tokens 和不合法请求在出站前返回 400。
- 首轮含调试请求共结算 39 笔。最终镜像的运行程序与编译产物摘要一致，再跑五阶段新增 37 笔。各阶段累计笔数依次为 41、52、63、65、76。最终 76 个请求 ID 与 76 条去重记录一一对应，未结算为 0。逐笔核对金额、输入输出与两档缓存用量，差异为 0。费用 0.512400 加余额 9.487600 等于初始 10。349 条迁移按文件名排序拼接文件名与校验值后的 MD5 始终为 `83b0b3402907adc11ecec3f80177ab9c`。
- Go 1.26.12 容器限 2 CPU 和 5 GiB，目录边界检查、147 个包的单元测试与嵌入式静态资源测试通过，golangci-lint 2.9.0 报告 0 个问题。Node 24 容器限 2 CPU 和 4,800 MiB，pnpm 11.17.0 冻结安装、类型检查、ESLint、生产构建和 501 个文件的 3,087 项测试通过。Vite 有部分分块大于 500 KiB 的提示。
